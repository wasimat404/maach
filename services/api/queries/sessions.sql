-- name: CreateSession :one
INSERT INTO sessions (user_id, refresh_token_hash, user_agent, ip, expires_at)
VALUES (@user_id, @refresh_token_hash, @user_agent, @ip, @expires_at)
RETURNING id;

-- name: RotateSession :one
-- Consumes a live refresh token. Exactly one concurrent caller gets a row back.
UPDATE sessions
   SET revoked_at = now()
 WHERE refresh_token_hash = @refresh_token_hash
   AND revoked_at IS NULL
   AND expires_at > now()
RETURNING id, user_id;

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

-- name: DeleteSessionByTokenHash :execrows
DELETE FROM sessions WHERE refresh_token_hash = @refresh_token_hash;
