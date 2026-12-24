-- +goose Up

-- A deal is a lower price per kilogram that a store offers until a time it
-- names. The two columns are set and cleared together. A deal whose time has
-- passed is simply not applied: nothing has to run at that moment, and the
-- next edit of the listing clears it.
--
-- stocked_at is when the store last added to the listing's stock, which is
-- what "fresh today" is read from. It is not touched when stock comes back
-- from a cancelled order: that fish was not brought in again. NULL for the
-- listings already here, about which nothing is known.
ALTER TABLE vendor_items
    ADD COLUMN deal_price_per_kg_paise integer CHECK (deal_price_per_kg_paise > 0),
    ADD COLUMN deal_ends_at            timestamptz,
    ADD COLUMN stocked_at              timestamptz,
    ADD CONSTRAINT vendor_items_deal_is_all_or_nothing
        CHECK ((deal_price_per_kg_paise IS NULL) = (deal_ends_at IS NULL)),
    -- A "deal" at or above the usual price is not one. Checked here so that
    -- neither a new deal nor a later change of price can make it so.
    ADD CONSTRAINT vendor_items_deal_is_below_price
        CHECK (deal_price_per_kg_paise < price_per_kg_paise);

-- +goose Down
ALTER TABLE vendor_items
    DROP CONSTRAINT vendor_items_deal_is_below_price,
    DROP CONSTRAINT vendor_items_deal_is_all_or_nothing,
    DROP COLUMN stocked_at,
    DROP COLUMN deal_ends_at,
    DROP COLUMN deal_price_per_kg_paise;
