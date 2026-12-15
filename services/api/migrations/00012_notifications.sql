-- +goose Up

-- What a person has been told: one row per message, written in the same
-- transaction as the thing it reports, so a notice exists exactly when what it
-- says is true. title and body are the words as they were sent; data carries
-- what a client needs to open the right screen (an order's id, say).
CREATE TABLE notifications (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind ~ '^[a-z]+(_[a-z]+)*$'),
    title      text NOT NULL CHECK (btrim(title) <> '' AND char_length(title) <= 100),
    body       text NOT NULL CHECK (char_length(body) <= 400),
    data       jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(data) = 'object'),
    -- NULL until the person has seen it.
    read_at    timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- A person's notifications, newest first.
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC, id DESC);
-- "How many have I not read?", asked on every screen that shows a badge. Most
-- rows are read, so the index stays small.
CREATE INDEX notifications_unread_idx ON notifications (user_id) WHERE read_at IS NULL;

CREATE TRIGGER notifications_set_updated_at
    BEFORE UPDATE ON notifications
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE notifications;
