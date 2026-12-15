-- +goose Up

-- A browser that has agreed to show a person's notifications. endpoint is a
-- URL at the browser maker's push service that stands for that one browser;
-- p256dh and auth are the browser's own keys, with which each message is
-- encrypted so that the push service carrying it cannot read it.
CREATE TABLE push_subscriptions (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    endpoint   text NOT NULL CHECK (endpoint ~ '^https://' AND char_length(endpoint) <= 2048),
    -- Both keys as unpadded base64url, the form the browser hands them over in.
    p256dh     text NOT NULL CHECK (char_length(p256dh) = 87),
    auth       text NOT NULL CHECK (char_length(auth) = 22),
    user_agent text CHECK (char_length(user_agent) <= 400),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- A browser has one subscription. If someone else signs in on it, the
    -- subscription moves to them rather than serving two people.
    CONSTRAINT push_subscriptions_endpoint_key UNIQUE (endpoint)
);

-- A person's browsers, most recently confirmed first.
CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id, updated_at DESC, id);

CREATE TRIGGER push_subscriptions_set_updated_at
    BEFORE UPDATE ON push_subscriptions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE push_subscriptions;
