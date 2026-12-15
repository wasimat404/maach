-- +goose Up

-- A store's orders by the day they were placed and by the day they were
-- delivered: what it received and sold today, and later what a payout period
-- holds. Without these the questions read every order the store has ever had.
CREATE INDEX orders_vendor_placed_idx ON orders (vendor_id, placed_at) WHERE placed_at IS NOT NULL;
CREATE INDEX orders_vendor_delivered_idx ON orders (vendor_id, delivered_at) WHERE delivered_at IS NOT NULL;

-- +goose Down
DROP INDEX orders_vendor_delivered_idx;
DROP INDEX orders_vendor_placed_idx;
