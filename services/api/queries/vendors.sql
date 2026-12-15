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
