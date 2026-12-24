package vendors

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/redis"
	"maach/services/api/internal/platform/storage"
)

const (
	// MaxDocumentBytes is the largest KYC document accepted (10 MiB). The
	// vendor_documents.size_bytes check holds the same number.
	MaxDocumentBytes = 10 << 20
	// UploadURLTTL is how long a presigned upload URL stays valid.
	UploadURLTTL = 5 * time.Minute
	// DownloadURLTTL is how long an admin's link to a document stays valid
	// (handoff section 8).
	DownloadURLTTL = 5 * time.Minute

	// A store may ask for this many upload URLs per window. Each URL can create
	// one object of up to MaxDocumentBytes, so this bounds what a single vendor
	// can put in the bucket without attaching it.
	presignLimit  = 30
	presignWindow = time.Hour
)

// documentExtensions maps each accepted content type to the extension used in
// the object key.
var documentExtensions = map[string]string{
	"application/pdf": "pdf",
	"image/jpeg":      "jpg",
	"image/png":       "png",
}

var (
	// ErrForeignKey means the key was not issued to this store for this kind.
	ErrForeignKey = errors.New("vendors: key was not issued for this store and document kind")
	// ErrNotUploaded means nothing has been uploaded under the key.
	ErrNotUploaded = errors.New("vendors: no object has been uploaded under this key")
	// ErrUnacceptableUpload means the uploaded object is not a document we accept.
	ErrUnacceptableUpload = errors.New("vendors: uploaded object has an unsupported type or size")
	// ErrDocumentsLocked means the store has been reviewed, and its documents
	// can no longer be replaced by its owner.
	ErrDocumentsLocked = errors.New("vendors: documents cannot be changed once the store has been approved")
)

// DocumentsOpen reports whether a store in this status may still upload
// documents. Once a store is approved, its documents are the evidence the
// approval rests on. If the owner could go on replacing them, they could be
// approved on a genuine licence and then swap it for anything at all, with
// nobody looking and the original gone. A suspended store is in the same
// position. Changing an approved store's documents is for an admin to arrange.
func DocumentsOpen(status string) bool {
	switch status {
	case StatusDraft, StatusPendingReview, StatusRejected:
		return true
	}
	return false
}

// UploadLimitError means the store has asked for too many upload URLs.
type UploadLimitError struct {
	RetryAfter time.Duration
}

func (e *UploadLimitError) Error() string { return "vendors: upload url limit reached" }

// Upload is a presigned slot for one document.
type Upload struct {
	Key string
	URL string
}

// AdminDocument is a document together with a short-lived link to its file.
type AdminDocument struct {
	Document dbgen.VendorDocument
	URL      string
}

// Documents implements KYC document upload. Files go straight from the browser
// to the private bucket; the API only signs the upload, checks it arrived and
// records the key.
type Documents struct {
	queries *dbgen.Queries
	bucket  *storage.Bucket
	limiter *redis.Limiter
	log     *zap.Logger
}

// NewDocuments returns the document service.
func NewDocuments(pool *pgxpool.Pool, bucket *storage.Bucket, limiter *redis.Limiter, log *zap.Logger) *Documents {
	return &Documents{queries: dbgen.New(pool), bucket: bucket, limiter: limiter, log: log}
}

// A document is uploaded under one prefix and kept under another.
//
// The browser PUTs to uploads/, through a URL that stays good for
// UploadURLTTL whatever happens in the meantime. If the uploaded object were
// itself the document of record, its owner could PUT to that URL again after
// attaching it, and what an admin opens would not be what was attached.
// So attaching copies the object to vendors/, where no upload URL has ever
// pointed, and the copy is what the row names.
//
// uploads/ therefore only ever holds files in transit and files nobody
// attached, and can be emptied by a lifecycle rule on the bucket.
func uploadPrefix(vendorID uuid.UUID, kind string) string {
	return "uploads/" + vendorID.String() + "/" + kind + "/"
}

func keptPrefix(vendorID uuid.UUID, kind string) string {
	return "vendors/" + vendorID.String() + "/" + kind + "/"
}

// Presign returns a URL the vendor's browser can PUT one file to. The key is
// unique per call, so an upload can never overwrite a document already on file.
func (d *Documents) Presign(ctx context.Context, vendorID uuid.UUID, kind, contentType string, size int64) (Upload, error) {
	ext, ok := documentExtensions[contentType]
	if !ok || size < 1 || size > MaxDocumentBytes {
		return Upload{}, ErrUnacceptableUpload
	}
	decision, err := d.limiter.Allow(ctx, "doc-presign:"+vendorID.String(), presignLimit, presignWindow)
	if err != nil {
		return Upload{}, err
	}
	if !decision.Allowed {
		return Upload{}, &UploadLimitError{RetryAfter: decision.RetryAfter}
	}

	key := uploadPrefix(vendorID, kind) + uuid.NewString() + "." + ext
	url, err := d.bucket.PresignPut(ctx, key, contentType, size, UploadURLTTL)
	if err != nil {
		return Upload{}, err
	}
	return Upload{Key: key, URL: url}, nil
}

// Attach records an uploaded file as the store's document of the given kind,
// replacing any earlier one and sending it back to review.
func (d *Documents) Attach(ctx context.Context, vendorID uuid.UUID, kind, key string) (dbgen.VendorDocument, error) {
	// The prefix carries the store id, so a vendor can only ever attach an object
	// that was signed for their own store. S3 keys are literal strings: "../" in
	// one does not climb out of the prefix.
	prefix := uploadPrefix(vendorID, kind)
	if !strings.HasPrefix(key, prefix) {
		return dbgen.VendorDocument{}, ErrForeignKey
	}
	kept := keptPrefix(vendorID, kind) + strings.TrimPrefix(key, prefix)

	// An upload is filed once. If this one already is, say so and stop: the
	// request was sent twice, or the upload URL was used again after filing,
	// and in neither case may the copy on file be written over.
	if filed, ok, err := d.filedAs(ctx, vendorID, kind, kept); err != nil || ok {
		return filed, err
	}

	obj, err := d.bucket.Head(ctx, key)
	if errors.Is(err, storage.ErrNotFound) {
		return dbgen.VendorDocument{}, ErrNotUploaded
	}
	if err != nil {
		return dbgen.VendorDocument{}, err
	}
	if _, ok := documentExtensions[obj.ContentType]; !ok || obj.Size < 1 || obj.Size > MaxDocumentBytes {
		return dbgen.VendorDocument{}, ErrUnacceptableUpload
	}

	// The upload URL fixes the type and the size of whatever is PUT to it, so
	// an object swapped in between the check above and this copy is still one
	// the check would have passed.
	if err := d.bucket.Copy(ctx, key, kept); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return dbgen.VendorDocument{}, ErrNotUploaded
		}
		return dbgen.VendorDocument{}, err
	}

	row, err := d.queries.UpsertVendorDocument(ctx, dbgen.UpsertVendorDocumentParams{
		VendorID:    vendorID,
		Kind:        kind,
		S3Key:       kept,
		ContentType: obj.ContentType,
		SizeBytes:   int32(obj.Size), //nolint:gosec // bounded by MaxDocumentBytes above
	})
	if err != nil {
		return dbgen.VendorDocument{}, fmt.Errorf("vendors: record document: %w", err)
	}
	// The upload has served its purpose. Left behind, it only costs storage.
	if err := d.bucket.Delete(ctx, key); err != nil {
		d.log.Warn("attached upload was not deleted", zap.String("vendor_id", vendorID.String()), zap.Error(err))
	}
	if row.ReplacedKey != "" {
		// The row no longer points at the old file. If this delete fails the file
		// is unreachable through the API; it only costs storage.
		if err := d.bucket.Delete(ctx, row.ReplacedKey); err != nil {
			d.log.Warn("replaced document was not deleted",
				zap.String("vendor_id", vendorID.String()),
				zap.String("document_id", row.VendorDocument.ID.String()),
				zap.Error(err),
			)
		}
	}
	return row.VendorDocument, nil
}

// filedAs returns the store's document of a kind if the object it names is
// kept.
func (d *Documents) filedAs(ctx context.Context, vendorID uuid.UUID, kind, kept string) (dbgen.VendorDocument, bool, error) {
	rows, err := d.queries.ListVendorDocuments(ctx, vendorID)
	if err != nil {
		return dbgen.VendorDocument{}, false, fmt.Errorf("vendors: list documents: %w", err)
	}
	for _, row := range rows {
		if row.Kind == kind && row.S3Key == kept {
			return row, true, nil
		}
	}
	return dbgen.VendorDocument{}, false, nil
}

// List returns the store's documents as its owner may see them: which kinds
// are on file and where each stands, without a link to any of them. An owner
// has the files; what they need is to know which have arrived and whether
// one was turned down.
func (d *Documents) List(ctx context.Context, vendorID uuid.UUID) ([]dbgen.VendorDocument, error) {
	rows, err := d.queries.ListVendorDocuments(ctx, vendorID)
	if err != nil {
		return nil, fmt.Errorf("vendors: list documents: %w", err)
	}
	return rows, nil
}

// ForAdmin returns the store's documents, each with a link that works for
// DownloadURLTTL.
func (d *Documents) ForAdmin(ctx context.Context, vendorID uuid.UUID) ([]AdminDocument, error) {
	rows, err := d.queries.ListVendorDocuments(ctx, vendorID)
	if err != nil {
		return nil, fmt.Errorf("vendors: list documents: %w", err)
	}
	docs := make([]AdminDocument, 0, len(rows))
	for _, row := range rows {
		url, err := d.bucket.PresignGet(ctx, row.S3Key, DownloadURLTTL)
		if err != nil {
			return nil, err
		}
		docs = append(docs, AdminDocument{Document: row, URL: url})
	}
	return docs, nil
}

// DocumentResponse is the JSON view of a KYC document. The object key is never
// part of it: the bucket is private and the key is of no use to a client.
type DocumentResponse struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	ContentType string    `json:"content_type"`
	SizeBytes   int32     `json:"size_bytes"`
	Status      string    `json:"status"`
	UploadedAt  time.Time `json:"uploaded_at"`
}

// NewDocumentResponse converts a database row to its JSON view.
func NewDocumentResponse(d dbgen.VendorDocument) DocumentResponse {
	return DocumentResponse{
		ID: d.ID, Kind: d.Kind, ContentType: d.ContentType,
		SizeBytes: d.SizeBytes, Status: d.Status, UploadedAt: d.CreatedAt,
	}
}

// ListDocuments handles GET /v1/vendor/documents: the documents the caller's
// store has on file. It runs behind RequireStore. A store has at most one
// document of each kind, so the list is one page of five at most and says so
// in the shape every list has.
func (h *Handler) ListDocuments(w http.ResponseWriter, r *http.Request) {
	store, _ := StoreFrom(r.Context())
	rows, err := h.docs.List(r.Context(), store.ID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list documents", err)
		return
	}
	page := httpx.Page[DocumentResponse]{Items: make([]DocumentResponse, len(rows))}
	for i, row := range rows {
		page.Items[i] = NewDocumentResponse(row)
	}
	// What is on file changes when the owner uploads; nothing should hold an old answer.
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, page)
}

func writeDocumentsLocked(w http.ResponseWriter, r *http.Request) {
	httpx.WriteError(w, r, http.StatusConflict, "documents_locked",
		"this store has been reviewed; contact support to change its documents")
}

type presignBody struct {
	Kind        string `json:"kind" validate:"required,oneof=trade_license fssai gst bank_proof id_proof"`
	ContentType string `json:"content_type" validate:"required,oneof=application/pdf image/jpeg image/png"`
	SizeBytes   int64  `json:"size_bytes" validate:"required,min=1,max=10485760"`
}

type presignResponse struct {
	Key       string            `json:"key"`
	UploadURL string            `json:"upload_url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ExpiresIn int               `json:"expires_in"`
}

// PresignDocument handles POST /v1/vendor/documents/presign. It runs behind
// RequireStore.
func (h *Handler) PresignDocument(w http.ResponseWriter, r *http.Request) {
	store, _ := StoreFrom(r.Context())
	if !DocumentsOpen(store.Status) {
		writeDocumentsLocked(w, r)
		return
	}
	var body presignBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	upload, err := h.docs.Presign(r.Context(), store.ID, body.Kind, body.ContentType, body.SizeBytes)
	var limited *UploadLimitError
	switch {
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limited.RetryAfter.Seconds()))))
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "too many uploads; try again later")
	case err != nil:
		httpx.WriteInternal(w, r, h.log, "presign document", err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		httpx.WriteJSON(w, http.StatusOK, presignResponse{
			Key:       upload.Key,
			UploadURL: upload.URL,
			Method:    http.MethodPut,
			Headers:   map[string]string{"Content-Type": body.ContentType},
			ExpiresIn: int(UploadURLTTL.Seconds()),
		})
	}
}

type attachBody struct {
	Kind string `json:"kind" validate:"required,oneof=trade_license fssai gst bank_proof id_proof"`
	Key  string `json:"key" validate:"required,max=200"`
}

// AttachDocument handles POST /v1/vendor/documents. It runs behind RequireStore.
func (h *Handler) AttachDocument(w http.ResponseWriter, r *http.Request) {
	store, _ := StoreFrom(r.Context())
	if !DocumentsOpen(store.Status) {
		writeDocumentsLocked(w, r)
		return
	}
	var body attachBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	doc, err := h.docs.Attach(r.Context(), store.ID, body.Kind, body.Key)
	switch {
	case errors.Is(err, ErrForeignKey):
		httpx.WriteInvalidField(w, r, "key", "is not an upload issued for this store and document kind")
	case errors.Is(err, ErrNotUploaded):
		httpx.WriteInvalidField(w, r, "key", "has no uploaded file; upload it to upload_url first")
	case errors.Is(err, ErrUnacceptableUpload):
		httpx.WriteInvalidField(w, r, "key", "is not a PDF, JPEG or PNG of at most 10 MB")
	case err != nil:
		httpx.WriteInternal(w, r, h.log, "attach document", err)
	default:
		httpx.WriteJSON(w, http.StatusCreated, NewDocumentResponse(doc))
	}
}
