-- name: UpsertVendorDocument :one
-- Records an uploaded document, replacing the vendor's current one of the same
-- kind and returning it to review. replaced_key is the object that is no longer
-- referenced (empty when there is none), so the caller can delete it.
WITH previous AS (
    SELECT s3_key FROM vendor_documents WHERE vendor_id = @vendor_id AND kind = @kind
)
INSERT INTO vendor_documents (vendor_id, kind, s3_key, content_type, size_bytes)
VALUES (@vendor_id, @kind, @s3_key, @content_type, @size_bytes)
ON CONFLICT (vendor_id, kind) DO UPDATE
   SET s3_key       = excluded.s3_key,
       content_type = excluded.content_type,
       size_bytes   = excluded.size_bytes,
       status       = 'pending',
       reviewed_by  = NULL,
       reviewed_at  = NULL,
       created_at   = now()
RETURNING sqlc.embed(vendor_documents),
          COALESCE((SELECT s3_key FROM previous WHERE s3_key <> @s3_key), '')::text AS replaced_key;

-- name: ListVendorDocuments :many
-- At most one row per kind, so this is bounded at five rows.
SELECT * FROM vendor_documents WHERE vendor_id = @vendor_id ORDER BY kind;
