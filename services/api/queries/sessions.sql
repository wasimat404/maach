-- name: CreateSession :one
-- signed_in_at is null for a session that starts with a sign-in code, and the
-- previous session's value for one that continues it.
INSERT INTO sessions (user_id, refresh_token_hash, user_agent, ip, expires_at, signed_in_at)
VALUES (@user_id, @refresh_token_hash, @user_agent, @ip, @expires_at,
        coalesce(sqlc.narg(signed_in_at)::timestamptz, now()))
RETURNING id;

-- name: RotateSession :one
-- Consumes a live refresh token. Exactly one concurrent caller gets a row back.
-- A sign-in older than max_age_seconds is not continued, however recently its
-- token was refreshed: the person signs in with a code again.
UPDATE sessions
   SET revoked_at = now()
 WHERE refresh_token_hash = @refresh_token_hash
   AND revoked_at IS NULL
   AND expires_at > now()
   AND signed_in_at > now() - make_interval(secs => @max_age_seconds::double precision)
RETURNING id, user_id, signed_in_at;

-- name: GetSessionByTokenHash :one
-- reuse_detected is true when the token was rotated longer ago than the grace
-- period, i.e. this is a replay rather than two tabs refreshing at once.
SELECT id,
       user_id,
       (revoked_at IS NOT NULL
        AND revoked_at < now() - make_interval(secs => @grace_seconds::double precision))::boolean AS reuse_detected
  FROM sessions
 WHERE refresh_token_hash = @refresh_token_hash;

-- name: RevokeUserSessions :execrows
UPDATE sessions
   SET revoked_at = now()
 WHERE user_id = @user_id
   AND revoked_at IS NULL;

-- name: DeleteLiveSessionByTokenHash :execrows
-- Signing out. A token that was already rotated is left where it is: its row
-- is how a later replay of it is recognised as theft, and whoever holds a
-- copied token must not be able to erase that by signing out with it.
DELETE FROM sessions
 WHERE refresh_token_hash = @refresh_token_hash
   AND revoked_at IS NULL;

-- name: DeleteExpiredSessions :execrows
-- A session past its expiry can no longer be refreshed, and the browser it was
-- given to has dropped the cookie, so nothing can refer to the row again.
DELETE FROM sessions
 WHERE id IN (SELECT s.id FROM sessions s WHERE s.expires_at < now() LIMIT @batch_size);
