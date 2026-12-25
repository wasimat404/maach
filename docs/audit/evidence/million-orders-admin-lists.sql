-- The admin's order lists against a million orders, as the API sends them.
-- Run once without the index of migration 26 and under a kept (generic) plan,
-- and once with the index and plans made for the values, which is how the
-- API's connections are now set.
\pset pager off
PREPARE admin_old(uuid, text[], timestamptz, timestamptz, text, timestamptz, uuid, int) AS
SELECT * FROM orders
 WHERE ($1::uuid IS NULL OR orders.vendor_id = $1::uuid)
   AND ($2::text[] IS NULL OR orders.status = ANY ($2::text[]))
   AND ($3::timestamptz IS NULL OR orders.created_at >= $3::timestamptz)
   AND ($4::timestamptz IS NULL OR orders.created_at < $4::timestamptz)
   AND ($5::text IS NULL OR EXISTS (SELECT 1 FROM order_issues i WHERE i.order_id = orders.id AND i.status = $5::text))
   AND ($6::timestamptz IS NULL OR (orders.created_at, orders.id) < ($6::timestamptz, $7::uuid))
 ORDER BY orders.created_at DESC, orders.id DESC LIMIT $8;
PREPARE issues_new(text, uuid, text[], timestamptz, timestamptz, timestamptz, uuid, int) AS
SELECT orders.* FROM order_issues i JOIN orders ON orders.id = i.order_id
 WHERE i.status = $1
   AND ($2::uuid IS NULL OR orders.vendor_id = $2::uuid)
   AND ($3::text[] IS NULL OR orders.status = ANY ($3::text[]))
   AND ($4::timestamptz IS NULL OR orders.created_at >= $4::timestamptz)
   AND ($5::timestamptz IS NULL OR orders.created_at < $5::timestamptz)
   AND ($6::timestamptz IS NULL OR (orders.created_at, orders.id) < ($6::timestamptz, $7::uuid))
 ORDER BY orders.created_at DESC, orders.id DESC LIMIT $8;

\echo '######## BEFORE: no index leading with status'
DROP INDEX IF EXISTS orders_status_created_idx;
SET plan_cache_mode = force_custom_plan;
\echo '== a status nothing is in (out_for_delivery)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF) EXECUTE admin_old(NULL, '{out_for_delivery}', NULL, NULL, NULL, NULL, NULL, 51);
\echo '== problems still open (five exist), asked of every order'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF) EXECUTE admin_old(NULL, NULL, NULL, NULL, 'open', NULL, NULL, 51);
SET plan_cache_mode = force_generic_plan;
\echo '== a deep page of every order, under a kept plan'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF) EXECUTE admin_old(NULL, NULL, NULL, NULL, NULL, now() - interval '300 days', '00000000-0000-0000-0000-000000000000', 51);

\echo '######## AFTER: migration 26, the problem queue from the reports, plans made for the values'
CREATE INDEX orders_status_created_idx ON orders (status, created_at DESC, id DESC);
ANALYZE orders;
SET plan_cache_mode = force_custom_plan;
\echo '== a status nothing is in (out_for_delivery)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF) EXECUTE admin_old(NULL, '{out_for_delivery}', NULL, NULL, NULL, NULL, NULL, 51);
\echo '== problems still open (five exist), from the reports'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF) EXECUTE issues_new('open', NULL, NULL, NULL, NULL, NULL, NULL, 51);
\echo '== a deep page of every order'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF) EXECUTE admin_old(NULL, NULL, NULL, NULL, NULL, now() - interval '300 days', '00000000-0000-0000-0000-000000000000', 51);
