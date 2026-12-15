package addresses

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/platform/httpx"
)

// Handler exposes the caller's address book.
type Handler struct {
	svc *Service
	log *zap.Logger
}

// NewHandler returns the addresses HTTP handler.
func NewHandler(svc *Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Routes returns the router mounted at /v1/me/addresses, behind
// auth.Authenticate. Any signed-in account may keep addresses: a fish seller
// buys fish too.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Get("/", h.list)
	r.Post("/", h.create)
	r.Patch("/{id}", h.update)
	r.Delete("/{id}", h.remove)
	return r
}

// Response is an address as its owner sees it.
type Response struct {
	ID        uuid.UUID `json:"id"`
	Label     string    `json:"label"`
	Line1     string    `json:"line1"`
	Line2     *string   `json:"line2"`
	Landmark  *string   `json:"landmark"`
	City      string    `json:"city"`
	Pincode   string    `json:"pincode"`
	Location  geo.Point `json:"location"`
	IsDefault bool      `json:"is_default"`
	CreatedAt time.Time `json:"created_at"`
}

// NewResponse builds the API representation of an address.
func NewResponse(a dbgen.Address) Response {
	return Response{
		ID:        a.ID,
		Label:     a.Label,
		Line1:     a.Line1,
		Line2:     a.Line2,
		Landmark:  a.Landmark,
		City:      a.City,
		Pincode:   a.Pincode,
		Location:  a.Location,
		IsDefault: a.IsDefault,
		CreatedAt: a.CreatedAt,
	}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	rows, err := h.svc.List(r.Context(), principal.UserID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "list addresses", err)
		return
	}
	items := make([]Response, 0, len(rows))
	for _, a := range rows {
		items = append(items, NewResponse(a))
	}
	// One page always: an account holds at most MaxPerUser addresses.
	httpx.WriteJSON(w, http.StatusOK, httpx.Page[Response]{Items: items})
}

type createBody struct {
	Label     string   `json:"label" validate:"required,notblank,max=30"`
	Line1     string   `json:"line1" validate:"required,notblank,max=120"`
	Line2     *string  `json:"line2" validate:"omitempty,max=120"`
	Landmark  *string  `json:"landmark" validate:"omitempty,max=120"`
	City      string   `json:"city" validate:"required,notblank,max=60"`
	Pincode   string   `json:"pincode" validate:"required,pincode"`
	Lat       *float64 `json:"lat" validate:"required,min=-90,max=90"`
	Lng       *float64 `json:"lng" validate:"required,min=-180,max=180"`
	IsDefault bool     `json:"is_default"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	var body createBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	created, err := h.svc.Create(r.Context(), principal.UserID, NewAddress{
		Label:       strings.TrimSpace(body.Label),
		Line1:       strings.TrimSpace(body.Line1),
		Line2:       trimmed(body.Line2),
		Landmark:    trimmed(body.Landmark),
		City:        strings.TrimSpace(body.City),
		Pincode:     body.Pincode,
		Location:    geo.Point{Lat: *body.Lat, Lng: *body.Lng},
		MakeDefault: body.IsDefault,
	})
	if err != nil {
		h.writeError(w, r, "create address", err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, NewResponse(created))
}

type updateBody struct {
	Label     *string                `json:"label" validate:"omitempty,notblank,max=30"`
	Line1     *string                `json:"line1" validate:"omitempty,notblank,max=120"`
	Line2     httpx.Nullable[string] `json:"line2" validate:"omitempty,max=120"`
	Landmark  httpx.Nullable[string] `json:"landmark" validate:"omitempty,max=120"`
	City      *string                `json:"city" validate:"omitempty,notblank,max=60"`
	Pincode   *string                `json:"pincode" validate:"omitempty,pincode"`
	Lat       *float64               `json:"lat" validate:"omitempty,min=-90,max=90"`
	Lng       *float64               `json:"lng" validate:"omitempty,min=-180,max=180"`
	IsDefault *bool                  `json:"is_default"`
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	id, ok := addressID(w, r)
	if !ok {
		return
	}
	var body updateBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	// A location is a pair. Half of one would move the pin along one axis only.
	if (body.Lat == nil) != (body.Lng == nil) {
		httpx.WriteInvalidField(w, r, "lat", "and lng must be sent together")
		return
	}

	patch := Patch{
		Label:    trimmedRequired(body.Label),
		Line1:    trimmedRequired(body.Line1),
		Line2:    httpx.Nullable[string]{Set: body.Line2.Set, Value: trimmed(body.Line2.Value)},
		Landmark: httpx.Nullable[string]{Set: body.Landmark.Set, Value: trimmed(body.Landmark.Value)},
		City:     trimmedRequired(body.City),
		Pincode:  body.Pincode,
		Default:  body.IsDefault,
	}
	if body.Lat != nil {
		patch.Location = &geo.Point{Lat: *body.Lat, Lng: *body.Lng}
	}

	updated, err := h.svc.Update(r.Context(), principal.UserID, id, patch)
	if err != nil {
		h.writeError(w, r, "update address", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, NewResponse(updated))
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	id, ok := addressID(w, r)
	if !ok {
		return
	}
	if err := h.svc.Remove(r.Context(), principal.UserID, id); err != nil {
		h.writeError(w, r, "remove address", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, op string, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "no such address")
	case errors.Is(err, ErrOutsideLaunchArea):
		httpx.WriteOutsideServiceArea(w, r, geo.LaunchAreaName)
	case errors.Is(err, ErrLimitReached):
		httpx.WriteError(w, r, http.StatusConflict, "address_limit_reached",
			"an account can keep up to "+strconv.Itoa(MaxPerUser)+" addresses; remove one first")
	case errors.Is(err, ErrDefaultRequired):
		httpx.WriteInvalidField(w, r, "is_default", "cannot be turned off; make another address the default instead")
	default:
		httpx.WriteInternal(w, r, h.log, op, err)
	}
}

// addressID reads the {id} path parameter. An id that is not a UUID cannot
// name an address, so it is a 404 rather than a validation error.
func addressID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, r, http.StatusNotFound, "not_found", "no such address")
		return uuid.Nil, false
	}
	return id, true
}

// trimmed tidies an optional line: surrounding space goes, and a line that is
// then empty is stored as absent.
func trimmed(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}

// trimmedRequired tidies a line that must have content when present, which the
// notblank rule has already checked.
func trimmedRequired(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	return &t
}
