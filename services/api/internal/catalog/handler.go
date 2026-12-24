package catalog

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/platform/httpx"
)

// How long clients and the CDN may reuse catalogue responses. The catalogue
// changes when an admin edits it, which is rare, and a minute of staleness is
// harmless: prices and stock are not part of it.
const (
	fishCacheControl     = "public, max-age=60"
	cutTypesCacheControl = "public, max-age=300"
)

// Handler exposes the catalogue: read-only to everyone, editable by admins.
type Handler struct {
	svc *Service
	log *zap.Logger
}

// NewHandler returns the catalogue HTTP handler.
func NewHandler(svc *Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// AdminRoutes returns the router mounted at /v1/admin/fish. The caller puts it
// behind auth.RequireRole(auth.RoleAdmin).
func (h *Handler) AdminRoutes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.adminListFish)
	r.Post("/", h.createFish)
	r.Patch("/{id}", h.updateFish)
	return r
}

// ListCutTypes handles GET /v1/cut-types.
func (h *Handler) ListCutTypes(w http.ResponseWriter, r *http.Request) {
	cuts, err := h.svc.CutTypes(r.Context())
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list cut types", err)
		return
	}
	items := make([]CutTypeResponse, 0, len(cuts))
	for _, c := range cuts {
		items = append(items, CutTypeResponse{Code: c.Code, Names: c.Names})
	}
	w.Header().Set("Cache-Control", cutTypesCacheControl)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ListFish handles GET /v1/fish: the active catalogue, alphabetical and paged,
// or the best matches for ?q=.
func (h *Handler) ListFish(w http.ResponseWriter, r *http.Request) {
	rows, next, ok := h.fishPage(w, r, false)
	if !ok {
		return
	}
	page := httpx.Page[FishResponse]{Items: make([]FishResponse, 0, len(rows)), NextCursor: next}
	for _, f := range rows {
		page.Items = append(page.Items, NewFishResponse(f))
	}
	w.Header().Set("Cache-Control", fishCacheControl)
	httpx.WriteJSON(w, http.StatusOK, page)
}

func (h *Handler) adminListFish(w http.ResponseWriter, r *http.Request) {
	rows, next, ok := h.fishPage(w, r, true)
	if !ok {
		return
	}
	page := httpx.Page[AdminFishResponse]{Items: make([]AdminFishResponse, 0, len(rows)), NextCursor: next}
	for _, f := range rows {
		page.Items = append(page.Items, newAdminFishResponse(f))
	}
	httpx.WriteJSON(w, http.StatusOK, page)
}

// fishPosition is the keyset position of the alphabetical listing.
type fishPosition struct {
	Slug string `json:"s"`
}

// fishPage reads the list parameters shared by the public and admin listings
// and runs the query. On a bad request it writes the response and returns
// ok == false.
func (h *Handler) fishPage(w http.ResponseWriter, r *http.Request, includeInactive bool) (rows []dbgen.Fish, next *string, ok bool) {
	q := r.URL.Query()
	limit, err := httpx.PageLimit(r)
	if err != nil {
		httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "limit must be 1 to 100")
		return nil, nil, false
	}
	filter := FishFilter{Query: q.Get("q"), IncludeInactive: includeInactive, Limit: limit}
	if category := q.Get("category"); category != "" {
		if !ValidCategory(category) {
			httpx.WriteError(w, r, http.StatusBadRequest, "invalid_category", "category must be one of freshwater, sea, prawn, crab, dried")
			return nil, nil, false
		}
		filter.Category = &category
	}
	paged := filter.Query == ""
	if paged {
		if raw := q.Get("cursor"); raw != "" {
			var pos fishPosition
			if err := httpx.DecodeCursor(raw, &pos); err != nil || pos.Slug == "" {
				httpx.WriteError(w, r, http.StatusBadRequest, "invalid_page", "cursor must come from next_cursor")
				return nil, nil, false
			}
			filter.AfterSlug = pos.Slug
		}
		// One extra row tells us whether there is a next page.
		filter.Limit = limit + 1
	}

	rows, err = h.svc.Fish(r.Context(), filter)
	switch {
	case errors.Is(err, ErrQueryTooShort):
		httpx.WriteError(w, r, http.StatusBadRequest, "query_too_short", "q must be at least 2 characters")
		return nil, nil, false
	case err != nil:
		httpx.WriteInternal(w, r, h.log, "list fish", err)
		return nil, nil, false
	}
	if paged && len(rows) > limit {
		rows = rows[:limit]
		cursor := httpx.EncodeCursor(fishPosition{Slug: rows[limit-1].Slug})
		next = &cursor
	}
	return rows, next, true
}

type createFishBody struct {
	Slug     string     `json:"slug" validate:"omitempty,max=60"`
	Names    i18n.Names `json:"names" validate:"required"`
	Aliases  []string   `json:"aliases"`
	Category string     `json:"category" validate:"required,oneof=freshwater sea prawn crab dried"`
	Habitat  string     `json:"habitat" validate:"omitempty,oneof=pond river estuary sea"`
}

func (h *Handler) createFish(w http.ResponseWriter, r *http.Request) {
	var body createFishBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	if body.Slug != "" && slugify(body.Slug) != body.Slug {
		httpx.WriteInvalidField(w, r, "slug", "must be lower-case letters and digits separated by single hyphens")
		return
	}
	fish, err := h.svc.Create(r.Context(), NewFish(body))
	if err != nil {
		h.writeEditError(w, r, "create fish", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, newAdminFishResponse(fish))
}

type updateFishBody struct {
	Names    i18n.Names `json:"names"`
	Aliases  *[]string  `json:"aliases"`
	Category *string    `json:"category" validate:"omitempty,oneof=freshwater sea prawn crab dried"`
	Habitat  *string    `json:"habitat" validate:"omitempty,oneof=pond river estuary sea"`
	IsActive *bool      `json:"is_active"`
}

func (h *Handler) updateFish(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "fish not found")
		return
	}
	var body updateFishBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	fish, err := h.svc.Update(r.Context(), id, FishPatch(body))
	if err != nil {
		h.writeEditError(w, r, "update fish", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, newAdminFishResponse(fish))
}

// writeEditError maps what Create and Update can return to a response.
func (h *Handler) writeEditError(w http.ResponseWriter, r *http.Request, op string, err error) {
	switch {
	case errors.Is(err, ErrFishNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "fish not found")
	case errors.Is(err, ErrSlugTaken):
		httpx.WriteError(w, r, http.StatusConflict, "slug_taken", "another fish already uses this slug")
	case errors.Is(err, ErrSlugRequired):
		httpx.WriteInvalidField(w, r, "slug", "is required when the English name has no letters or digits")
	case errors.Is(err, i18n.ErrInvalidNames):
		httpx.WriteInvalidField(w, r, "names", "needs an English name; names are en, bn and hi only, up to 60 characters each")
	case errors.Is(err, ErrInvalidAliases):
		httpx.WriteInvalidField(w, r, "aliases", "can hold at most 20 aliases of up to 40 characters each")
	default:
		httpx.WriteInternal(w, r, h.log, op, err)
	}
}
