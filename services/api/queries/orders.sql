-- name: GetStoreForCheckout :one
-- The store an order is for, and whether its delivery circle covers the point.
-- Measured on the sphere, like every other coverage check (see internal/geo).
SELECT sqlc.embed(v),
       ST_DWithin(v.location, @deliver_to::geography, v.delivery_radius_m, false)::boolean AS delivers
  FROM vendors v
 WHERE v.id = @id
   AND v.status = 'approved';

-- name: ListItemsForQuote :many
-- The listings a cart names, as they are right now. Listings of another store,
-- and removed ones, are simply absent.
SELECT sqlc.embed(i), sqlc.embed(f)
  FROM vendor_items i
  JOIN fish f ON f.id = i.fish_id
 WHERE i.id = ANY (@ids::uuid[])
   AND i.vendor_id = @vendor_id
   AND i.deleted_at IS NULL;

-- name: LockItemsForOrder :many
-- The same rows, locked until the order commits so that price and stock cannot
-- move under it. Always in id order: two orders that share two fish lock them
-- in the same sequence and so cannot deadlock.
SELECT sqlc.embed(i), sqlc.embed(f)
  FROM vendor_items i
  JOIN fish f ON f.id = i.fish_id
 WHERE i.id = ANY (@ids::uuid[])
   AND i.vendor_id = @vendor_id
   AND i.deleted_at IS NULL
 ORDER BY i.id
   FOR UPDATE OF i;

-- name: TakeStock :batchone
-- The one statement that sells fish. It cannot take stock below zero whatever
-- else is running: no row comes back when there is not enough left. An item
-- that can no longer fill its smallest order goes off sale in the same breath,
-- which keeps the table's own rule (in_stock means orderable) true. Returns
-- the status the item is left in.
--
-- Sent as a batch, one statement per listing in the order, so that an order
-- for many fish costs one round trip here and not one each. The listings are
-- locked while this runs; the shorter that is, the more orders a popular fish
-- can take.
UPDATE vendor_items
   SET stock_grams = stock_grams - @grams,
       status = CASE WHEN stock_grams - @grams < min_order_grams THEN 'sold_out' ELSE status END
 WHERE id = @id
   AND status = 'in_stock'
   AND stock_grams >= @grams
RETURNING status;

-- name: ReturnStock :exec
-- Puts back what an order that fell through had taken. An item that sold out
-- through orders goes back on sale once it can fill an order again; one the
-- vendor switched off or hid stays as the vendor left it. A listing removed in
-- the meantime still gets its grams back: the row is kept, and the count stays
-- honest.
--
-- The count never goes above 2,000 kg, the most a store may enter itself
-- (the bound on stock_grams in inventory/handler.go). A store that refilled to the limit while an order
-- was open would otherwise end up over it, and one that did so on purpose,
-- again and again, could walk the column to where it overflows and the order
-- returning stock can no longer be declined at all.
UPDATE vendor_items
   SET stock_grams = LEAST(stock_grams::bigint + @grams::int, 2000000)::int,
       status = CASE WHEN status = 'sold_out' AND stock_grams::bigint + @grams::int >= min_order_grams
                     THEN 'in_stock' ELSE status END
 WHERE id = @id;

-- name: CreateOrder :one
INSERT INTO orders (customer_id, vendor_id, address_id, address_snapshot, delivery_location,
                    status, payment_method, payment_status,
                    subtotal_paise, cutting_paise, delivery_fee_paise, total_paise, commission_bps,
                    customer_note, placed_at, idempotency_key, request_hash)
VALUES (@customer_id, @vendor_id, @address_id, @address_snapshot, @delivery_location,
        @status, @payment_method, @payment_status,
        @subtotal_paise, @cutting_paise, @delivery_fee_paise, @total_paise, @commission_bps,
        @customer_note, @placed_at, @idempotency_key, @request_hash)
RETURNING *;

-- name: CreateOrderItems :batchexec
-- One statement per line of the cart, sent together.
INSERT INTO order_items (order_id, line_number, vendor_item_id, fish_name_snapshot, cut_code, quantity_grams,
                         price_per_kg_paise, cut_surcharge_per_kg_paise, line_total_paise,
                         after_cut_min_percent, after_cut_max_percent, pieces_per_kg_min, pieces_per_kg_max)
VALUES (@order_id, @line_number, @vendor_item_id, @fish_name_snapshot, @cut_code, @quantity_grams,
        @price_per_kg_paise, @cut_surcharge_per_kg_paise, @line_total_paise,
        @after_cut_min_percent, @after_cut_max_percent, @pieces_per_kg_min, @pieces_per_kg_max);

-- name: CreateOrderEvent :one
INSERT INTO order_events (order_id, from_status, to_status, actor_user_id, actor_role, note)
VALUES (@order_id, @from_status, @to_status, @actor_user_id, @actor_role, @note)
RETURNING *;

-- name: CountOrdersInHand :one
-- What decides whether a customer may place another order: how many of theirs
-- are still on their way, and how many came to nothing since the given time.
-- An order is dated by when it was placed, which is the service's clock, like
-- the time it is compared with.
SELECT count(*) FILTER (WHERE status IN ('created', 'placed', 'accepted', 'preparing',
                                         'ready_for_pickup', 'out_for_delivery'))::int AS unfinished,
       count(*) FILTER (WHERE status IN ('declined', 'cancelled')
                          AND coalesce(placed_at, created_at) > @since::timestamptz)::int AS fell_through
  FROM orders
 WHERE customer_id = @customer_id
   AND (coalesce(placed_at, created_at) > @since::timestamptz
        OR status IN ('created', 'placed', 'accepted', 'preparing', 'ready_for_pickup', 'out_for_delivery'));

-- name: GetOrderByIdempotencyKey :one
SELECT * FROM orders WHERE customer_id = @customer_id AND idempotency_key = @idempotency_key;

-- name: GetOrder :one
SELECT * FROM orders WHERE id = @id;

-- name: LockOrder :one
-- Held for the length of one status change, so two actors (a vendor accepting,
-- a customer cancelling) are decided one after the other.
SELECT * FROM orders WHERE id = @id FOR UPDATE;

-- name: SetOrderStatus :one
-- Only orders.Transition calls this. Each timestamp is stamped when its status
-- is reached, with the moment the service gives: the same clock that stamped
-- placed_at and that the ten-minute timeout is measured by, not the
-- database's, so that an order's times all come from one place.
UPDATE orders
   SET status         = @status,
       payment_status = @payment_status,
       decline_reason = coalesce(sqlc.narg('decline_reason'), decline_reason),
       accepted_at    = CASE WHEN @status::text = 'accepted'         THEN @at::timestamptz ELSE accepted_at END,
       ready_at       = CASE WHEN @status::text = 'ready_for_pickup' THEN @at::timestamptz ELSE ready_at END,
       picked_up_at   = CASE WHEN @status::text = 'out_for_delivery' THEN @at::timestamptz ELSE picked_up_at END,
       delivered_at   = CASE WHEN @status::text = 'delivered'        THEN @at::timestamptz ELSE delivered_at END,
       cancelled_at   = CASE WHEN @status::text = 'cancelled'        THEN @at::timestamptz ELSE cancelled_at END
 WHERE id = @id
RETURNING *;

-- name: ListOrderItems :many
-- The lines of several orders at once, each order's in the sequence of its cart.
-- A line stores the cut's code; what the cut is called comes from cut_types,
-- which only the platform edits and whose rows an order line keeps alive.
--
-- Which fish a line was is read through its listing. That is the one thing
-- not copied onto the line, and safe to read later: a listing is of one fish
-- for good, and neither row can be deleted while an order points at it. It is
-- wanted for the fish's picture and kind, never for a name or a price.
SELECT sqlc.embed(oi), c.names AS cut_names, sqlc.embed(f)
  FROM order_items oi
  JOIN cut_types c ON c.code = oi.cut_code
  JOIN vendor_items vi ON vi.id = oi.vendor_item_id
  JOIN fish f ON f.id = vi.fish_id
 WHERE oi.order_id = ANY (@order_ids::uuid[])
 ORDER BY oi.order_id, oi.line_number;

-- name: ListOrderEvents :many
-- An order's history, oldest first; after_id picks up where a client left off.
SELECT * FROM order_events WHERE order_id = @order_id AND id > @after_id ORDER BY id;

-- name: ListOrdersForCustomer :many
-- Newest first, keyset-paginated on (created_at, id). The three lists take the
-- same optional narrowing: to some statuses, to orders made from one moment up
-- to another, and to orders with a problem reported that is open or resolved.
--
-- A customer can also look for an order by part of its number or of the name
-- of a fish in it. search_pattern is a LIKE pattern, already escaped. One
-- customer's orders are few, so this is a filter over them, not an index.
--
-- The columns are written with their table because the narrowing to reported
-- problems looks into order_issues, which has columns of the same names.
SELECT *
  FROM orders
 WHERE orders.customer_id = @customer_id
   AND (sqlc.narg('statuses')::text[] IS NULL OR orders.status = ANY (sqlc.narg('statuses')::text[]))
   AND (sqlc.narg('search_pattern')::text IS NULL
        OR orders.number ILIKE sqlc.narg('search_pattern')::text
        OR EXISTS (SELECT 1
                     FROM order_items oi
                    WHERE oi.order_id = orders.id
                      AND (oi.fish_name_snapshot ->> 'en' ILIKE sqlc.narg('search_pattern')::text
                           OR oi.fish_name_snapshot ->> 'bn' ILIKE sqlc.narg('search_pattern')::text)))
   AND (sqlc.narg('made_from')::timestamptz IS NULL OR orders.created_at >= sqlc.narg('made_from')::timestamptz)
   AND (sqlc.narg('made_before')::timestamptz IS NULL OR orders.created_at < sqlc.narg('made_before')::timestamptz)
   AND (sqlc.narg('issue_status')::text IS NULL
        OR EXISTS (SELECT 1 FROM order_issues i
                    WHERE i.order_id = orders.id AND i.status = sqlc.narg('issue_status')::text))
   AND (sqlc.narg('before_created_at')::timestamptz IS NULL
        OR (orders.created_at, orders.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
 ORDER BY orders.created_at DESC, orders.id DESC
 LIMIT @page_limit;

-- name: ListOrdersForVendor :many
SELECT *
  FROM orders
 WHERE orders.vendor_id = @vendor_id
   AND (sqlc.narg('statuses')::text[] IS NULL OR orders.status = ANY (sqlc.narg('statuses')::text[]))
   AND (sqlc.narg('made_from')::timestamptz IS NULL OR orders.created_at >= sqlc.narg('made_from')::timestamptz)
   AND (sqlc.narg('made_before')::timestamptz IS NULL OR orders.created_at < sqlc.narg('made_before')::timestamptz)
   AND (sqlc.narg('issue_status')::text IS NULL
        OR EXISTS (SELECT 1 FROM order_issues i
                    WHERE i.order_id = orders.id AND i.status = sqlc.narg('issue_status')::text))
   AND (sqlc.narg('payment_status')::text IS NULL OR orders.payment_status = sqlc.narg('payment_status')::text)
   AND (sqlc.narg('before_created_at')::timestamptz IS NULL
        OR (orders.created_at, orders.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
 ORDER BY orders.created_at DESC, orders.id DESC
 LIMIT @page_limit;

-- name: ListOrdersForAdmin :many
-- Every order, newest first, narrowed like the other two lists. Narrowed to
-- some statuses it reads orders_status_created_idx, so that asking for a
-- status few orders are in does not mean reading every order there is. The
-- narrowing to reported problems is ListOrdersWithIssueForAdmin.
SELECT *
  FROM orders
 WHERE (sqlc.narg('vendor_id')::uuid IS NULL OR orders.vendor_id = sqlc.narg('vendor_id')::uuid)
   AND (sqlc.narg('statuses')::text[] IS NULL OR orders.status = ANY (sqlc.narg('statuses')::text[]))
   AND (sqlc.narg('made_from')::timestamptz IS NULL OR orders.created_at >= sqlc.narg('made_from')::timestamptz)
   AND (sqlc.narg('made_before')::timestamptz IS NULL OR orders.created_at < sqlc.narg('made_before')::timestamptz)
   AND (sqlc.narg('payment_status')::text IS NULL OR orders.payment_status = sqlc.narg('payment_status')::text)
   AND (sqlc.narg('before_created_at')::timestamptz IS NULL
        OR (orders.created_at, orders.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
 ORDER BY orders.created_at DESC, orders.id DESC
 LIMIT @page_limit;

-- name: ListOrdersWithIssueForAdmin :many
-- The admin's list narrowed to orders with a problem reported, open or
-- resolved: the queue support works through.
--
-- It is a query of its own because of where it starts. ListOrdersForAdmin
-- walks orders newest first and asks of each whether it has such a report,
-- which with five reports open among a million orders is a million questions
-- to find five (measured: a million buffers, over a second and a half). This
-- starts from the reports, of which there are few, and looks up their orders.
SELECT orders.*
  FROM order_issues i
  JOIN orders ON orders.id = i.order_id
 WHERE i.status = @issue_status
   AND (sqlc.narg('vendor_id')::uuid IS NULL OR orders.vendor_id = sqlc.narg('vendor_id')::uuid)
   AND (sqlc.narg('statuses')::text[] IS NULL OR orders.status = ANY (sqlc.narg('statuses')::text[]))
   AND (sqlc.narg('made_from')::timestamptz IS NULL OR orders.created_at >= sqlc.narg('made_from')::timestamptz)
   AND (sqlc.narg('made_before')::timestamptz IS NULL OR orders.created_at < sqlc.narg('made_before')::timestamptz)
   AND (sqlc.narg('payment_status')::text IS NULL OR orders.payment_status = sqlc.narg('payment_status')::text)
   AND (sqlc.narg('before_created_at')::timestamptz IS NULL
        OR (orders.created_at, orders.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
 ORDER BY orders.created_at DESC, orders.id DESC
 LIMIT @page_limit;

-- name: ListOrdersAwaitingVendor :many
-- Orders a vendor has left unanswered since before the cutoff, oldest first.
SELECT id FROM orders WHERE status = 'placed' AND placed_at < @cutoff ORDER BY placed_at LIMIT @batch;

-- name: ListPartiesForOrders :many
-- Who each order is between: the store's public name and number, and the
-- number the store rings when it is at the customer's door.
-- The store's usual delivery time comes with it, and when it was worked out,
-- for vendors.UsualDeliveryMinutes to decide whether it is still worth saying.
SELECT o.id AS order_id, v.name AS vendor_name, v.slug AS vendor_slug, v.phone AS vendor_phone,
       u.phone AS customer_phone, v.typical_delivery_minutes, v.typical_delivery_as_of
  FROM orders o
  JOIN vendors v ON v.id = o.vendor_id
  JOIN users u ON u.id = o.customer_id
 WHERE o.id = ANY (@order_ids::uuid[]);

-- name: LockVendorFigures :exec
-- A store carries two figures worked out from everything that came before:
-- its rating, from its reviews, and its usual delivery time, from its recent
-- deliveries. Whatever is about to work one out again takes this lock first,
-- so that two of them at once go one after the other and the second counts
-- what the first one wrote. NO KEY UPDATE is the lock an ordinary UPDATE of
-- the row takes; unlike FOR UPDATE it does not hold up orders being placed at
-- the store, which only need the row to keep existing.
SELECT 1 FROM vendors WHERE id = @id FOR NO KEY UPDATE;

-- name: RefreshVendorDeliveryTime :exec
-- Works out the store's usual delivery time again: the median, over its most
-- recent deliveries since a given moment, of the time from the order being
-- placed to its being delivered, to the nearest five minutes and never under
-- five. With fewer than enough deliveries there is no figure.
--
-- The deliveries are found through orders_vendor_delivered_idx.
UPDATE vendors v
   SET typical_delivery_minutes = t.minutes,
       typical_delivery_as_of   = CASE WHEN t.minutes IS NOT NULL THEN @as_of::timestamptz END
  FROM (SELECT (CASE WHEN count(*) >= @enough::integer
                     THEN least(1440, greatest(5, round(percentile_cont(0.5) WITHIN GROUP
                              (ORDER BY extract(epoch FROM r.delivered_at - r.placed_at)) / 300) * 5))
                END)::smallint AS minutes
          FROM (SELECT o.placed_at, o.delivered_at
                  FROM orders o
                 WHERE o.vendor_id = @vendor_id
                   AND o.delivered_at >= @since::timestamptz
                   AND o.status = 'delivered'
                   AND o.placed_at IS NOT NULL
                 ORDER BY o.delivered_at DESC
                 LIMIT @recent) r) t
 WHERE v.id = @vendor_id;

-- name: CreateReview :one
-- The id is chosen by the caller, because a review's photographs are written
-- to the bucket under it before the row exists.
INSERT INTO reviews (id, order_id, customer_id, vendor_id, rating, fish_rating, delivery_rating, text)
VALUES (@id, @order_id, @customer_id, @vendor_id, @rating, @fish_rating, @delivery_rating, @text)
RETURNING *;

-- name: AddReviewPhoto :exec
INSERT INTO review_photos (review_id, position, key, width, height)
VALUES (@review_id, @position, @key, @width, @height);

-- name: ListPhotosForReviews :many
SELECT * FROM review_photos
 WHERE review_id = ANY (@review_ids::uuid[])
 ORDER BY review_id, position;

-- name: GetReviewByOrder :one
SELECT * FROM reviews WHERE order_id = @order_id;

-- name: RefreshVendorRating :exec
-- The store's rating is the mean of its reviews, to two places as the column
-- holds it. Recomputed from the reviews themselves, so it cannot drift. A
-- review an admin has taken down is not one of them.
UPDATE vendors v
   SET rating_avg = r.average, rating_count = r.reviews
  FROM (SELECT round(avg(rating), 2) AS average, count(*)::integer AS reviews
          FROM reviews WHERE vendor_id = @vendor_id AND hidden_at IS NULL) r
 WHERE v.id = @vendor_id;

-- name: ListPublicReviews :many
-- A store's reviews as anyone may read them, newest first, keyset-paginated on
-- (created_at, id). Walks reviews_public_idx.
SELECT *
  FROM reviews
 WHERE vendor_id = @vendor_id
   AND hidden_at IS NULL
   AND (sqlc.narg('before_created_at')::timestamptz IS NULL
        OR (created_at, id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
 ORDER BY created_at DESC, id DESC
 LIMIT @page_limit;

-- name: LockReview :one
-- For an admin taking a review down or putting it back.
SELECT * FROM reviews WHERE id = @id FOR UPDATE;

-- name: SetReviewHidden :exec
UPDATE reviews
   SET hidden_at = CASE WHEN @hidden::boolean THEN coalesce(hidden_at, @at::timestamptz) END
 WHERE id = @id;

-- name: ListReviewsForOrders :many
SELECT * FROM reviews WHERE order_id = ANY (@order_ids::uuid[]);

-- name: VendorOrderStats :one
-- The store's day at a glance. Each count walks one index and only the rows
-- it counts: open orders by (vendor, status), the day's orders by when they
-- were placed, the day's deliveries by when they were delivered, the day's
-- takings by when the cash was recorded.
--
-- Revenue is money that came in, not orders that went out: the cash recorded
-- as collected today. Delivered orders whose cash has not been recorded are
-- counted on their own, from any day, because they are what the shop still
-- has to do.
SELECT
    (SELECT count(*) FROM orders o
      WHERE o.vendor_id = @vendor_id AND o.status = 'placed')::integer AS awaiting,
    (SELECT count(*) FROM orders o
      WHERE o.vendor_id = @vendor_id
        AND o.status IN ('accepted', 'preparing', 'ready_for_pickup', 'out_for_delivery'))::integer AS in_progress,
    (SELECT count(*) FROM orders o
      WHERE o.vendor_id = @vendor_id AND o.placed_at >= @since)::integer AS received,
    (SELECT count(*) FROM orders o
      WHERE o.vendor_id = @vendor_id AND o.delivered_at >= @since)::integer AS delivered,
    (SELECT coalesce(sum(c.collected_paise), 0) FROM cash_collections c
      WHERE c.vendor_id = @vendor_id AND c.collected_at >= @since)::bigint AS revenue_paise,
    (SELECT count(*) FROM orders o
      WHERE o.vendor_id = @vendor_id AND o.status = 'delivered' AND o.payment_status = 'cod_due')::integer AS cash_to_record,
    (SELECT coalesce(sum(o.total_paise), 0) FROM orders o
      WHERE o.vendor_id = @vendor_id AND o.status = 'delivered' AND o.payment_status = 'cod_due')::bigint AS cash_to_record_paise;

-- name: ListBoughtBefore :many
-- What a customer has had delivered before, one row per fish: the last time
-- they bought it, from whom, in which cut and how much. It is what "Buy
-- again" is built from. Most recently bought first.
--
-- Only delivered orders count: an order that was declined or cancelled is not
-- something they have bought. A customer's orders are few, and are found by
-- orders_customer_idx.
SELECT bought.*
  FROM (
        SELECT DISTINCT ON (i.fish_id)
               i.fish_id, o.vendor_id, l.vendor_item_id, l.cut_code, l.quantity_grams, o.delivered_at
          FROM orders o
          JOIN order_items l ON l.order_id = o.id
          JOIN vendor_items i ON i.id = l.vendor_item_id
         WHERE o.customer_id = @customer_id
           AND o.status = 'delivered'
         ORDER BY i.fish_id, o.delivered_at DESC, l.line_number
       ) bought
 ORDER BY bought.delivered_at DESC, bought.fish_id
 LIMIT @max_fish;

-- name: CreateOrderIssue :one
-- The id is chosen by the caller, because a report's photographs are written
-- to the bucket under it before the row exists.
INSERT INTO order_issues (id, order_id, customer_id, vendor_id, kind, note)
VALUES (@id, @order_id, @customer_id, @vendor_id, @kind, @note)
RETURNING *;

-- name: AddOrderIssuePhoto :exec
INSERT INTO order_issue_photos (issue_id, position, key, width, height)
VALUES (@issue_id, @position, @key, @width, @height);

-- name: ListPhotosForOrderIssues :many
SELECT * FROM order_issue_photos
 WHERE issue_id = ANY (@issue_ids::uuid[])
 ORDER BY issue_id, position;

-- name: GetOrderIssueByOrder :one
SELECT * FROM order_issues WHERE order_id = @order_id;

-- name: ListIssuesForOrders :many
SELECT * FROM order_issues WHERE order_id = ANY (@order_ids::uuid[]);

-- name: ResolveOrderIssue :one
-- Closes the report on an order with what was decided. It matches only an
-- open report, so of two admins answering at once the second finds no row and
-- the first one's words stand.
UPDATE order_issues
   SET status = 'resolved', resolution = @resolution, resolved_by = @resolved_by, resolved_at = @resolved_at
 WHERE order_id = @order_id AND status = 'open'
RETURNING *;
