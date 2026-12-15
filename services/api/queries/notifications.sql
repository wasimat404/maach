-- name: CreateNotifications :batchone
-- One statement per recipient, sent together. The ids go to the push queue
-- once the transaction has committed.
INSERT INTO notifications (user_id, kind, title, body, data)
VALUES (@user_id, @kind, @title, @body, @data)
RETURNING id;

-- name: GetNotificationWithAge :one
-- For the push worker, which drops what is too old to be worth sending. The
-- age is measured by the database's clock, the one that stamped created_at,
-- so the answer does not depend on how a worker's own clock is set.
SELECT sqlc.embed(n), EXTRACT(EPOCH FROM now() - n.created_at)::float8 AS age_seconds
  FROM notifications n
 WHERE n.id = @id;

-- name: ListNotifications :many
-- Newest first, keyset-paginated on (created_at, id).
SELECT *
  FROM notifications
 WHERE user_id = @user_id
   AND (sqlc.narg('before_created_at')::timestamptz IS NULL
        OR (created_at, id) < (sqlc.narg('before_created_at')::timestamptz, sqlc.narg('before_id')::uuid))
 ORDER BY created_at DESC, id DESC
 LIMIT @page_limit;

-- name: CountUnreadNotifications :one
SELECT count(*)::integer FROM notifications WHERE user_id = @user_id AND read_at IS NULL;

-- name: MarkNotificationsRead :exec
-- Marks the given notifications read. Ones that are not this person's, or are
-- read already, are left alone.
UPDATE notifications
   SET read_at = @read_at
 WHERE user_id = @user_id AND read_at IS NULL AND id = ANY (@ids::uuid[]);

-- name: MarkAllNotificationsRead :exec
-- Everything up to a moment the client names: what arrived after the person
-- last looked stays unread.
UPDATE notifications
   SET read_at = @read_at
 WHERE user_id = @user_id AND read_at IS NULL AND created_at <= @up_to;
