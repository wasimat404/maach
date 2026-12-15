-- +goose Up
CREATE TABLE vendors (
    id                        uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    -- One store per owner: vendor endpoints resolve the store from the JWT subject.
    owner_user_id             uuid NOT NULL UNIQUE REFERENCES users (id) ON DELETE RESTRICT,
    name                      text NOT NULL,
    slug                      text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    description               text,
    phone                     text NOT NULL CHECK (phone ~ '^\+91[6-9][0-9]{9}$'),
    email                     text CHECK (email = lower(email)),
    line1                     text NOT NULL,
    line2                     text,
    city                      text NOT NULL,
    pincode                   text NOT NULL CHECK (pincode ~ '^[1-9][0-9]{5}$'),
    location                  geography(Point, 4326) NOT NULL,
    -- The upper bound lets coverage queries pre-filter on the GIST index with a
    -- constant distance before applying each vendor's own radius.
    delivery_radius_m         integer NOT NULL DEFAULT 5000
                              CHECK (delivery_radius_m BETWEEN 1 AND 50000),
    accepting_orders          boolean NOT NULL DEFAULT false,
    vacation_mode             boolean NOT NULL DEFAULT false,
    status                    text NOT NULL DEFAULT 'draft'
                              CHECK (status IN ('draft', 'pending_review', 'approved', 'rejected', 'suspended')),
    cod_enabled               boolean NOT NULL DEFAULT true,
    min_order_paise           integer NOT NULL DEFAULT 0 CHECK (min_order_paise >= 0),
    delivery_fee_paise        integer NOT NULL DEFAULT 0 CHECK (delivery_fee_paise >= 0),
    -- NULL means the delivery fee always applies.
    free_delivery_above_paise integer CHECK (free_delivery_above_paise >= 0),
    -- Platform commission in basis points; 1000 = 10%.
    commission_bps            integer NOT NULL DEFAULT 1000 CHECK (commission_bps BETWEEN 0 AND 10000),
    rating_avg                numeric(3, 2) CHECK (rating_avg BETWEEN 1 AND 5),
    rating_count              integer NOT NULL DEFAULT 0 CHECK (rating_count >= 0),
    logo_key                  text,
    approved_at               timestamptz,
    rejected_reason           text,
    created_at                timestamptz NOT NULL DEFAULT now(),
    updated_at                timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX vendors_location_gist ON vendors USING gist (location);
CREATE INDEX vendors_status_idx ON vendors (status);

CREATE TRIGGER vendors_set_updated_at
    BEFORE UPDATE ON vendors
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE vendors;
