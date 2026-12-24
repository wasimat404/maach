-- +goose Up

-- A customer can say that something was wrong with a delivered order: the
-- weight was short, the fish was not fresh, a line was missing. One report
-- an order, made while the fish can still be looked at, with photographs
-- where a photograph is the evidence.
--
-- A report is open until an admin closes it with what was decided, in words
-- the customer is shown. Money is not moved here: whatever is decided is
-- carried out by whoever decides it, and written down in `resolution`.
CREATE TABLE order_issues (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id    uuid NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    customer_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    vendor_id   uuid NOT NULL REFERENCES vendors (id) ON DELETE RESTRICT,
    kind        text NOT NULL CHECK (kind IN ('short_weight', 'not_fresh', 'wrong_item', 'wrong_cut',
                                              'missing_item', 'damaged', 'other')),
    -- The customer's own words. Absent, not empty, when none given.
    note        text CHECK (btrim(note) <> '' AND char_length(note) <= 1000),
    status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
        -- No longer than a notification's body, which is where the customer reads it.
    resolution  text CHECK (btrim(resolution) <> '' AND char_length(resolution) <= 400),
    resolved_by uuid REFERENCES users (id) ON DELETE RESTRICT,
    resolved_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT order_issues_one_per_order UNIQUE (order_id),
    -- A resolved report says what was decided, by whom and when; an open one
    -- says none of the three.
    CONSTRAINT order_issues_resolved_in_full
        CHECK ((status = 'resolved') = (resolution IS NOT NULL)
               AND (status = 'resolved') = (resolved_by IS NOT NULL)
               AND (status = 'resolved') = (resolved_at IS NOT NULL))
);

CREATE TRIGGER order_issues_set_updated_at
    BEFORE UPDATE ON order_issues
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- The reports waiting for an answer. They are few at any time; the lists of
-- orders narrowed to them find them here.
CREATE INDEX order_issues_open_idx ON order_issues (order_id) WHERE status = 'open';
-- A store's reports, for the day someone asks how often one is complained of.
CREATE INDEX order_issues_vendor_idx ON order_issues (vendor_id, created_at DESC);

-- The photographs of a report, in the order their author put them. As with a
-- review's, `key` is where the copy we made lives, never the upload itself.
CREATE TABLE order_issue_photos (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    issue_id   uuid NOT NULL REFERENCES order_issues (id) ON DELETE CASCADE,
    position   smallint NOT NULL CHECK (position BETWEEN 1 AND 3),
    key        text NOT NULL UNIQUE,
    width      integer NOT NULL CHECK (width > 0),
    height     integer NOT NULL CHECK (height > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT order_issue_photos_one_per_position UNIQUE (issue_id, position)
);

CREATE TRIGGER order_issue_photos_set_updated_at
    BEFORE UPDATE ON order_issue_photos
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE order_issue_photos;
DROP TABLE order_issues;
