-- +goose Up
CREATE EXTENSION IF NOT EXISTS postgis;

CREATE TABLE addresses (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    label      text NOT NULL,
    line1      text NOT NULL,
    line2      text,
    landmark   text,
    city       text NOT NULL,
    pincode    text NOT NULL CHECK (pincode ~ '^[1-9][0-9]{5}$'),
    location   geography(Point, 4326) NOT NULL,
    is_default boolean NOT NULL DEFAULT false,
    deleted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX addresses_location_gist ON addresses USING gist (location);
CREATE INDEX addresses_user_id_idx ON addresses (user_id) WHERE deleted_at IS NULL;
-- At most one live default address per user.
CREATE UNIQUE INDEX addresses_one_default_per_user
    ON addresses (user_id) WHERE is_default AND deleted_at IS NULL;

CREATE TRIGGER addresses_set_updated_at
    BEFORE UPDATE ON addresses
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE addresses;
DROP EXTENSION postgis;
