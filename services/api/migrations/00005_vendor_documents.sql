-- +goose Up
-- KYC documents a vendor uploads for review. The files live in a private S3
-- bucket; this table holds only the object key. One current document per kind:
-- uploading again replaces it and sends it back to review.
CREATE TABLE vendor_documents (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    vendor_id    uuid NOT NULL REFERENCES vendors (id) ON DELETE RESTRICT,
    kind         text NOT NULL
                 CHECK (kind IN ('trade_license', 'fssai', 'gst', 'bank_proof', 'id_proof')),
    s3_key       text NOT NULL UNIQUE,
    content_type text NOT NULL
                 CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    size_bytes   integer NOT NULL CHECK (size_bytes BETWEEN 1 AND 10485760),
    status       text NOT NULL DEFAULT 'pending'
                 CHECK (status IN ('pending', 'approved', 'rejected')),
    reviewed_by  uuid REFERENCES users (id) ON DELETE SET NULL,
    reviewed_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (vendor_id, kind),
    CONSTRAINT vendor_documents_review_matches_status
        CHECK ((status = 'pending') = (reviewed_at IS NULL))
);

CREATE TRIGGER vendor_documents_set_updated_at
    BEFORE UPDATE ON vendor_documents
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- +goose Down
DROP TABLE vendor_documents;
