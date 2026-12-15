-- +goose Up

-- Weekly opening hours, at most one interval per day. weekday follows Postgres
-- `extract(dow)` and Go's time.Weekday: 0 is Sunday. Times are wall-clock times
-- in Asia/Kolkata; every store is in the same zone, so no zone is stored.
--
-- A weekday with no row is treated the same as a closed day.
CREATE TABLE vendor_hours (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_id  uuid NOT NULL REFERENCES vendors (id) ON DELETE CASCADE,
    weekday    smallint NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    opens      time,
    closes     time,
    closed     boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (vendor_id, weekday),
    -- An open day needs both ends and cannot run past midnight. A closed day
    -- may keep its usual times so reopening it restores them.
    CONSTRAINT vendor_hours_open_day_has_times
        CHECK (closed OR (opens IS NOT NULL AND closes IS NOT NULL)),
    CONSTRAINT vendor_hours_opens_before_closes
        CHECK (opens < closes)
);

CREATE TRIGGER vendor_hours_set_updated_at
    BEFORE UPDATE ON vendor_hours
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE vendor_hours;
