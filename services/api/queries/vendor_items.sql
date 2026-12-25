-- name: CreateVendorItem :one
-- A new listing goes on sale straight away if it has enough stock for the
-- smallest order, unless the vendor asked for a particular status.
--
-- A listing that arrives with stock was stocked now.
INSERT INTO vendor_items (vendor_id, fish_id, sku, names_override, price_per_kg_paise, stock_grams,
                          min_order_grams, step_grams, grade, tags, status,
                          deal_price_per_kg_paise, deal_ends_at, stocked_at)
VALUES (@vendor_id, @fish_id, @sku, @names_override, @price_per_kg_paise, @stock_grams,
        @min_order_grams, @step_grams, @grade, @tags,
        CASE
            WHEN sqlc.narg('status')::text IS NOT NULL THEN sqlc.narg('status')::text
            WHEN @stock_grams::integer >= @min_order_grams::integer THEN 'in_stock'
            ELSE 'sold_out'
        END,
        sqlc.narg('deal_price_per_kg_paise'), sqlc.narg('deal_ends_at'),
        CASE WHEN @stock_grams::integer > 0 THEN @now::timestamptz END)
RETURNING *;

-- name: GetVendorItem :one
SELECT sqlc.embed(i), sqlc.embed(f)
  FROM vendor_items i
  JOIN fish f ON f.id = i.fish_id
 WHERE i.id = @id
   AND i.vendor_id = @vendor_id
   AND i.deleted_at IS NULL;

-- name: ListVendorItems :many
-- A store's inventory, newest listing first, keyset-paginated on (created_at, id).
SELECT sqlc.embed(i), sqlc.embed(f)
  FROM vendor_items i
  JOIN fish f ON f.id = i.fish_id
 WHERE i.vendor_id = @vendor_id
   AND i.deleted_at IS NULL
   AND (sqlc.narg('status')::text IS NULL OR i.status = sqlc.narg('status')::text)
   AND (sqlc.narg('before_created_at')::timestamptz IS NULL
        OR (i.created_at, i.id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
 ORDER BY i.created_at DESC, i.id DESC
 LIMIT @page_limit;

-- name: UpdateVendorItem :exec
-- Changes only the fields that are given. For the three columns that can be
-- cleared (sku, names_override, grade) a set_* flag says whether the value,
-- possibly NULL, should be written.
--
-- Status follows stock unless the vendor names a status in the same request:
-- an item on sale whose stock drops below one minimum order becomes sold_out,
-- and a sold_out item that is restocked goes back on sale. out_of_stock and
-- hidden are the vendor's own choices and are never changed here. Asking for
-- in_stock without the stock to back it fails the table's CHECK constraint.
--
-- A deal is written when set_deal says so, cleared by a NULL pair. Otherwise it
-- stays, unless its time has passed (@now is the API's clock), in which case
-- this edit clears it: a deal that ended last week must not stop the store
-- from lowering its price below it today. A price moved to or below a deal
-- still running fails the table's CHECK constraint, as it should.
--
-- Raising the stock is the store putting fish in, and is when stocked_at moves.
UPDATE vendor_items
   SET price_per_kg_paise = coalesce(sqlc.narg('price_per_kg_paise'), price_per_kg_paise),
       stocked_at         = CASE WHEN sqlc.narg('stock_grams')::integer > stock_grams THEN @now::timestamptz ELSE stocked_at END,
       deal_price_per_kg_paise = CASE
                                     WHEN @set_deal::boolean THEN sqlc.narg('deal_price_per_kg_paise')
                                     WHEN deal_ends_at <= @now::timestamptz THEN NULL
                                     ELSE deal_price_per_kg_paise
                                 END,
       deal_ends_at            = CASE
                                     WHEN @set_deal::boolean THEN sqlc.narg('deal_ends_at')
                                     WHEN deal_ends_at <= @now::timestamptz THEN NULL
                                     ELSE deal_ends_at
                                 END,
       stock_grams        = coalesce(sqlc.narg('stock_grams'), stock_grams),
       min_order_grams    = coalesce(sqlc.narg('min_order_grams'), min_order_grams),
       step_grams         = coalesce(sqlc.narg('step_grams'), step_grams),
       tags               = coalesce(sqlc.narg('tags')::text[], tags),
       sku                = CASE WHEN @set_sku::boolean THEN sqlc.narg('sku') ELSE sku END,
       names_override     = CASE WHEN @set_names_override::boolean THEN sqlc.narg('names_override') ELSE names_override END,
       grade              = CASE WHEN @set_grade::boolean THEN sqlc.narg('grade') ELSE grade END,
       status             = CASE
                                WHEN sqlc.narg('status')::text IS NOT NULL THEN sqlc.narg('status')::text
                                WHEN status = 'in_stock'
                                     AND coalesce(sqlc.narg('stock_grams'), stock_grams)
                                         < coalesce(sqlc.narg('min_order_grams'), min_order_grams) THEN 'sold_out'
                                WHEN status = 'sold_out'
                                     AND coalesce(sqlc.narg('stock_grams'), stock_grams)
                                         >= coalesce(sqlc.narg('min_order_grams'), min_order_grams) THEN 'in_stock'
                                ELSE status
                            END
 WHERE id = @id
   AND vendor_id = @vendor_id
   AND deleted_at IS NULL;

-- name: LockVendorItem :one
-- Takes the row lock an item update holds while it also rewrites the cuts, and
-- tells the caller whether the item exists and is theirs. The stock comes
-- back with it: under the lock it is the true figure, which is what a change
-- of stock is checked against.
SELECT id, stock_grams FROM vendor_items
 WHERE id = @id AND vendor_id = @vendor_id AND deleted_at IS NULL
   FOR UPDATE;

-- name: RemoveVendorItem :execrows
-- Listings are never deleted outright: orders refer to them.
UPDATE vendor_items
   SET deleted_at = now(),
       status     = 'hidden'
 WHERE id = @id
   AND vendor_id = @vendor_id
   AND deleted_at IS NULL;

-- name: MarkItemsInStock :one
-- "Mark all in stock": puts every listing the vendor had switched off, or that
-- had sold out, back on sale, provided it can fill a minimum order. The rest
-- are counted as skipped so the vendor knows which need restocking. Hidden
-- listings are left alone. The row locks keep a concurrent order from draining
-- an item between the check and the update. They are taken in id order, as an
-- order takes them (LockItemsForOrder), so the two cannot deadlock.
WITH candidates AS (
    SELECT v.id, v.stock_grams >= v.min_order_grams AS sellable
      FROM vendor_items v
     WHERE v.vendor_id = @vendor_id
       AND v.deleted_at IS NULL
       AND v.status IN ('out_of_stock', 'sold_out')
     ORDER BY v.id
       FOR UPDATE
), updated AS (
    UPDATE vendor_items i
       SET status = 'in_stock'
      FROM candidates c
     WHERE i.id = c.id
       AND c.sellable
 RETURNING i.id
)
SELECT (SELECT count(*) FROM updated)::integer                      AS updated,
       (SELECT count(*) FROM candidates WHERE NOT sellable)::integer AS skipped;

-- name: MarkItemsOutOfStock :execrows
-- "Mark all out of stock": nothing sells until the vendor says so. Sold-out
-- listings move too, so that restocking one does not quietly put it on sale.
-- Locks in id order first, for the same reason as MarkItemsInStock.
WITH candidates AS (
    SELECT v.id
      FROM vendor_items v
     WHERE v.vendor_id = @vendor_id
       AND v.deleted_at IS NULL
       AND v.status IN ('in_stock', 'sold_out')
     ORDER BY v.id
       FOR UPDATE
)
UPDATE vendor_items i
   SET status = 'out_of_stock'
  FROM candidates c
 WHERE i.id = c.id;

-- name: ReplaceItemCuts :exec
-- Makes the item's cuts exactly the given set: codes[i] carries surcharges[i]
-- and the i-th of each of the four figures a store may give for a cut.
--
-- An array cannot carry "not given" for one of its numbers through this
-- driver, so 0 stands for it (no real figure is 0) and is stored as NULL.
WITH wanted AS (
    SELECT unnest(@codes::text[])                              AS cut_code,
           unnest(@surcharges::integer[])                      AS surcharge_per_kg_paise,
           nullif(unnest(@after_cut_min_percents::smallint[]), 0) AS after_cut_min_percent,
           nullif(unnest(@after_cut_max_percents::smallint[]), 0) AS after_cut_max_percent,
           nullif(unnest(@pieces_per_kg_mins::smallint[]), 0)     AS pieces_per_kg_min,
           nullif(unnest(@pieces_per_kg_maxes::smallint[]), 0)    AS pieces_per_kg_max
), removed AS (
    DELETE FROM vendor_item_cuts c
     WHERE c.vendor_item_id = @vendor_item_id
       AND c.cut_code <> ALL (@codes::text[])
)
INSERT INTO vendor_item_cuts (vendor_item_id, cut_code, surcharge_per_kg_paise,
                              after_cut_min_percent, after_cut_max_percent, pieces_per_kg_min, pieces_per_kg_max)
SELECT @vendor_item_id, cut_code, surcharge_per_kg_paise,
       after_cut_min_percent, after_cut_max_percent, pieces_per_kg_min, pieces_per_kg_max
  FROM wanted
ON CONFLICT (vendor_item_id, cut_code) DO UPDATE
   SET surcharge_per_kg_paise = excluded.surcharge_per_kg_paise,
       after_cut_min_percent  = excluded.after_cut_min_percent,
       after_cut_max_percent  = excluded.after_cut_max_percent,
       pieces_per_kg_min      = excluded.pieces_per_kg_min,
       pieces_per_kg_max      = excluded.pieces_per_kg_max
 WHERE (vendor_item_cuts.surcharge_per_kg_paise, vendor_item_cuts.after_cut_min_percent,
        vendor_item_cuts.after_cut_max_percent, vendor_item_cuts.pieces_per_kg_min, vendor_item_cuts.pieces_per_kg_max)
       IS DISTINCT FROM
       (excluded.surcharge_per_kg_paise, excluded.after_cut_min_percent,
        excluded.after_cut_max_percent, excluded.pieces_per_kg_min, excluded.pieces_per_kg_max);

-- name: ListCutsForItems :many
SELECT c.vendor_item_id, c.cut_code, c.surcharge_per_kg_paise, t.names AS cut_names,
       c.after_cut_min_percent, c.after_cut_max_percent, c.pieces_per_kg_min, c.pieces_per_kg_max
  FROM vendor_item_cuts c
  JOIN cut_types t ON t.code = c.cut_code
 WHERE c.vendor_item_id = ANY (@vendor_item_ids::uuid[])
 ORDER BY c.vendor_item_id, t.sort;

-- name: ListLowStockItems :many
-- Listings that are running out or have run out through orders: fewer than
-- three minimum orders left, emptiest first. What the vendor switched off or
-- hid is their own decision and is not reported back to them.
SELECT sqlc.embed(i), f.names AS fish_names
  FROM vendor_items i
  JOIN fish f ON f.id = i.fish_id
 WHERE i.vendor_id = @vendor_id
   AND i.deleted_at IS NULL
   AND (i.status = 'sold_out' OR (i.status = 'in_stock' AND i.stock_grams < 3 * i.min_order_grams))
 ORDER BY i.stock_grams, i.id
 LIMIT @max_items;
