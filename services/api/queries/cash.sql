-- name: CreateCashCollection :one
-- One per order. A second for the same order inserts nothing and returns no
-- row; the caller reads the first and compares.
INSERT INTO cash_collections (order_id, vendor_id, due_paise, collected_paise, commission_paise,
                              collector_role, collected_by, note, collected_at)
VALUES (@order_id, @vendor_id, @due_paise, @collected_paise, @commission_paise,
        @collector_role, @collected_by, @note, @collected_at)
ON CONFLICT (order_id) DO NOTHING
RETURNING *;

-- name: GetCashCollectionForOrder :one
SELECT * FROM cash_collections WHERE order_id = @order_id;

-- name: ListCashCollectionsForOrders :many
SELECT * FROM cash_collections WHERE order_id = ANY (@order_ids::uuid[]);

-- name: SetOrderPaymentStatus :one
-- Only what records a payment calls this; the order's status is not its to
-- change.
UPDATE orders SET payment_status = @payment_status WHERE id = @id
RETURNING *;
