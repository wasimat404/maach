-- name: CountLiveRegularOrders :one
-- How many regular orders a customer has that are not ended, for the cap.
SELECT count(*)::integer FROM regular_orders WHERE customer_id = @customer_id AND status <> 'ended';

-- name: CreateRegularOrder :one
INSERT INTO regular_orders (customer_id, vendor_id, address_id, weekdays, place_at_minute, max_total_paise, starts_on)
VALUES (@customer_id, @vendor_id, @address_id, @weekdays, @place_at_minute, @max_total_paise, @starts_on)
RETURNING *;

-- name: AddRegularOrderItems :batchexec
INSERT INTO regular_order_items (regular_order_id, line_number, vendor_item_id, cut_code, quantity_grams)
VALUES (@regular_order_id, @line_number, @vendor_item_id, @cut_code, @quantity_grams);

-- name: ListRegularOrders :many
-- A customer's regular orders that are not ended, newest first. They are few:
-- CountLiveRegularOrders caps them.
SELECT * FROM regular_orders
 WHERE customer_id = @customer_id AND status <> 'ended'
 ORDER BY created_at DESC, id DESC;

-- name: GetRegularOrder :one
SELECT * FROM regular_orders WHERE id = @id;

-- name: LockRegularOrder :one
SELECT * FROM regular_orders WHERE id = @id FOR UPDATE;

-- name: UpdateRegularOrder :one
-- Changes what was given and leaves the rest. max_total_paise can be cleared,
-- so it has a flag saying whether it was sent at all.
UPDATE regular_orders
   SET weekdays        = coalesce(sqlc.narg('weekdays')::smallint[], weekdays),
       place_at_minute = coalesce(sqlc.narg('place_at_minute'), place_at_minute),
       max_total_paise = CASE WHEN @set_max_total::boolean THEN sqlc.narg('max_total_paise') ELSE max_total_paise END,
       status          = coalesce(sqlc.narg('status'), status),
       starts_on       = coalesce(sqlc.narg('starts_on')::date, starts_on)
 WHERE id = @id
RETURNING *;

-- name: ListRegularOrderItems :many
-- The lines of some regular orders with what each is called now: the fish as
-- the shop lists it, and the cut.
SELECT sqlc.embed(ri), sqlc.embed(f), i.names_override, t.names AS cut_names
  FROM regular_order_items ri
  JOIN vendor_items i ON i.id = ri.vendor_item_id
  JOIN fish f ON f.id = i.fish_id
  JOIN cut_types t ON t.code = ri.cut_code
 WHERE ri.regular_order_id = ANY (@regular_order_ids::uuid[])
 ORDER BY ri.regular_order_id, ri.line_number;

-- name: ListRegularOrderParties :many
-- The shop and the address of some regular orders, as much as their list shows.
SELECT r.id AS regular_order_id, v.name AS vendor_name, v.slug AS vendor_slug,
       a.label AS address_label, a.line1 AS address_line1, (a.deleted_at IS NOT NULL)::boolean AS address_removed
  FROM regular_orders r
  JOIN vendors v ON v.id = r.vendor_id
  JOIN addresses a ON a.id = r.address_id
 WHERE r.id = ANY (@regular_order_ids::uuid[]);

-- name: ListRecentRegularOrderRuns :many
-- The last few days of each of some regular orders, newest first, with the
-- number of the order where one was placed.
SELECT x.regular_order_id, x.run_on, x.outcome, x.reason, x.order_id, o.number AS order_number
  FROM regular_orders r
  CROSS JOIN LATERAL (SELECT *
                        FROM regular_order_runs runs
                       WHERE runs.regular_order_id = r.id
                       ORDER BY runs.run_on DESC
                       LIMIT @each) x
  LEFT JOIN orders o ON o.id = x.order_id
 WHERE r.id = ANY (@regular_order_ids::uuid[])
 ORDER BY x.regular_order_id, x.run_on DESC;

-- name: ListDueRegularOrders :many
-- The active regular orders that fall on today, whose time of day has come,
-- and that have no row for today yet, in the order of their times. Keyset on
-- (place_at_minute, id) so that a sweep can walk past the ones it is leaving
-- for a later try. Walks regular_orders_due_idx.
--
-- A suspended account's are left out. Suspension stops a person signing in;
-- it has to stop the platform ordering fish in their name as well.
SELECT r.*
  FROM regular_orders r
  JOIN users u ON u.id = r.customer_id AND u.status = 'active'
 WHERE r.status = 'active'
   AND r.place_at_minute <= @minute_now
   AND (r.place_at_minute, r.id) > (@after_minute::smallint, @after_id::uuid)
   AND @weekday::smallint = ANY (r.weekdays)
   AND r.starts_on <= @today::date
   AND NOT EXISTS (SELECT 1 FROM regular_order_runs x
                    WHERE x.regular_order_id = r.id AND x.run_on = @today::date)
 ORDER BY r.place_at_minute, r.id
 LIMIT @batch;

-- name: RecordRegularOrderRun :one
-- Writes down what happened on a day. Of two workers that dealt with the same
-- day, one inserts and the other is told it did not, and stays quiet.
--
-- With one exception: a day on record as skipped whose order turns out to
-- have been placed is corrected, and the caller is told it wrote something.
-- An order that exists outranks anybody's note that it does not.
INSERT INTO regular_order_runs (regular_order_id, run_on, outcome, reason, order_id)
VALUES (@regular_order_id, @run_on, @outcome, @reason, @order_id)
ON CONFLICT ON CONSTRAINT regular_order_runs_one_a_day DO UPDATE
   SET outcome = 'placed', reason = NULL, order_id = excluded.order_id
 WHERE regular_order_runs.outcome = 'skipped' AND excluded.outcome = 'placed'
RETURNING id;
