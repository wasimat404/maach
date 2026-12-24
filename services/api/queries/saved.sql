-- name: SaveFish :execrows
-- Saving what is already saved changes nothing and is not an error.
INSERT INTO saved_fish (user_id, fish_id)
VALUES (@user_id, @fish_id)
ON CONFLICT (user_id, fish_id) DO NOTHING;

-- name: UnsaveFish :exec
DELETE FROM saved_fish WHERE user_id = @user_id AND fish_id = @fish_id;

-- name: CountSavedFish :one
SELECT count(*) FROM saved_fish WHERE user_id = @user_id;

-- name: ListSavedFish :many
-- Most recently saved first. A fish the catalogue has retired is left out: it
-- cannot be bought, and it comes back by itself if it is ever offered again.
SELECT f.*
  FROM saved_fish s
  JOIN fish f ON f.id = s.fish_id
 WHERE s.user_id = @user_id
   AND f.is_active
 ORDER BY s.created_at DESC, f.id;

-- name: SaveVendor :execrows
INSERT INTO saved_vendors (user_id, vendor_id)
VALUES (@user_id, @vendor_id)
ON CONFLICT (user_id, vendor_id) DO NOTHING;

-- name: UnsaveVendor :exec
DELETE FROM saved_vendors WHERE user_id = @user_id AND vendor_id = @vendor_id;

-- name: CountSavedVendors :one
SELECT count(*) FROM saved_vendors WHERE user_id = @user_id;

-- name: ListSavedVendors :many
-- Most recently saved first. A shop that is no longer approved is left out,
-- as it is from every list a customer sees.
SELECT v.id, v.slug, v.name, v.rating_avg, v.rating_count
  FROM saved_vendors s
  JOIN vendors v ON v.id = s.vendor_id
 WHERE s.user_id = @user_id
   AND v.status = 'approved'
 ORDER BY s.created_at DESC, v.id;

-- name: IsApprovedVendor :one
SELECT EXISTS (SELECT 1 FROM vendors WHERE id = @id AND status = 'approved');
