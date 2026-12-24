-- +goose Up

-- The fish a person wants to be able to find again: their wish list. It names
-- a fish in the catalogue, not one shop's listing of it, so that it goes on
-- meaning something when that shop sells out and another has it.
CREATE TABLE saved_fish (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    fish_id    uuid NOT NULL REFERENCES fish (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, fish_id)
);

CREATE TRIGGER saved_fish_set_updated_at
    BEFORE UPDATE ON saved_fish
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The shops a person has marked as favourites.
CREATE TABLE saved_vendors (
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    vendor_id  uuid NOT NULL REFERENCES vendors (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, vendor_id)
);

CREATE TRIGGER saved_vendors_set_updated_at
    BEFORE UPDATE ON saved_vendors
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE saved_vendors;
DROP TABLE saved_fish;
