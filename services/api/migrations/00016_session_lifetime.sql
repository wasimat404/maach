-- +goose Up

-- When the person behind a session last proved who they are with a code.
-- Refreshing replaces the session row every time, so created_at says only
-- when the current token was made; this is carried from row to row and is
-- what a sign-in's maximum age is measured from.
ALTER TABLE sessions ADD COLUMN signed_in_at timestamptz NOT NULL DEFAULT now();

-- For the rows already here, the best that is known is the row's own age.
UPDATE sessions SET signed_in_at = created_at;

-- The worker removes sessions once they have expired.
CREATE INDEX sessions_expires_at_idx ON sessions (expires_at);

-- +goose Down
DROP INDEX sessions_expires_at_idx;
ALTER TABLE sessions DROP COLUMN signed_in_at;
