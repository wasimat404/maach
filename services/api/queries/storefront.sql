-- Queries behind the public storefront: stores near a point, a store's page and
-- search. They only read, and run on the browse pool.
--
-- Distances use the sphere (the last argument of ST_DWithin is false) because
-- the API re-measures in Go with the same sphere; see internal/geo/distance.go.

-- name: ListShopsNearCell :many
-- Approved stores that could deliver to some point of a grid cell: those whose
-- delivery circle comes within @reach_m of the cell's centre, @reach_m being the
-- distance from the centre to the cell's farthest corner. The API caches this
-- per cell and then keeps, for each request, the stores whose circle covers the
-- exact point asked about.
--
-- The first distance test is there for the index: its radius is a constant
-- (50 km is the most vendors.delivery_radius_m may be), so the GiST index on
-- location can answer it. The second applies each store's own radius.
SELECT v.*
  FROM vendors v
 WHERE v.status = 'approved'
   AND ST_DWithin(v.location, @centre::geography, 50000 + @reach_m::float8, false)
   AND ST_DWithin(v.location, @centre::geography, v.delivery_radius_m + @reach_m::float8, false)
 ORDER BY v.id;

-- name: GetApprovedShopBySlug :one
-- A store that is not approved does not exist as far as the public is concerned.
SELECT * FROM vendors WHERE slug = @slug AND status = 'approved';

-- name: ListHoursForVendors :many
SELECT * FROM vendor_hours WHERE vendor_id = ANY (@vendor_ids::uuid[]);

-- name: ListShopItems :many
-- Everything a store shows on its page: on sale or not, but never hidden or
-- removed. At most one row per catalogue fish, so the list is bounded by the
-- size of the catalogue.
SELECT sqlc.embed(i), sqlc.embed(f)
  FROM vendor_items i
  JOIN fish f ON f.id = i.fish_id
 WHERE i.vendor_id = @vendor_id
   AND i.deleted_at IS NULL
   AND i.status <> 'hidden';

-- name: ListItemsOnSale :many
-- Search: which of these stores have any of these fish to sell right now.
SELECT sqlc.embed(i), sqlc.embed(f)
  FROM vendor_items i
  JOIN fish f ON f.id = i.fish_id
 WHERE i.fish_id = ANY (@fish_ids::uuid[])
   AND i.vendor_id = ANY (@vendor_ids::uuid[])
   AND i.status = 'in_stock'
   AND i.deleted_at IS NULL;

-- name: ListEverythingOnSale :many
-- Browsing: all that these stores have to sell right now, of one category when
-- one is given. A fish the catalogue has retired is left out, as it is from
-- search.
SELECT sqlc.embed(i), sqlc.embed(f)
  FROM vendor_items i
  JOIN fish f ON f.id = i.fish_id
 WHERE i.vendor_id = ANY (@vendor_ids::uuid[])
   AND (sqlc.narg(category)::text IS NULL OR f.category = sqlc.narg(category)::text)
   AND f.is_active
   AND i.status = 'in_stock'
   AND i.deleted_at IS NULL;

-- name: ListCutsWithNames :many
-- An item's cuts as a customer sees them, in the catalogue's display order.
SELECT c.vendor_item_id, c.cut_code, t.names, c.surcharge_per_kg_paise
  FROM vendor_item_cuts c
  JOIN cut_types t ON t.code = c.cut_code
 WHERE c.vendor_item_id = ANY (@vendor_item_ids::uuid[])
 ORDER BY c.vendor_item_id, t.sort;
