-- name: UpsertPushSubscription :one
-- A browser subscribes again every time the app starts, to say it is still
-- there. The same endpoint under a different user means someone else has
-- signed in on that browser, and the subscription follows them.
INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth, user_agent)
VALUES (@user_id, @endpoint, @p256dh, @auth, sqlc.narg('user_agent'))
ON CONFLICT ON CONSTRAINT push_subscriptions_endpoint_key DO UPDATE
   SET user_id    = excluded.user_id,
       p256dh     = excluded.p256dh,
       auth       = excluded.auth,
       user_agent = excluded.user_agent,
       -- Set even when nothing else changed: this is when the browser was last heard from.
       updated_at = now()
RETURNING *;

-- name: TrimPushSubscriptions :exec
-- Keeps a person's most recently confirmed browsers and forgets the rest.
DELETE FROM push_subscriptions p
 WHERE p.user_id = @user_id
   AND p.id NOT IN (
       SELECT k.id FROM push_subscriptions k
        WHERE k.user_id = @user_id
        ORDER BY k.updated_at DESC, k.id
        LIMIT @keep);

-- name: DeletePushSubscription :execrows
-- A person turning notifications off on one browser. Only their own.
DELETE FROM push_subscriptions WHERE user_id = @user_id AND endpoint = @endpoint;

-- name: DeletePushSubscriptionByID :exec
-- The push service has said this browser is gone.
DELETE FROM push_subscriptions WHERE id = @id;

-- name: GetPushSubscription :one
SELECT * FROM push_subscriptions WHERE id = @id;

-- name: ListPushSubscriptionIDs :many
SELECT id FROM push_subscriptions WHERE user_id = @user_id ORDER BY updated_at DESC, id;
