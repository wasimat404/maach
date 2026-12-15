-- +goose Up

-- What a customer thought of an order once it was delivered: one review per
-- order, never more. vendors.rating_avg and rating_count are kept in step with
-- this table by the transaction that writes a review.
CREATE TABLE reviews (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id    uuid NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    customer_id uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    vendor_id   uuid NOT NULL REFERENCES vendors (id) ON DELETE RESTRICT,
    rating      smallint NOT NULL CHECK (rating BETWEEN 1 AND 5),
    -- Optional words to go with the stars. Absent, not empty, when none given.
    text        text CHECK (btrim(text) <> '' AND char_length(text) <= 1000),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT reviews_one_per_order UNIQUE (order_id)
);

-- A store's reviews, newest first, and the scan that recomputes its rating.
CREATE INDEX reviews_vendor_idx ON reviews (vendor_id, created_at DESC, id DESC);

CREATE TRIGGER reviews_set_updated_at
    BEFORE UPDATE ON reviews
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE reviews;
