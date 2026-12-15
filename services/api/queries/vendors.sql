-- name: RegisterVendor :one
-- Creates the caller's store in pending_review, or resubmits it if it is still a
-- draft or was rejected. Returns no row when the store is already under review,
-- approved or suspended. The slug is kept on resubmission so links stay stable.
INSERT INTO vendors (owner_user_id, name, slug, description, phone, email,
                     line1, line2, city, pincode, location, delivery_radius_m, status)
VALUES (@owner_user_id, @name, @slug, @description, @phone, @email,
        @line1, @line2, @city, @pincode, @location, @delivery_radius_m, 'pending_review')
ON CONFLICT (owner_user_id) DO UPDATE
   SET name              = excluded.name,
       description       = excluded.description,
       phone             = excluded.phone,
       email             = excluded.email,
       line1             = excluded.line1,
       line2             = excluded.line2,
       city              = excluded.city,
       pincode           = excluded.pincode,
       location          = excluded.location,
       delivery_radius_m = excluded.delivery_radius_m,
       status            = 'pending_review',
       rejected_reason   = NULL
 WHERE vendors.status IN ('draft', 'rejected')
RETURNING *;

-- name: GetVendorByOwner :one
SELECT * FROM vendors WHERE owner_user_id = @owner_user_id;

-- name: GetVendorByID :one
SELECT * FROM vendors WHERE id = @id;

-- name: ListVendorsForAdmin :many
-- Newest first, keyset-paginated on (created_at, id).
SELECT *
  FROM vendors
 WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
   AND (sqlc.narg('before_created_at')::timestamptz IS NULL
        OR (created_at, id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
 ORDER BY created_at DESC, id DESC
 LIMIT @page_limit;

-- name: SetVendorStatus :one
-- Moves a vendor to new_status only from one of allowed_from, atomically.
-- Anything other than approved also stops the store taking orders.
UPDATE vendors
   SET status           = @new_status,
       approved_at      = CASE WHEN @new_status::text = 'approved' THEN now() ELSE approved_at END,
       rejected_reason  = CASE WHEN @new_status::text = 'rejected' THEN sqlc.narg('reason')::text ELSE NULL END,
       accepting_orders = CASE WHEN @new_status::text = 'approved' THEN accepting_orders ELSE false END
 WHERE id = @id
   AND status = ANY (@allowed_from::text[])
RETURNING *;

-- name: UpdateVendorSettings :one
-- Changes only the settings that are given. Only an approved store has
-- settings worth changing; anything else matches no row.
UPDATE vendors
   SET delivery_radius_m         = coalesce(sqlc.narg('delivery_radius_m'), delivery_radius_m),
       accepting_orders          = coalesce(sqlc.narg('accepting_orders'), accepting_orders),
       vacation_mode             = coalesce(sqlc.narg('vacation_mode'), vacation_mode),
       cod_enabled               = coalesce(sqlc.narg('cod_enabled'), cod_enabled),
       min_order_paise           = coalesce(sqlc.narg('min_order_paise'), min_order_paise),
       delivery_fee_paise        = coalesce(sqlc.narg('delivery_fee_paise'), delivery_fee_paise),
       free_delivery_above_paise = CASE WHEN @set_free_delivery_above::boolean
                                        THEN sqlc.narg('free_delivery_above_paise')
                                        ELSE free_delivery_above_paise END
 WHERE id = @id
   AND status = 'approved'
RETURNING *;

-- name: ListVendorHours :many
SELECT * FROM vendor_hours WHERE vendor_id = @vendor_id ORDER BY weekday;

-- name: UpsertVendorHours :exec
INSERT INTO vendor_hours (vendor_id, weekday, opens, closes, closed)
VALUES (@vendor_id, @weekday, @opens, @closes, @closed)
ON CONFLICT (vendor_id, weekday) DO UPDATE
   SET opens  = excluded.opens,
       closes = excluded.closes,
       closed = excluded.closed;

-- name: VendorHasOpenDay :one
SELECT EXISTS (SELECT 1 FROM vendor_hours WHERE vendor_id = @vendor_id AND NOT closed);
