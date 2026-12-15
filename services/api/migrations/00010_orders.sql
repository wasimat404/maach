-- +goose Up

-- Order numbers a person can read out over the phone: FC-20001, FC-20002, ...
-- A sequence, so two orders placed in the same instant cannot share one. Gaps
-- are expected (a rolled-back order still uses up its number) and harmless.
CREATE SEQUENCE order_number_seq START WITH 20001;

-- One order: one customer buying from one store, delivered to one address.
-- All money is integer paise. Prices are worked out by the server from the
-- store's listings when the order is created and never change afterwards.
CREATE TABLE orders (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    number              text NOT NULL UNIQUE DEFAULT ('FC-' || nextval('order_number_seq')),
    customer_id         uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    vendor_id           uuid NOT NULL REFERENCES vendors (id) ON DELETE RESTRICT,
    -- The address as it was when the order was placed. The customer may edit
    -- or remove the address later; the rider still needs to know where this
    -- order went, so the order carries its own copy and its own point.
    address_id          uuid NOT NULL REFERENCES addresses (id) ON DELETE RESTRICT,
    address_snapshot    jsonb NOT NULL CHECK (jsonb_typeof(address_snapshot) = 'object'),
    delivery_location   geography(Point, 4326) NOT NULL,
    -- Written only by orders.Transition (and the insert that creates the row).
    -- See docs/HANDOFF.md section 5 for the machine.
    status              text NOT NULL
                        CHECK (status IN ('created', 'placed', 'accepted', 'preparing', 'ready_for_pickup',
                                          'out_for_delivery', 'delivered', 'payment_failed', 'declined', 'cancelled')),
    payment_method      text NOT NULL CHECK (payment_method IN ('razorpay', 'cod')),
    -- pending:  an online payment has been started and not finished.
    -- cod_due:  cash will be collected at the door.
    -- paid:     the money has been received.
    -- failed:   an online payment failed or ran out of time.
    -- refunded: money that was received has been sent back.
    -- void:     the order ended before any money changed hands.
    payment_status      text NOT NULL
                        CHECK (payment_status IN ('pending', 'cod_due', 'paid', 'failed', 'refunded', 'void')),
    subtotal_paise      integer NOT NULL CHECK (subtotal_paise > 0),
    cutting_paise       integer NOT NULL CHECK (cutting_paise >= 0),
    delivery_fee_paise  integer NOT NULL CHECK (delivery_fee_paise >= 0),
    discount_paise      integer NOT NULL DEFAULT 0 CHECK (discount_paise >= 0),
    total_paise         integer NOT NULL CHECK (total_paise > 0),
    customer_note       text CHECK (char_length(customer_note) <= 500),
    decline_reason      text CHECK (char_length(decline_reason) <= 200),
    -- Delivery is as soon as possible at launch; the slot columns are kept for
    -- scheduled delivery (handoff OPEN item 5).
    scheduled_slot_start timestamptz,
    scheduled_slot_end   timestamptz,
    placed_at           timestamptz,
    accepted_at         timestamptz,
    ready_at            timestamptz,
    picked_up_at        timestamptz,
    delivered_at        timestamptz,
    cancelled_at        timestamptz,
    -- The client's Idempotency-Key and a hash of what it asked for with it. A
    -- retry with the same key returns the same order; the same key with a
    -- different cart is refused.
    idempotency_key     text NOT NULL CHECK (char_length(idempotency_key) BETWEEN 8 AND 64),
    request_hash        bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT orders_total_adds_up
        CHECK (total_paise = subtotal_paise + cutting_paise + delivery_fee_paise - discount_paise),
    CONSTRAINT orders_slot_is_all_or_nothing
        CHECK ((scheduled_slot_start IS NULL) = (scheduled_slot_end IS NULL)),
    -- Keys are scoped to the customer: one person's key can never collide with,
    -- or reveal, another person's order.
    CONSTRAINT orders_idempotency_key_per_customer UNIQUE (customer_id, idempotency_key)
);

-- The vendor's order list, by status, newest first.
CREATE INDEX orders_vendor_status_idx ON orders (vendor_id, status, created_at DESC, id DESC);
-- The vendor's and the admin's lists across statuses.
CREATE INDEX orders_vendor_created_idx ON orders (vendor_id, created_at DESC, id DESC);
CREATE INDEX orders_created_idx ON orders (created_at DESC, id DESC);
-- A customer's order history.
CREATE INDEX orders_customer_idx ON orders (customer_id, created_at DESC, id DESC);
-- Every geography column carries a GIST index (handoff, section 3); this one
-- answers "which orders went to this area".
CREATE INDEX orders_delivery_location_gist ON orders USING gist (delivery_location);
-- The worker's question: which orders has a vendor left unanswered for too long?
CREATE INDEX orders_awaiting_vendor_idx ON orders (placed_at) WHERE status = 'placed';

CREATE TRIGGER orders_set_updated_at
    BEFORE UPDATE ON orders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- What was bought, with the names and prices of the moment. A line is a weight
-- of one listing in one cut; nothing here is read back from vendor_items later.
CREATE TABLE order_items (
    id                         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id                   uuid NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    vendor_item_id             uuid NOT NULL REFERENCES vendor_items (id) ON DELETE RESTRICT,
    fish_name_snapshot         jsonb NOT NULL
                               CHECK (jsonb_typeof(fish_name_snapshot) = 'object'
                                      AND btrim(coalesce(fish_name_snapshot ->> 'en', '')) <> ''),
    -- Where the line stood in the customer's cart, from 1. The order is shown
    -- to the customer and packed by the store in that sequence.
    line_number                smallint NOT NULL CHECK (line_number BETWEEN 1 AND 30),
    cut_code                   text NOT NULL REFERENCES cut_types (code) ON DELETE RESTRICT,
    quantity_grams             integer NOT NULL CHECK (quantity_grams > 0),
    price_per_kg_paise         integer NOT NULL CHECK (price_per_kg_paise > 0),
    cut_surcharge_per_kg_paise integer NOT NULL CHECK (cut_surcharge_per_kg_paise >= 0),
    line_total_paise           integer NOT NULL CHECK (line_total_paise > 0),
    created_at                 timestamptz NOT NULL DEFAULT now(),
    updated_at                 timestamptz NOT NULL DEFAULT now(),
    -- The same fish in the same cut is one line with a larger weight.
    CONSTRAINT order_items_one_line_per_cut UNIQUE (order_id, vendor_item_id, cut_code),
    -- Also the index that reads an order's lines back in sequence.
    CONSTRAINT order_items_line_numbers_are_distinct UNIQUE (order_id, line_number)
);

CREATE TRIGGER order_items_set_updated_at
    BEFORE UPDATE ON order_items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The audit trail: one row per status change. A row is never changed once
-- written, so the table has no updated_at, and a trigger below refuses any
-- UPDATE. The id is a counter so that a client following an order can ask for
-- "everything after the last one I saw".
CREATE TABLE order_events (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id      uuid NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    -- NULL for the event that creates the order.
    from_status   text,
    to_status     text NOT NULL,
    -- NULL when the system acted (a timeout, a payment webhook).
    actor_user_id uuid REFERENCES users (id) ON DELETE RESTRICT,
    actor_role    text NOT NULL CHECK (actor_role IN ('customer', 'vendor', 'admin', 'system')),
    note          text CHECK (char_length(note) <= 200),
    created_at    timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT order_events_system_has_no_user
        CHECK ((actor_role = 'system') = (actor_user_id IS NULL))
);

CREATE INDEX order_events_order_idx ON order_events (order_id, id);

-- +goose StatementBegin
CREATE FUNCTION order_events_are_append_only() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'order_events rows cannot be changed'
        USING ERRCODE = 'restrict_violation';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER order_events_no_update
    BEFORE UPDATE ON order_events
    FOR EACH ROW EXECUTE FUNCTION order_events_are_append_only();

-- +goose Down
DROP TABLE order_events;
DROP FUNCTION order_events_are_append_only();
DROP TABLE order_items;
DROP TABLE orders;
DROP SEQUENCE order_number_seq;
