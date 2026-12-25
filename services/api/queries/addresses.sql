-- name: LockUser :one
-- Serialises what one person does that is read-then-write: counting their
-- addresses or their unfinished orders and then adding one. Two requests of
-- theirs must not interleave.
--
-- FOR NO KEY UPDATE, not FOR UPDATE. Every row that refers to a user
-- (a notification, an order's history, a session) checks the reference by
-- taking a key-share lock on the user's row, and FOR UPDATE refuses that. An
-- order being placed holds this lock and then waits for a listing; an order
-- of the same customer's being declined holds that listing and then writes
-- them a notification. With FOR UPDATE each waited for the other until
-- Postgres killed one of them. This mode still shuts out a second holder of
-- itself, which is all that is wanted of it, and lets the references through.
SELECT id FROM users WHERE id = @id FOR NO KEY UPDATE;

-- name: CountAddresses :one
SELECT count(*) FROM addresses WHERE user_id = @user_id AND deleted_at IS NULL;

-- name: CreateAddress :one
INSERT INTO addresses (user_id, label, line1, line2, landmark, city, pincode, location, is_default)
VALUES (@user_id, @label, @line1, @line2, @landmark, @city, @pincode, @location, @is_default)
RETURNING *;

-- name: ListAddresses :many
-- The default first, then newest first.
SELECT *
  FROM addresses
 WHERE user_id = @user_id AND deleted_at IS NULL
 ORDER BY is_default DESC, created_at DESC, id DESC;

-- name: GetAddress :one
-- Scoped to the owner: another user's address is simply not found.
SELECT * FROM addresses WHERE id = @id AND user_id = @user_id AND deleted_at IS NULL;

-- name: UpdateAddress :one
-- Changes only the columns that were given. line2 and landmark can be cleared,
-- so each has a flag saying whether it was sent at all.
UPDATE addresses
   SET label      = coalesce(sqlc.narg('label'), label),
       line1      = coalesce(sqlc.narg('line1'), line1),
       line2      = CASE WHEN @set_line2::boolean THEN sqlc.narg('line2') ELSE line2 END,
       landmark   = CASE WHEN @set_landmark::boolean THEN sqlc.narg('landmark') ELSE landmark END,
       city       = coalesce(sqlc.narg('city'), city),
       pincode    = coalesce(sqlc.narg('pincode'), pincode),
       location   = coalesce(sqlc.narg('location')::geography, location),
       is_default = is_default OR @make_default::boolean
 WHERE id = @id AND user_id = @user_id AND deleted_at IS NULL
RETURNING *;

-- name: ClearDefaultAddress :exec
-- Run before another address is made the default: the unique index allows one.
UPDATE addresses
   SET is_default = false
 WHERE user_id = @user_id AND is_default AND deleted_at IS NULL;

-- name: RemoveAddress :one
-- Soft delete, because orders keep a reference to the address they were sent
-- to. Returns whether the removed address was the default.
WITH removed AS (
    SELECT a.id, a.is_default AS was_default
      FROM addresses a
     WHERE a.id = @id AND a.user_id = @user_id AND a.deleted_at IS NULL
       FOR UPDATE
)
UPDATE addresses
   SET deleted_at = now(), is_default = false
  FROM removed
 WHERE addresses.id = removed.id
RETURNING removed.was_default;

-- name: PromoteNewestAddress :exec
-- Makes the user's newest remaining address the default. Does nothing when
-- there is none left.
UPDATE addresses
   SET is_default = true
 WHERE id = (SELECT a.id
               FROM addresses a
              WHERE a.user_id = @user_id AND a.deleted_at IS NULL
              ORDER BY a.created_at DESC, a.id DESC
              LIMIT 1);
