-- +goose Up
-- The admin's order list narrowed to a status, newest first.
--
-- Nothing led with status but the shop's own index (vendor_id, status, ...),
-- which is no use across shops. So the admin's list for one status was read
-- by walking every order from the newest and discarding the rest; for a
-- status that few orders are in, that is nearly all of them. Measured on a
-- million orders: a status nothing was in read every order (a million
-- buffers, six and a half seconds, past the statement timeout). A status has
-- eleven values, so this index is small next to the table.
--
-- On a table already large this is built while holding a lock that stops
-- orders being placed. It goes in before there are orders to stop; a later
-- index on a big table should be built CONCURRENTLY, outside a transaction.
CREATE INDEX orders_status_created_idx ON orders (status, created_at DESC, id DESC);

-- +goose Down
DROP INDEX orders_status_created_idx;
