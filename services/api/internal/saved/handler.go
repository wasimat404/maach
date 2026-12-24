package saved

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/catalog"
	"maach/services/api/internal/platform/httpx"
)

// Handler exposes the caller's saved lists.
type Handler struct {
	svc *Service
	log *zap.Logger
}

// NewHandler returns the saved-lists HTTP handler.
func NewHandler(svc *Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Routes returns the router mounted at /v1/me/saved, behind auth.Authenticate.
//
// Saving is a PUT to the thing's own address and unsaving a DELETE of it, so
// both can be repeated without harm: a heart tapped on a bad connection is
// sent again and ends up as the person left it.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Put("/fish/{id}", h.change(h.svc.SaveFish, "fish"))
	r.Delete("/fish/{id}", h.change(h.svc.UnsaveFish, "fish"))
	r.Put("/shops/{id}", h.change(h.svc.SaveShop, "shop"))
	r.Delete("/shops/{id}", h.change(h.svc.UnsaveShop, "shop"))
	return r
}

// ShopResponse is a favourite shop: enough to name it and link to its page.
// Whether it is open, and how far away, depends on where the person is, which
// the list of nearby shops answers.
type ShopResponse struct {
	ID          uuid.UUID `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	RatingAvg   *float64  `json:"rating_avg"`
	RatingCount int32     `json:"rating_count"`
}

// Response is everything the caller has saved, each list newest first.
type Response struct {
	Fish  []catalog.FishResponse `json:"fish"`
	Shops []ShopResponse         `json:"shops"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	lists, err := h.svc.For(r.Context(), principal.UserID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list saved", err)
		return
	}
	res := Response{
		Fish:  make([]catalog.FishResponse, len(lists.Fish)),
		Shops: make([]ShopResponse, len(lists.Shops)),
	}
	for i, f := range lists.Fish {
		res.Fish[i] = catalog.NewFishResponse(f)
	}
	for i, s := range lists.Shops {
		res.Shops[i] = ShopResponse{ID: s.ID, Slug: s.Slug, Name: s.Name, RatingAvg: s.RatingAvg, RatingCount: s.RatingCount}
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

// change returns the handler for saving or unsaving one kind of thing.
func (h *Handler) change(do func(ctx context.Context, userID, id uuid.UUID) error, kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, _ := auth.PrincipalFrom(r.Context())
		id, err := uuid.Parse(chi.URLParam(r, "id"))
		if err != nil {
			httpx.WriteError(w, r, http.StatusNotFound, "not_found", "no such "+kind)
			return
		}
		switch err := do(r.Context(), principal.UserID, id); {
		case errors.Is(err, ErrNotFound):
			httpx.WriteError(w, r, http.StatusNotFound, "not_found", "no such "+kind)
		case errors.Is(err, ErrLimitReached):
			httpx.WriteError(w, r, http.StatusConflict, "saved_limit_reached",
				"you can save up to "+strconv.Itoa(MaxPerKind)+" of these; remove one to add another")
		case err != nil:
			httpx.WriteInternal(w, r, h.log, "change saved "+kind, err)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
