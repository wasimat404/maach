-- +goose Up

-- A regular order is an order a customer wants placed for them on chosen days
-- of the week: the same fish, cut the same way, from the same shop to the same
-- address, at a time of day they pick. The worker places it as the customer
-- would have, at that day's prices, and tells them.
--
-- It is cash on delivery, like every order today. max_total_paise is the
-- customer's guard against a price they did not agree to: a day that would
-- cost more is skipped and they are told.
CREATE TABLE regular_orders (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id     uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    vendor_id       uuid NOT NULL REFERENCES vendors (id) ON DELETE RESTRICT,
    address_id      uuid NOT NULL REFERENCES addresses (id) ON DELETE RESTRICT,
    -- The days it is placed on: 0 is Sunday, 6 is Saturday. In ascending
    -- order, each once.
    weekdays        smallint[] NOT NULL
                    CHECK (cardinality(weekdays) BETWEEN 1 AND 7
                           AND weekdays <@ ARRAY[0, 1, 2, 3, 4, 5, 6]::smallint[]),
    -- The time of day it is placed at, in minutes after midnight in India.
    place_at_minute smallint NOT NULL CHECK (place_at_minute BETWEEN 0 AND 1439),
    max_total_paise integer CHECK (max_total_paise > 0),
    status          text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused', 'ended')),
    -- The first day it may be placed on: the day it was set up if that day's
    -- time had not yet come, otherwise the next.
    starts_on       date NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER regular_orders_set_updated_at
    BEFORE UPDATE ON regular_orders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A customer's regular orders, for their own list, and the count that caps them.
CREATE INDEX regular_orders_customer_idx ON regular_orders (customer_id, created_at DESC, id DESC)
    WHERE status <> 'ended';
-- What the worker walks each minute: the active ones whose time has come.
CREATE INDEX regular_orders_due_idx ON regular_orders (place_at_minute, id) WHERE status = 'active';

-- What is ordered each time, in the sequence the customer's cart had it.
CREATE TABLE regular_order_items (
    regular_order_id uuid NOT NULL REFERENCES regular_orders (id) ON DELETE CASCADE,
    line_number      smallint NOT NULL CHECK (line_number >= 1),
    vendor_item_id   uuid NOT NULL REFERENCES vendor_items (id) ON DELETE RESTRICT,
    cut_code         text NOT NULL REFERENCES cut_types (code) ON DELETE RESTRICT,
    quantity_grams   integer NOT NULL CHECK (quantity_grams > 0),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (regular_order_id, line_number)
);

CREATE TRIGGER regular_order_items_set_updated_at
    BEFORE UPDATE ON regular_order_items
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- What happened on each day a regular order came due: an order was placed, or
-- it was not and why. One row a day at most, which is also what stops two
-- workers from both dealing with the same day.
CREATE TABLE regular_order_runs (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    regular_order_id uuid NOT NULL REFERENCES regular_orders (id) ON DELETE CASCADE,
    run_on           date NOT NULL,
    outcome          text NOT NULL CHECK (outcome IN ('placed', 'skipped')),
    reason           text CHECK (reason ~ '^[a-z]+(_[a-z]+)*$'),
    order_id         uuid REFERENCES orders (id) ON DELETE RESTRICT,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT regular_order_runs_one_a_day UNIQUE (regular_order_id, run_on),
    -- A day that was placed has its order and no reason; a day that was
    -- skipped has a reason and no order.
    CONSTRAINT regular_order_runs_outcome_is_whole
        CHECK ((outcome = 'placed') = (order_id IS NOT NULL) AND (outcome = 'skipped') = (reason IS NOT NULL))
);

CREATE TRIGGER regular_order_runs_set_updated_at
    BEFORE UPDATE ON regular_order_runs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE regular_order_runs;
DROP TABLE regular_order_items;
DROP TABLE regular_orders;
