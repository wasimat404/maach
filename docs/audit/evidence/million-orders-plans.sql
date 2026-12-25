\set ON_ERROR_STOP on
\pset pager off
\echo '== 1. a customer''s orders, newest first (first page)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF, SUMMARY ON)
SELECT * FROM orders WHERE customer_id = (SELECT customer_id FROM orders LIMIT 1) ORDER BY created_at DESC, id DESC LIMIT 21;
\echo '== 2. a shop''s orders waiting to be accepted'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF, SUMMARY ON)
SELECT * FROM orders WHERE vendor_id = (SELECT vendor_id FROM orders LIMIT 1) AND status = ANY ('{placed}') ORDER BY created_at DESC, id DESC LIMIT 51;
\echo '== 3. a shop''s orders, all statuses, deep page (keyset after the 5000th)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF, SUMMARY ON)
SELECT * FROM orders WHERE vendor_id = (SELECT vendor_id FROM orders LIMIT 1)
   AND (created_at, id) < (now() - interval '300 days', '00000000-0000-0000-0000-000000000000'::uuid) ORDER BY created_at DESC, id DESC LIMIT 51;
\echo '== 4. admin: every order, newest first'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF, SUMMARY ON)
SELECT * FROM orders ORDER BY created_at DESC, id DESC LIMIT 51;
\echo '== 5. admin: orders waiting on a shop (status = placed)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF, SUMMARY ON)
SELECT * FROM orders WHERE status = ANY ('{placed}') ORDER BY created_at DESC, id DESC LIMIT 51;
\echo '== 6. admin: orders that were declined (a rarer status)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF, SUMMARY ON)
SELECT * FROM orders WHERE status = ANY ('{declined}') ORDER BY created_at DESC, id DESC LIMIT 51;
\echo '== 7. admin: orders with a problem still open (five exist)'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF, SUMMARY ON)
SELECT * FROM orders WHERE EXISTS (SELECT 1 FROM order_issues i WHERE i.order_id = orders.id AND i.status = 'open') ORDER BY created_at DESC, id DESC LIMIT 51;
\echo '== 8. the worker: orders a shop has left unanswered'
EXPLAIN (ANALYZE, BUFFERS, COSTS OFF, TIMING OFF, SUMMARY ON)
SELECT id FROM orders WHERE status = 'placed' AND placed_at < now() - interval '10 minutes' ORDER BY placed_at LIMIT 100;
