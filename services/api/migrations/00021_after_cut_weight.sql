-- +goose Up

-- Fish is weighed whole and priced on that weight; what comes home after it
-- has been cleaned or cut is less. A store can now say, for each cut it
-- offers, roughly how much is left (as a share of the weight paid for) and
-- roughly how many pieces a kilogram makes. Both are a range, both optional:
-- a store that does not say is not guessed for.
--
-- The same four figures are copied onto an order's line when it is placed,
-- so that an order keeps saying what its customer was told.
ALTER TABLE vendor_item_cuts
    ADD COLUMN after_cut_min_percent smallint,
    ADD COLUMN after_cut_max_percent smallint,
    ADD COLUMN pieces_per_kg_min     smallint,
    ADD COLUMN pieces_per_kg_max     smallint,
    ADD CONSTRAINT vendor_item_cuts_after_cut_is_a_range
        CHECK ((after_cut_min_percent IS NULL AND after_cut_max_percent IS NULL)
               OR (after_cut_min_percent BETWEEN 1 AND 100
                   AND after_cut_max_percent BETWEEN after_cut_min_percent AND 100)),
    ADD CONSTRAINT vendor_item_cuts_pieces_is_a_range
        CHECK ((pieces_per_kg_min IS NULL AND pieces_per_kg_max IS NULL)
               OR (pieces_per_kg_min BETWEEN 1 AND 500
                   AND pieces_per_kg_max BETWEEN pieces_per_kg_min AND 500));

ALTER TABLE order_items
    ADD COLUMN after_cut_min_percent smallint,
    ADD COLUMN after_cut_max_percent smallint,
    ADD COLUMN pieces_per_kg_min     smallint,
    ADD COLUMN pieces_per_kg_max     smallint;

-- +goose Down
ALTER TABLE order_items
    DROP COLUMN pieces_per_kg_max,
    DROP COLUMN pieces_per_kg_min,
    DROP COLUMN after_cut_max_percent,
    DROP COLUMN after_cut_min_percent;

ALTER TABLE vendor_item_cuts
    DROP CONSTRAINT vendor_item_cuts_pieces_is_a_range,
    DROP CONSTRAINT vendor_item_cuts_after_cut_is_a_range,
    DROP COLUMN pieces_per_kg_max,
    DROP COLUMN pieces_per_kg_min,
    DROP COLUMN after_cut_max_percent,
    DROP COLUMN after_cut_min_percent;
