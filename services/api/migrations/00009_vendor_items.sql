-- +goose Up

-- A store's listing of one catalogue fish: its price, how much is left and how
-- it may be bought. Fish is sold by weight, so stock and order quantities are
-- grams and the price is per kilogram, in paise.
CREATE TABLE vendor_items (
    id                           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_id                    uuid NOT NULL REFERENCES vendors (id) ON DELETE RESTRICT,
    fish_id                      uuid NOT NULL REFERENCES fish (id) ON DELETE RESTRICT,
    sku                          text CHECK (sku ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,31}$'),
    -- A store's own name for the fish ("Padma Ilish"), same shape as fish.names.
    -- The IS NULL arm is needed: without it the coalesce turns "no override"
    -- into a failed check instead of an unknown one.
    names_override               jsonb
                                 CHECK (names_override IS NULL
                                        OR (jsonb_typeof(names_override) = 'object'
                                            AND btrim(coalesce(names_override ->> 'en', '')) <> '')),
    image_key                    text,
    price_per_kg_paise           integer NOT NULL CHECK (price_per_kg_paise > 0),
    wholesale_price_per_kg_paise integer CHECK (wholesale_price_per_kg_paise > 0),
    wholesale_min_kg             numeric(6, 2) CHECK (wholesale_min_kg > 0),
    stock_grams                  integer NOT NULL DEFAULT 0 CHECK (stock_grams >= 0),
    -- in_stock:     on sale.
    -- out_of_stock: the vendor switched it off; it comes back only when they say so.
    -- sold_out:     stock ran down through orders or was set too low to sell;
    --               restocking puts it back on sale.
    -- hidden:       not shown to customers at all.
    status                       text NOT NULL DEFAULT 'out_of_stock'
                                 CHECK (status IN ('in_stock', 'out_of_stock', 'sold_out', 'hidden')),
    -- An order line is min_order_grams plus any number of step_grams.
    min_order_grams              integer NOT NULL DEFAULT 500 CHECK (min_order_grams > 0),
    step_grams                   integer NOT NULL DEFAULT 250 CHECK (step_grams > 0),
    grade                        text,
    tags                         text[] NOT NULL DEFAULT '{}',
    deleted_at                   timestamptz,
    created_at                   timestamptz NOT NULL DEFAULT now(),
    updated_at                   timestamptz NOT NULL DEFAULT now(),
    -- The one rule everything downstream leans on: an item that says it is on
    -- sale can fill at least the smallest order. Customers never see "in stock"
    -- next to nothing, and the order path does not need a second check.
    CONSTRAINT vendor_items_in_stock_needs_stock
        CHECK (status <> 'in_stock' OR stock_grams >= min_order_grams),
    CONSTRAINT vendor_items_wholesale_is_all_or_nothing
        CHECK ((wholesale_price_per_kg_paise IS NULL) = (wholesale_min_kg IS NULL))
);

-- One live listing per fish per store. Removed listings keep their rows (order
-- history points at them), so the fish can be listed again later.
CREATE UNIQUE INDEX vendor_items_one_listing_per_fish
    ON vendor_items (vendor_id, fish_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX vendor_items_sku_per_vendor
    ON vendor_items (vendor_id, sku) WHERE deleted_at IS NULL;
-- Serves the vendor's inventory list (newest first) and its status filter.
CREATE INDEX vendor_items_vendor_status_idx
    ON vendor_items (vendor_id, status, created_at DESC, id DESC) WHERE deleted_at IS NULL;
-- Serves search: "which stores have this fish on sale".
CREATE INDEX vendor_items_fish_on_sale_idx
    ON vendor_items (fish_id) WHERE status = 'in_stock' AND deleted_at IS NULL;

CREATE TRIGGER vendor_items_set_updated_at
    BEFORE UPDATE ON vendor_items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The cuts a store offers for an item, each with an optional cutting charge
-- per kilogram on top of the item's price.
CREATE TABLE vendor_item_cuts (
    vendor_item_id         uuid NOT NULL REFERENCES vendor_items (id) ON DELETE CASCADE,
    cut_code               text NOT NULL REFERENCES cut_types (code) ON DELETE RESTRICT,
    surcharge_per_kg_paise integer NOT NULL DEFAULT 0 CHECK (surcharge_per_kg_paise >= 0),
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (vendor_item_id, cut_code)
);

CREATE TRIGGER vendor_item_cuts_set_updated_at
    BEFORE UPDATE ON vendor_item_cuts
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE vendor_item_cuts;
DROP TABLE vendor_items;
