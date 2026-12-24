-- +goose Up

-- A review can say more than one number: how the fish was and how the
-- delivery went, each out of five and each optional, beside the overall
-- rating a review has always had. It can also carry photographs.
--
-- hidden_at is set by an admin who takes a review down (abuse, a photograph
-- of something other than the order). A hidden review is not shown to the
-- public and does not count towards the store's rating; its author still sees
-- it on their order, marked as taken down.
ALTER TABLE reviews
    ADD COLUMN fish_rating     smallint CHECK (fish_rating BETWEEN 1 AND 5),
    ADD COLUMN delivery_rating smallint CHECK (delivery_rating BETWEEN 1 AND 5),
    ADD COLUMN hidden_at       timestamptz;

-- The photographs of a review, in the order their author put them. `key` is
-- where the copy we made lives in the media bucket: never the customer's own
-- upload, which is read once, written out again without its metadata, and
-- deleted.
CREATE TABLE review_photos (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    review_id  uuid NOT NULL REFERENCES reviews (id) ON DELETE CASCADE,
    position   smallint NOT NULL CHECK (position BETWEEN 1 AND 3),
    key        text NOT NULL UNIQUE,
    width      integer NOT NULL CHECK (width > 0),
    height     integer NOT NULL CHECK (height > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- At most three, each in its own place.
    CONSTRAINT review_photos_one_per_position UNIQUE (review_id, position)
);

CREATE TRIGGER review_photos_set_updated_at
    BEFORE UPDATE ON review_photos
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- A store's public reviews, newest first: the hidden ones are not in it.
CREATE INDEX reviews_public_idx ON reviews (vendor_id, created_at DESC, id DESC) WHERE hidden_at IS NULL;

-- +goose Down
DROP INDEX reviews_public_idx;
DROP TABLE review_photos;
ALTER TABLE reviews
    DROP COLUMN hidden_at,
    DROP COLUMN delivery_rating,
    DROP COLUMN fish_rating;
