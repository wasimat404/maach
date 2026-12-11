-- +goose Up

-- Shared trigger function: every table keeps updated_at current without relying on
-- each query to set it.
-- +goose StatementBegin
CREATE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TABLE users (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    phone             text UNIQUE CHECK (phone ~ '^\+91[6-9][0-9]{9}$'),
    phone_verified_at timestamptz,
    email             text UNIQUE CHECK (email = lower(email)),
    google_sub        text UNIQUE,
    name              text,
    role              text NOT NULL DEFAULT 'customer'
                      CHECK (role IN ('customer', 'vendor', 'admin', 'delivery')),
    status            text NOT NULL DEFAULT 'active'
                      CHECK (status IN ('active', 'suspended')),
    locale            text NOT NULL DEFAULT 'en',
    last_login_at     timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    -- A user signs in by phone OTP or Google; a row with neither could never log in.
    CONSTRAINT users_has_identity CHECK (phone IS NOT NULL OR google_sub IS NOT NULL)
);

CREATE TRIGGER users_set_updated_at
    BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE users;
DROP FUNCTION set_updated_at();
