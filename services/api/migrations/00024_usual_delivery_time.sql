-- +goose Up

-- How long a store usually takes to deliver, in minutes from the order being
-- placed to its being at the door: the middle of its most recent deliveries,
-- to the nearest five minutes. Nobody enters it. It is worked out again each
-- time the store delivers an order, and is NULL until there are enough recent
-- deliveries to say anything.
--
-- typical_delivery_as_of is when it was last worked out. A figure from long
-- ago is not shown: a store that has not delivered for a month has no usual
-- time any more.
ALTER TABLE vendors
    ADD COLUMN typical_delivery_minutes smallint CHECK (typical_delivery_minutes BETWEEN 5 AND 1440),
    ADD COLUMN typical_delivery_as_of   timestamptz,
    ADD CONSTRAINT vendors_typical_delivery_is_dated
        CHECK ((typical_delivery_minutes IS NULL) = (typical_delivery_as_of IS NULL));

-- +goose Down
ALTER TABLE vendors
    DROP CONSTRAINT vendors_typical_delivery_is_dated,
    DROP COLUMN typical_delivery_as_of,
    DROP COLUMN typical_delivery_minutes;
