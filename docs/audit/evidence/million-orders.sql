\set ON_ERROR_STOP on
\timing off
-- One million orders over the past year, between the fixture's customers and shops.
CREATE TEMP TABLE a AS SELECT row_number() OVER () - 1 AS n, id, user_id, location FROM addresses;
CREATE TEMP TABLE v AS SELECT row_number() OVER () - 1 AS n, id FROM vendors;
INSERT INTO orders (customer_id, vendor_id, address_id, address_snapshot, delivery_location, status, payment_method, payment_status,
                    subtotal_paise, cutting_paise, delivery_fee_paise, total_paise, commission_bps, placed_at, idempotency_key, request_hash, created_at)
SELECT a.user_id, v.id, a.id, '{"label":"Home","line1":"x","city":"Kolkata","pincode":"700019"}'::jsonb, a.location,
       CASE WHEN g % 100 < 90 THEN 'delivered' WHEN g % 100 < 95 THEN 'cancelled' WHEN g % 100 < 98 THEN 'declined' ELSE 'placed' END,
       'cod', 'cod_due', 30000, 0, 0, 30000, 1000, now() - g * interval '30 seconds', 'volume-' || g, sha256(('volume-' || g)::bytea), now() - g * interval '30 seconds'
  FROM generate_series(1, 1000000) g
  JOIN a ON a.n = g % (SELECT count(*) FROM a)
  JOIN v ON v.n = (g * 7) % (SELECT count(*) FROM v);
-- Five problems still open among the newest orders, and two thousand resolved through the year.
INSERT INTO order_issues (order_id, customer_id, vendor_id, kind, status)
SELECT id, customer_id, vendor_id, 'not_fresh', 'open' FROM orders WHERE status = 'delivered' ORDER BY created_at DESC LIMIT 5;
INSERT INTO order_issues (order_id, customer_id, vendor_id, kind, status, resolution, resolved_at)
SELECT id, customer_id, vendor_id, 'not_fresh', 'resolved', 'Refunded in cash.', now()
  FROM orders o WHERE status = 'delivered' AND right(idempotency_key, 3) = '500'
   AND NOT EXISTS (SELECT 1 FROM order_issues i WHERE i.order_id = o.id) LIMIT 2000;
ANALYZE orders; ANALYZE order_issues;
SELECT count(*) AS orders, pg_size_pretty(pg_total_relation_size('orders')) AS size_with_indexes FROM orders;
