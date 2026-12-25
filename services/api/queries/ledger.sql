-- name: CreateLedgerTransfer :one
-- Books a fact once. A second attempt to book the same fact under the same
-- kind inserts nothing and returns no row; the caller then looks the first up.
INSERT INTO ledger_transfers (kind, source, order_id, vendor_id, note, created_by)
VALUES (@kind, @source, @order_id, @vendor_id, @note, @created_by)
ON CONFLICT ON CONSTRAINT ledger_transfers_one_per_fact DO NOTHING
RETURNING id;

-- name: GetLedgerTransferBySource :one
SELECT * FROM ledger_transfers WHERE kind = @kind AND source = @source;

-- name: CreateLedgerEntries :copyfrom
INSERT INTO ledger_entries (transfer_id, account, vendor_id, amount_paise)
VALUES (@transfer_id, @account, @vendor_id, @amount_paise);

-- name: ListLedgerEntriesForTransfer :many
SELECT * FROM ledger_entries WHERE transfer_id = @transfer_id ORDER BY id;

-- name: VendorBalance :one
-- The sum of a shop's entries: positive when the shop owes the platform,
-- negative when the platform owes the shop.
SELECT coalesce(sum(amount_paise), 0)::bigint AS balance_paise
  FROM ledger_entries
 WHERE vendor_id = @vendor_id AND account = 'vendor_balance';

-- name: AccountBalance :one
-- The sum of every entry in one account, across shops.
SELECT coalesce(sum(amount_paise), 0)::bigint AS balance_paise
  FROM ledger_entries
 WHERE account = @account;
