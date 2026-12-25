package auth

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/platform/httpx"
)

const (
	// RefreshCookieName holds the opaque refresh token.
	RefreshCookieName = "maach_refresh"
	// refreshCookiePath limits the cookie to the endpoints that consume it.
	refreshCookiePath = "/v1/auth"
)

// Handler exposes the sign-in flows over HTTP.
type Handler struct {
	svc              *Service
	log              *zap.Logger
	secureCookies    bool
	trustedProxyHops int
}

// NewHandler returns the auth HTTP handler. secureCookies must be true wherever
// the API is served over HTTPS (everywhere except local development).
func NewHandler(svc *Service, log *zap.Logger, secureCookies bool, trustedProxyHops int) *Handler {
	return &Handler{svc: svc, log: log, secureCookies: secureCookies, trustedProxyHops: trustedProxyHops}
}

// Routes returns the router mounted at /v1/auth.
func (h *Handler) Routes() chi.Router {
	r := chi.NewRouter()
	r.Use(noStore)
	r.Post("/otp/request", h.requestOTP)
	r.Post("/otp/verify", h.verifyOTP)
	r.Post("/refresh", h.refresh)
	r.Post("/logout", h.logout)
	return r
}

// noStore keeps tokens out of browser and intermediary caches.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

type otpRequestBody struct {
	Phone string `json:"phone" validate:"required,in_mobile"`
}

type otpRequestResponse struct {
	// Challenge goes back with the code; see OTPStore.
	Challenge string `json:"challenge"`
	ExpiresIn int    `json:"expires_in"`
}

func (h *Handler) requestOTP(w http.ResponseWriter, r *http.Request) {
	var body otpRequestBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	device := ""
	if c, err := r.Cookie(DeviceCookieName); err == nil {
		device = c.Value
	}
	challenge, err := h.svc.RequestOTP(r.Context(), body.Phone, httpx.ClientIP(r, h.trustedProxyHops), device)
	var limited *RateLimitedError
	switch {
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limited.RetryAfter.Seconds()))))
		httpx.WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "too many code requests; try again later")
	case errors.Is(err, ErrDeliveryFailed):
		httpx.WriteError(w, r, http.StatusServiceUnavailable, "otp_delivery_failed", "we could not send the code; try again shortly")
	case err != nil:
		httpx.WriteInternal(w, r, h.log, "request otp", err)
	default:
		httpx.WriteJSON(w, http.StatusOK, otpRequestResponse{Challenge: challenge, ExpiresIn: int(OTPTTL.Seconds())})
	}
}

type otpVerifyBody struct {
	Phone     string `json:"phone" validate:"required,in_mobile"`
	Challenge string `json:"challenge" validate:"required,len=22"`
	Code      string `json:"code" validate:"required,len=6,numeric"`
	Role      string `json:"role" validate:"omitempty,oneof=customer vendor"`
}

// UserResponse is the public view of a user.
type UserResponse struct {
	ID     uuid.UUID `json:"id"`
	Phone  *string   `json:"phone"`
	Email  *string   `json:"email"`
	Name   *string   `json:"name"`
	Role   string    `json:"role"`
	Locale string    `json:"locale"`
}

// LoginResponse is returned by every endpoint that issues an access token.
type LoginResponse struct {
	Access    string       `json:"access"`
	TokenType string       `json:"token_type"`
	ExpiresIn int          `json:"expires_in"`
	User      UserResponse `json:"user"`
}

func (h *Handler) verifyOTP(w http.ResponseWriter, r *http.Request) {
	var body otpVerifyBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	role := body.Role
	if role == "" {
		role = RoleCustomer
	}
	login, err := h.svc.VerifyOTP(r.Context(), body.Phone, body.Challenge, body.Code, role, h.sessionMeta(r))
	switch {
	case errors.Is(err, ErrOTPInvalid):
		httpx.WriteError(w, r, http.StatusUnauthorized, "invalid_otp", "the code is incorrect or has expired")
	case errors.Is(err, ErrOTPAttemptsExceeded):
		httpx.WriteError(w, r, http.StatusUnauthorized, "otp_attempts_exceeded", "too many incorrect attempts; request a new code")
	case errors.Is(err, ErrAccountSuspended):
		httpx.WriteError(w, r, http.StatusForbidden, "account_suspended", "this account has been suspended")
	case err != nil:
		httpx.WriteInternal(w, r, h.log, "verify otp", err)
	default:
		h.writeLogin(w, r, login)
	}
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	login, err := h.svc.Refresh(r.Context(), h.refreshToken(r), h.sessionMeta(r))
	switch {
	case errors.Is(err, ErrInvalidRefreshToken):
		h.clearRefreshCookie(w)
		httpx.WriteError(w, r, http.StatusUnauthorized, "invalid_refresh_token", "sign in again")
	case errors.Is(err, ErrAccountSuspended):
		h.clearRefreshCookie(w)
		httpx.WriteError(w, r, http.StatusForbidden, "account_suspended", "this account has been suspended")
	case err != nil:
		httpx.WriteInternal(w, r, h.log, "refresh", err)
	default:
		h.writeLogin(w, r, login)
	}
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Logout(r.Context(), h.refreshToken(r)); err != nil {
		httpx.WriteInternal(w, r, h.log, "logout", err)
		return
	}
	h.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) writeLogin(w http.ResponseWriter, r *http.Request, login Login) {
	httpx.AddLogField(r.Context(), "user_id", login.User.ID.String())
	http.SetCookie(w, h.refreshCookie(login.RefreshToken, login.RefreshExpiresAt))
	if login.DeviceToken != "" {
		// Sent with the next request for a code, and with nothing else: the
		// same attributes as the refresh cookie, for the same reasons.
		device := h.refreshCookie(login.DeviceToken, login.DeviceExpiresAt) //nolint:gosec // G124: Secure follows the environment, as for the refresh cookie
		device.Name = DeviceCookieName
		http.SetCookie(w, device)
	}
	httpx.WriteJSON(w, http.StatusOK, LoginResponse{
		Access:    login.AccessToken,
		TokenType: "Bearer",
		ExpiresIn: int(login.AccessExpiresIn.Seconds()),
		User:      userResponse(login.User),
	})
}

func userResponse(u dbgen.User) UserResponse {
	return UserResponse{ID: u.ID, Phone: u.Phone, Email: u.Email, Name: u.Name, Role: u.Role, Locale: u.Locale}
}

// refreshCookie is HttpOnly (no script access) and SameSite=Strict (handoff
// section 8: this is the CSRF defence for the cookie-authenticated endpoints).
//
// Secure is on everywhere except local development, where the API is served
// over plain http and a Secure cookie would be dropped by non-localhost clients
// such as a phone on the same network.
func (h *Handler) refreshCookie(value string, expires time.Time) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: Secure follows the environment, see above
		Name:     RefreshCookieName,
		Value:    value,
		Path:     refreshCookiePath,
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.secureCookies,
		SameSite: http.SameSiteStrictMode,
	}
}

func (h *Handler) clearRefreshCookie(w http.ResponseWriter) {
	c := h.refreshCookie("", time.Unix(0, 0)) //nolint:gosec // G124: same attributes as the cookie being cleared
	c.MaxAge = -1
	http.SetCookie(w, c)
}

func (h *Handler) refreshToken(r *http.Request) string {
	c, err := r.Cookie(RefreshCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func (h *Handler) sessionMeta(r *http.Request) SessionMeta {
	return SessionMeta{UserAgent: r.UserAgent(), IP: httpx.ClientIP(r, h.trustedProxyHops)}
}
