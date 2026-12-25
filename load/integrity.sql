-- What the database itself says after a load test. Run load/baseline.sql
-- before the test and this after it, against the same database:
--
--   psql "$DATABASE_URL" -f load/integrity.sql
--
-- Every check should say "ok". A k6 script can only count the answers it was
-- given; this is the other half, counted where the orders and the fish are.

\set ON_ERROR_STOP on

-- 1. No listing has less than nothing.
SELECT 'no negative stock' AS "check",
       CASE WHEN count(*) = 0 THEN 'ok' ELSE count(*) || ' listings below zero' END AS result
  FROM vendor_items WHERE stock_grams < 0;

-- 2. A listing that says it is on sale has at least one minimum order of fish.
SELECT 'on sale means orderable' AS "check",
       CASE WHEN count(*) = 0 THEN 'ok' ELSE count(*) || ' listings on sale without the stock' END AS result
  FROM vendor_items WHERE status = 'in_stock' AND stock_grams < min_order_grams;

-- 3. Stock is conserved: what a listing held before the test is what it holds
--    now plus what the test's orders still have. Declined and cancelled
--    orders have given theirs back.
WITH held AS (
    SELECT oi.vendor_item_id, sum(oi.quantity_grams) AS grams
      FROM order_items oi
      JOIN orders o ON o.id = oi.order_id
     WHERE o.created_at >= (SELECT min(taken_at) FROM load_stock_baseline)
       AND o.status NOT IN ('declined', 'cancelled', 'payment_failed')
     GROUP BY oi.vendor_item_id
)
SELECT 'stock is conserved' AS "check",
       CASE WHEN count(*) = 0 THEN 'ok'
            ELSE count(*) || ' listings where what was there is not what is left plus what was sold' END AS result
  FROM load_stock_baseline b
  JOIN vendor_items i ON i.id = b.id
  LEFT JOIN held h ON h.vendor_item_id = i.id
 WHERE b.stock_grams <> i.stock_grams + coalesce(h.grams, 0);

-- 4. One press of "Place order" is one order.
SELECT 'one order per idempotency key' AS "check",
       CASE WHEN count(*) = 0 THEN 'ok' ELSE count(*) || ' keys with more than one order' END AS result
  FROM (SELECT 1 FROM orders GROUP BY customer_id, idempotency_key HAVING count(*) > 1) dup;

-- 5. Nobody has more orders under way than one account is allowed (three).
SELECT 'open orders per customer' AS "check",
       CASE WHEN coalesce(max(n), 0) <= 3 THEN 'ok' ELSE 'a customer has ' || max(n) || ' orders under way' END AS result
  FROM (SELECT count(*) AS n FROM orders
         WHERE status NOT IN ('delivered', 'declined', 'cancelled', 'payment_failed')
         GROUP BY customer_id) under_way;

-- 6. An order's lines add up to its subtotal. (That the total is the sum of
--    its parts is a constraint on the table and cannot be otherwise.)
SELECT 'lines add up' AS "check",
       CASE WHEN count(*) = 0 THEN 'ok' ELSE count(*) || ' orders whose lines do not add up' END AS result
  FROM orders o
 WHERE o.subtotal_paise + o.cutting_paise <> (SELECT coalesce(sum(line_total_paise), 0) FROM order_items WHERE order_id = o.id);

-- 7. Every order has its history, and the history ends where the order is.
SELECT 'history matches status' AS "check",
       CASE WHEN count(*) = 0 THEN 'ok' ELSE count(*) || ' orders whose last event is not their status' END AS result
  FROM orders o
 WHERE o.status IS DISTINCT FROM (SELECT e.to_status FROM order_events e WHERE e.order_id = o.id ORDER BY e.id DESC LIMIT 1);

-- 8. The ledger balances: every transfer adds up to nothing, and so do all
--    the accounts together. (A transfer that does not balance cannot be
--    committed; this is that rule looked at from outside.)
SELECT 'ledger balances' AS "check",
       CASE WHEN crooked = 0 AND total = 0 THEN 'ok'
            ELSE crooked || ' transfers do not balance; the accounts add up to ' || total || ' paise' END AS result
  FROM (SELECT (SELECT count(*) FROM (SELECT 1 FROM ledger_entries GROUP BY transfer_id HAVING sum(amount_paise) <> 0) t) AS crooked,
               (SELECT coalesce(sum(amount_paise), 0) FROM ledger_entries) AS total) books;

-- 9. A cash order is paid, or short, exactly when its cash has been recorded,
--    and what is recorded matches: paid means the whole bill, short means less.
SELECT 'paid means collected' AS "check",
       CASE WHEN count(*) = 0 THEN 'ok' ELSE count(*) || ' cash orders whose payment status and collection disagree' END AS result
  FROM orders o
  LEFT JOIN cash_collections c ON c.order_id = o.id
 WHERE o.payment_method = 'cod'
   AND ((o.payment_status IN ('paid', 'cod_short')) <> (c.id IS NOT NULL)
        OR (c.id IS NOT NULL AND (o.status <> 'delivered' OR c.due_paise <> o.total_paise
                                  OR (o.payment_status = 'paid') <> (c.collected_paise = c.due_paise))));

-- 10. The commission each shop owes by the ledger is the commission on the
--     cash it recorded: nothing booked twice, nothing left unbooked.
SELECT 'commission matches collections' AS "check",
       CASE WHEN count(*) = 0 THEN 'ok' ELSE count(*) || ' shops whose ledger and collections disagree' END AS result
  FROM (SELECT vendor_id, sum(commission_paise) AS paise FROM cash_collections GROUP BY vendor_id) collected
  FULL JOIN (SELECT e.vendor_id, sum(e.amount_paise) AS paise
               FROM ledger_entries e JOIN ledger_transfers t ON t.id = e.transfer_id
              WHERE e.account = 'vendor_balance' AND t.kind = 'cod_commission'
              GROUP BY e.vendor_id) booked USING (vendor_id)
 WHERE coalesce(collected.paise, 0) <> coalesce(booked.paise, 0);

-- For the record: what the test left behind.
SELECT status, count(*) AS orders, sum(total_paise) / 100 AS rupees
  FROM orders
 WHERE created_at >= (SELECT min(taken_at) FROM load_stock_baseline)
 GROUP BY status ORDER BY status;
