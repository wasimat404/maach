// Package admin implements the super-admin API: reviewing store registrations
// now, orders and the fish catalogue in later milestones.
package admin

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/vendors"
)

// Handler exposes the admin API. Every route runs behind
// auth.RequireRole(auth.RoleAdmin).
type Handler struct {
	queries *dbgen.Queries
	docs    *vendors.Documents
	log     *zap.Logger
	// storeChanged is told the slug of a store whose status an admin changed.
	storeChanged func(ctx context.Context, slug string)
}

// NewHandler returns the admin HTTP handler. storeChanged is called after a
// store is approved, rejected or suspended, so that whoever caches its public
// page can drop it: a suspended store should disappear now, not in a while.
func NewHandler(pool *pgxpool.Pool, docs *vendors.Documents, storeChanged func(ctx context.Context, slug string), log *zap.Logger) *Handler {
	h := &Handler{docs: docs, storeChanged: storeChanged, log: log}
	if pool != nil {
		h.queries = dbgen.New(pool)
	}
	return h
}

// Routes returns the router mounted at /v1/admin.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/vendors", h.listVendors)
	r.Post("/vendors/{id}/approve", h.transition(vendors.StatusApproved))
	r.Post("/vendors/{id}/reject", h.transition(vendors.StatusRejected))
	r.Post("/vendors/{id}/suspend", h.transition(vendors.StatusSuspended))
	r.Get("/vendors/{id}/documents", h.listDocuments)
	return r
}

var vendorStatuses = map[string]bool{
	vendors.StatusDraft: true, vendors.StatusPendingReview: true, vendors.StatusApproved: true,
	vendors.StatusRejected: true, vendors.StatusSuspended: true,
}

func (h *Handler) listVendors(w http.ResponseWriter, r *http.Request) {
	limit, cursor, err := httpx.PageParams(r)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "limit must be 1 to 100 and cursor must come from next_cursor")
		return
	}
	params := dbgen.ListVendorsForAdminParams{PageLimit: int32(limit) + 1} //nolint:gosec // limit is bounded by PageParams
	if status := r.URL.Query().Get("status"); status != "" {
		if !vendorStatuses[status] {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_status", "status must be one of draft, pending_review, approved, rejected, suspended")
			return
		}
		params.Status = &status
	}
	if cursor != nil {
		params.BeforeCreatedAt = &cursor.CreatedAt
		params.BeforeID = uuid.NullUUID{UUID: cursor.ID, Valid: true}
	}

	rows, err := h.queries.ListVendorsForAdmin(r.Context(), params)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list vendors", err)
		return
	}
	page := httpx.Page[vendors.Response]{Items: make([]vendors.Response, 0, len(rows))}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		next := httpx.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}.Encode()
		page.NextCursor = &next
	}
	for _, row := range rows {
		page.Items = append(page.Items, vendors.NewResponse(row))
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

type documentResponse struct {
	vendors.DocumentResponse
	URL          string `json:"url"`
	URLExpiresIn int    `json:"url_expires_in"`
}

// listDocuments returns a store's KYC documents with links that work for five
// minutes. The list is not paginated: a store has at most one document per kind.
func (h *Handler) listDocuments(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "vendor not found")
		return
	}
	if _, err := h.queries.GetVendorByID(r.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, r, http.StatusNotFound, "not_found", "vendor not found")
			return
		}
		httpx.WriteInternal(w, r, h.log, "load vendor", err)
		return
	}
	docs, err := h.docs.ForAdmin(r.Context(), id)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list documents", err)
		return
	}

	// Each call hands out working links to identity documents, so it is recorded.
	admin, _ := auth.PrincipalFrom(r.Context())
	httpx.AddLogField(r.Context(), "vendor_id", id.String())
	h.log.Info("vendor documents viewed",
		zap.String("request_id", httpx.RequestIDFrom(r.Context())),
		zap.String("vendor_id", id.String()),
		zap.String("admin_user_id", admin.UserID.String()),
		zap.Int("documents", len(docs)),
	)

	items := make([]documentResponse, 0, len(docs))
	for _, d := range docs {
		items = append(items, documentResponse{
			DocumentResponse: vendors.NewDocumentResponse(d.Document),
			URL:              d.URL,
			URLExpiresIn:     int(vendors.DownloadURLTTL.Seconds()),
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// allowedFrom is the store review state machine: which statuses each admin
// action may be taken from.
var allowedFrom = map[string][]string{
	vendors.StatusApproved:  {vendors.StatusPendingReview, vendors.StatusSuspended},
	vendors.StatusRejected:  {vendors.StatusPendingReview},
	vendors.StatusSuspended: {vendors.StatusApproved},
}

type rejectBody struct {
	Reason string `json:"reason" validate:"required,min=5,max=500"`
}

func (h *Handler) transition(to string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, r, http.StatusNotFound, "not_found", "vendor not found")
			return
		}
		params := dbgen.SetVendorStatusParams{ID: id, NewStatus: to, AllowedFrom: allowedFrom[to]}
		if to == vendors.StatusRejected {
			var body rejectBody
			if !httpx.Bind(w, r, &body) {
				return
			}
			reason := strings.TrimSpace(body.Reason)
			params.Reason = &reason
		}

		vendor, err := h.queries.SetVendorStatus(r.Context(), params)
		if errors.Is(err, pgx.ErrNoRows) {
			h.explainNoTransition(w, r, id, to)
			return
		}
		if err != nil {
			httpx.WriteInternal(w, r, h.log, "set vendor status", err)
			return
		}

		admin, _ := auth.PrincipalFrom(r.Context())
		httpx.AddLogField(r.Context(), "vendor_id", vendor.ID.String())
		h.log.Info("vendor status changed",
			zap.String("request_id", httpx.RequestIDFrom(r.Context())),
			zap.String("vendor_id", vendor.ID.String()),
			zap.String("to_status", to),
			zap.String("admin_user_id", admin.UserID.String()),
		)
		h.storeChanged(r.Context(), vendor.Slug)
		httpx.WriteJSON(w, http.StatusOK, vendors.NewResponse(vendor))
	}
}

// explainNoTransition distinguishes "no such vendor" from "not allowed from its
// current status" after the atomic update matched nothing.
func (h *Handler) explainNoTransition(w http.ResponseWriter, r *http.Request, id uuid.UUID, to string) {
	current, err := h.queries.GetVendorByID(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "vendor not found")
		return
	}
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "load vendor", err)
		return
	}
	httpx.WriteError(w, r, http.StatusConflict, "invalid_transition",
		"a vendor that is "+current.Status+" cannot be moved to "+to)
}
