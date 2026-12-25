-- +goose Up

-- Money, written down.
--
-- Until now the only record of money was orders.payment_status, and a cash
-- order became 'paid' in the statement that marked it delivered. Delivery and
-- payment are two facts: the customer may have been out, paid short or
-- refused. From here on a delivered cash order stays 'cod_due' until whoever
-- took the cash says how much they took (cash_collections), and everything
-- the platform earns, owes or is owed is a row in a ledger that can only be
-- added to.

-- The rate an order was placed under. A shop's rate may change; what was
-- agreed for an order placed before the change may not.
ALTER TABLE orders ADD COLUMN commission_bps integer;
UPDATE orders o SET commission_bps = v.commission_bps FROM vendors v WHERE v.id = o.vendor_id;
ALTER TABLE orders
    ALTER COLUMN commission_bps SET NOT NULL,
    ADD CONSTRAINT orders_commission_bps_check CHECK (commission_bps BETWEEN 0 AND 10000);

-- cod_short: the cash was taken and it was less than the bill. It stays
-- that way until an admin settles the difference.
ALTER TABLE orders DROP CONSTRAINT orders_payment_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_status_check
    CHECK (payment_status IN ('pending', 'cod_due', 'cod_short', 'paid', 'failed', 'refunded', 'void'));

-- A row here, an entry in the ledger or a cash collection is a fact about
-- money that happened. A mistake is corrected by a further row that says so,
-- never by changing or removing the first.
-- +goose StatementBegin
CREATE FUNCTION money_rows_are_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION '% rows cannot be changed or removed', TG_TABLE_NAME
        USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

-- Cash taken at the door for one order, once.
CREATE TABLE cash_collections (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- One collection per order: the unique index is what makes recording it
    -- twice, from a shop tapping twice or a request sent again, one record.
    order_id         uuid NOT NULL UNIQUE REFERENCES orders (id) ON DELETE RESTRICT,
    vendor_id        uuid NOT NULL REFERENCES vendors (id) ON DELETE RESTRICT,
    -- What the order came to, and what was actually handed over.
    due_paise        integer NOT NULL CHECK (due_paise > 0),
    collected_paise  integer NOT NULL CHECK (collected_paise >= 0),
    -- The platform's commission on what was collected (orders.commission_bps
    -- of the goods; the delivery fee is the shop's own).
    commission_paise integer NOT NULL CHECK (commission_paise >= 0),
    -- Who took the cash: the shop that delivered, a rider, or an admin
    -- writing down what the two of them agree happened. 'system' is only the
    -- orders that were already marked paid before collections were recorded.
    collector_role   text NOT NULL CHECK (collector_role IN ('vendor', 'rider', 'admin', 'system')),
    collected_by     uuid REFERENCES users (id) ON DELETE RESTRICT,
    note             text CHECK (char_length(note) BETWEEN 1 AND 300),
    collected_at     timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT cash_collections_never_more_than_due CHECK (collected_paise <= due_paise),
    CONSTRAINT cash_collections_commission_within_cash CHECK (commission_paise <= collected_paise),
    -- Less than the bill has to come with the reason.
    CONSTRAINT cash_collections_short_says_why CHECK (collected_paise = due_paise OR note IS NOT NULL),
    CONSTRAINT cash_collections_system_has_no_user CHECK ((collector_role = 'system') = (collected_by IS NULL))
);

-- A shop's takings by day.
CREATE INDEX cash_collections_vendor_idx ON cash_collections (vendor_id, collected_at DESC);

CREATE TRIGGER cash_collections_append_only
    BEFORE UPDATE OR DELETE ON cash_collections
    FOR EACH ROW EXECUTE FUNCTION money_rows_are_append_only();
CREATE TRIGGER cash_collections_no_truncate
    BEFORE TRUNCATE ON cash_collections
    FOR EACH STATEMENT EXECUTE FUNCTION money_rows_are_append_only();

-- The ledger. A transfer is one event that moved value between accounts; its
-- entries say which accounts and by how much, and always add up to nothing:
-- what leaves one account arrives in another.
--
-- An entry's amount is positive for a debit and negative for a credit. The
-- accounts:
--
--   vendor_balance     one per shop. A credit is money the platform owes the
--                      shop; a debit is money the shop owes the platform. Its
--                      sum, negated, is what the shop is owed.
--   commission_income  what the platform has earned (credits).
--   gateway            money the payment provider holds for the platform.
--   bank               the platform's own account.
--   customer_funds     money taken online for orders not yet delivered. It
--                      belongs to nobody but the customer until the fish arrives.
--   refunds_payable    refunds promised and not yet sent.
--   gateway_fees       what the payment provider charged.
--
-- The last four are written by later work (online payment, refunds). They
-- are named here so that the list of accounts is in one place.
CREATE TABLE ledger_transfers (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    kind       text NOT NULL CHECK (kind ~ '^[a-z][a-z_]{2,39}$'),
    -- The fact this transfer records, such as 'cash_collection:<id>'. One
    -- fact is booked once per kind, however many times the code that books
    -- it runs: the second insert finds the first.
    source     text NOT NULL CHECK (char_length(source) BETWEEN 3 AND 100),
    order_id   uuid REFERENCES orders (id) ON DELETE RESTRICT,
    vendor_id  uuid REFERENCES vendors (id) ON DELETE RESTRICT,
    note       text CHECK (char_length(note) BETWEEN 1 AND 300),
    -- NULL when the platform itself booked it.
    created_by uuid REFERENCES users (id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ledger_transfers_one_per_fact UNIQUE (kind, source)
);

CREATE INDEX ledger_transfers_order_idx ON ledger_transfers (order_id) WHERE order_id IS NOT NULL;

CREATE TABLE ledger_entries (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transfer_id  uuid NOT NULL REFERENCES ledger_transfers (id) ON DELETE RESTRICT,
    account      text NOT NULL
                 CHECK (account IN ('vendor_balance', 'commission_income', 'gateway', 'bank',
                                    'customer_funds', 'refunds_payable', 'gateway_fees')),
    -- Which shop's balance. Set for vendor_balance and for nothing else.
    vendor_id    uuid REFERENCES vendors (id) ON DELETE RESTRICT,
    amount_paise bigint NOT NULL CHECK (amount_paise <> 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT ledger_entries_shop_accounts_name_the_shop
        CHECK ((account = 'vendor_balance') = (vendor_id IS NOT NULL))
);

CREATE INDEX ledger_entries_transfer_idx ON ledger_entries (transfer_id);
-- A shop's balance, and its statement in order.
CREATE INDEX ledger_entries_vendor_idx ON ledger_entries (vendor_id, id) WHERE vendor_id IS NOT NULL;

-- A transfer that does not add up to nothing is refused when its transaction
-- commits, whoever wrote it. The check waits for the commit because a
-- transfer's entries are written one after another and are only whole at
-- the end.
-- +goose StatementBegin
CREATE FUNCTION ledger_transfer_must_balance() RETURNS trigger AS $$
DECLARE
    transfer uuid;
    total    bigint;
    entries  integer;
BEGIN
    -- The same check serves both tables; which column holds the transfer's
    -- id depends on which one the row came from.
    IF TG_TABLE_NAME = 'ledger_transfers' THEN
        transfer := NEW.id;
    ELSE
        transfer := NEW.transfer_id;
    END IF;
    SELECT coalesce(sum(amount_paise), 0), count(*) INTO total, entries
      FROM ledger_entries WHERE transfer_id = transfer;
    IF entries < 2 OR total <> 0 THEN
        RAISE EXCEPTION 'ledger transfer % does not balance: % entries adding up to % paise', transfer, entries, total
            USING ERRCODE = 'check_violation', CONSTRAINT = 'ledger_transfer_must_balance';
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE CONSTRAINT TRIGGER ledger_entries_balance
    AFTER INSERT ON ledger_entries
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION ledger_transfer_must_balance();
-- And a transfer with no entries at all is not a transfer.
CREATE CONSTRAINT TRIGGER ledger_transfers_balance
    AFTER INSERT ON ledger_transfers
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION ledger_transfer_must_balance();

CREATE TRIGGER ledger_transfers_append_only
    BEFORE UPDATE OR DELETE ON ledger_transfers
    FOR EACH ROW EXECUTE FUNCTION money_rows_are_append_only();
CREATE TRIGGER ledger_transfers_no_truncate
    BEFORE TRUNCATE ON ledger_transfers
    FOR EACH STATEMENT EXECUTE FUNCTION money_rows_are_append_only();
CREATE TRIGGER ledger_entries_append_only
    BEFORE UPDATE OR DELETE ON ledger_entries
    FOR EACH ROW EXECUTE FUNCTION money_rows_are_append_only();
CREATE TRIGGER ledger_entries_no_truncate
    BEFORE TRUNCATE ON ledger_entries
    FOR EACH STATEMENT EXECUTE FUNCTION money_rows_are_append_only();

-- Delivered orders whose cash is still to be recorded: the list a shop works
-- through, and the count on its dashboard. Without this both would read
-- every order the shop has ever delivered. Few orders are in this state at
-- any time, so the index stays small however long the shop trades.
CREATE INDEX orders_cash_to_record_idx ON orders (vendor_id, created_at DESC, id DESC)
    WHERE status = 'delivered' AND payment_status = 'cod_due';
-- Collections that came up short, for whoever settles them.
CREATE INDEX orders_cash_short_idx ON orders (created_at DESC, id DESC)
    WHERE payment_status = 'cod_short';

-- Cash orders already marked delivered were marked paid in the same breath.
-- Nothing has been deployed, so these are a developer's orders, but the rules
-- above have to hold for every row: each gets the collection it was assumed
-- to have had, in full, and the commission that goes with it.
INSERT INTO cash_collections (order_id, vendor_id, due_paise, collected_paise, commission_paise,
                              collector_role, note, collected_at)
SELECT o.id, o.vendor_id, o.total_paise, o.total_paise,
       ((o.subtotal_paise + o.cutting_paise)::bigint * o.commission_bps + 5000) / 10000,
       'system', 'Recorded as paid on delivery, before cash collections were kept', o.delivered_at
  FROM orders o
 WHERE o.payment_method = 'cod' AND o.status = 'delivered' AND o.payment_status = 'paid';

WITH booked AS (
    INSERT INTO ledger_transfers (kind, source, order_id, vendor_id, note)
    SELECT 'cod_commission', 'cash_collection:' || c.id, c.order_id, c.vendor_id, c.note
      FROM cash_collections c
     WHERE c.commission_paise > 0
    RETURNING id, source, vendor_id
)
INSERT INTO ledger_entries (transfer_id, account, vendor_id, amount_paise)
SELECT b.id, e.account, CASE WHEN e.account = 'vendor_balance' THEN b.vendor_id END, e.sign * c.commission_paise
  FROM booked b
  JOIN cash_collections c ON 'cash_collection:' || c.id = b.source
 CROSS JOIN (VALUES ('vendor_balance', 1), ('commission_income', -1)) AS e (account, sign);

-- +goose Down
-- Orders whose cash is still to be confirmed go back to what the old rule
-- would have called them, so that the old code reads its own data.
UPDATE orders SET payment_status = 'paid'
 WHERE payment_method = 'cod' AND status = 'delivered' AND payment_status IN ('cod_due', 'cod_short');
DROP INDEX orders_cash_short_idx;
DROP INDEX orders_cash_to_record_idx;
DROP TABLE ledger_entries;
DROP TABLE ledger_transfers;
DROP FUNCTION ledger_transfer_must_balance();
DROP TABLE cash_collections;
DROP FUNCTION money_rows_are_append_only();
ALTER TABLE orders DROP CONSTRAINT orders_payment_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_status_check
    CHECK (payment_status IN ('pending', 'cod_due', 'paid', 'failed', 'refunded', 'void'));
ALTER TABLE orders DROP COLUMN commission_bps;
