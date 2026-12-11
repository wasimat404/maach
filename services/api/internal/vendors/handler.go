package vendors

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go.uber.org/zap"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/platform/httpx"
)

// Delivery radius a vendor may choose at registration. The database allows up
// to 50 km; the product limit is tighter because fish has to arrive fresh.
const (
	DefaultDeliveryRadiusM = 5000
	MinDeliveryRadiusM     = 500
	MaxDeliveryRadiusM     = 15000
)

// Handler exposes the vendor's own store over HTTP.
type Handler struct {
	svc *Service
	log *zap.Logger
}

// NewHandler returns the vendors HTTP handler.
func NewHandler(svc *Service, log *zap.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

type registerBody struct {
	Name            string   `json:"name" validate:"required,min=3,max=80"`
	Description     *string  `json:"description" validate:"omitempty,max=500"`
	Phone           string   `json:"phone" validate:"required,in_mobile"`
	Email           *string  `json:"email" validate:"omitempty,email,max=254"`
	Line1           string   `json:"line1" validate:"required,max=120"`
	Line2           *string  `json:"line2" validate:"omitempty,max=120"`
	City            string   `json:"city" validate:"required,max=60"`
	Pincode         string   `json:"pincode" validate:"required,pincode"`
	Lat             *float64 `json:"lat" validate:"required,min=-90,max=90"`
	Lng             *float64 `json:"lng" validate:"required,min=-180,max=180"`
	DeliveryRadiusM *int32   `json:"delivery_radius_m" validate:"omitempty,min=500,max=15000"`
}

// Register handles POST /v1/vendor/register.
func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())

	var body registerBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	reg := Registration{
		Name:            strings.TrimSpace(body.Name),
		Description:     trimPtr(body.Description),
		Phone:           body.Phone,
		Email:           lowerPtr(body.Email),
		Line1:           strings.TrimSpace(body.Line1),
		Line2:           trimPtr(body.Line2),
		City:            strings.TrimSpace(body.City),
		Pincode:         body.Pincode,
		Location:        geo.Point{Lat: *body.Lat, Lng: *body.Lng},
		DeliveryRadiusM: DefaultDeliveryRadiusM,
	}
	if body.DeliveryRadiusM != nil {
		reg.DeliveryRadiusM = *body.DeliveryRadiusM
	}

	vendor, err := h.svc.Register(r.Context(), principal.UserID, reg)
	switch {
	case errors.Is(err, ErrOutsideLaunchArea):
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, httpx.ErrorBody{Error: httpx.ErrorDetail{
			Code:      "validation_failed",
			Message:   "one or more fields are invalid",
			RequestID: httpx.RequestIDFrom(r.Context()),
			Fields:    map[string]string{"location": "is outside the area MAACH currently serves (Kolkata, Howrah, Salt Lake, New Town)"},
		}})
	case errors.Is(err, ErrAlreadyRegistered):
		httpx.WriteError(w, r, http.StatusConflict, "already_registered", "your store is already registered")
	case err != nil:
		h.internal(w, r, "register", err)
	default:
		httpx.AddLogField(r.Context(), "vendor_id", vendor.ID.String())
		httpx.WriteJSON(w, http.StatusCreated, NewResponse(vendor))
	}
}

// Profile handles GET /v1/vendor/profile. It runs behind RequireStore.
func (h *Handler) Profile(w http.ResponseWriter, r *http.Request) {
	vendor, _ := StoreFrom(r.Context())
	httpx.WriteJSON(w, http.StatusOK, NewResponse(vendor))
}

type storeKey struct{}

// StoreFrom returns the caller's store loaded by RequireStore.
func StoreFrom(ctx context.Context) (dbgen.Vendor, bool) {
	v, ok := ctx.Value(storeKey{}).(dbgen.Vendor)
	return v, ok
}

// RequireStore loads the store owned by the authenticated user, once per
// request, and makes it available through StoreFrom. Every vendor endpoint
// except registration runs behind it, which is what guarantees a vendor can only
// ever act on their own store (handoff section 8).
func (h *Handler) RequireStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", "missing bearer token")
			return
		}
		vendor, err := h.svc.ByOwner(r.Context(), principal.UserID)
		switch {
		case errors.Is(err, ErrNotRegistered):
			httpx.WriteError(w, r, http.StatusNotFound, "vendor_not_registered", "register your store first")
			return
		case err != nil:
			h.internal(w, r, "load store", err)
			return
		}
		httpx.AddLogField(r.Context(), "vendor_id", vendor.ID.String())
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), storeKey{}, vendor)))
	})
}

func (h *Handler) internal(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.log.Error("vendors handler failed",
		zap.String("request_id", httpx.RequestIDFrom(r.Context())),
		zap.String("op", op),
		zap.Error(err),
	)
	httpx.WriteError(w, r, http.StatusInternalServerError, "internal", "internal server error")
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func lowerPtr(s *string) *string {
	trimmed := trimPtr(s)
	if trimmed == nil {
		return nil
	}
	lower := strings.ToLower(*trimmed)
	return &lower
}
