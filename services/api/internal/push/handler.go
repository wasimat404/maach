package push

import (
	"errors"
	"net/http"

	"go.uber.org/zap"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/platform/httpx"
)

// Handler serves the push endpoints.
type Handler struct {
	subs *Subscriptions
	log  *zap.Logger
}

// NewHandler returns a Handler.
func NewHandler(subs *Subscriptions, log *zap.Logger) *Handler {
	return &Handler{subs: subs, log: log}
}

// KeyResponse carries the key a browser subscribes with.
type KeyResponse struct {
	PublicKey string `json:"public_key"`
}

// Key answers GET /v1/push/key. It is public: the key is not a secret, and a
// browser needs it before anyone has signed in to decide whether to offer
// notifications at all.
func (h *Handler) Key(w http.ResponseWriter, _ *http.Request) {
	// The key changes only if the installation's identity does.
	w.Header().Set("Cache-Control", "public, max-age=3600")
	httpx.WriteJSON(w, http.StatusOK, KeyResponse{PublicKey: h.subs.PublicKey()})
}

// subscribeBody is PushSubscription.toJSON() without expirationTime.
type subscribeBody struct {
	Endpoint string `json:"endpoint" validate:"required,max=2048"`
	Keys     struct {
		P256dh string `json:"p256dh" validate:"required,max=200"`
		Auth   string `json:"auth" validate:"required,max=100"`
	} `json:"keys" validate:"required"`
}

// Subscribe answers POST /v1/me/push-subscriptions.
func (h *Handler) Subscribe(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	var body subscribeBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	sub := Subscription{Endpoint: body.Endpoint, P256dh: body.Keys.P256dh, Auth: body.Keys.Auth}
	switch err := h.subs.Add(r.Context(), principal.UserID, sub, r.UserAgent()); {
	case errors.Is(err, ErrEndpointNotAllowed):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "push_endpoint_not_allowed", "this browser's push service is not supported")
	case errors.Is(err, ErrInvalidKeys):
		httpx.WriteError(w, r, http.StatusUnprocessableEntity, "push_keys_invalid", "the subscription's keys are not valid")
	case err != nil:
		httpx.WriteInternal(w, r, h.log, "subscribe to push", err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

type unsubscribeBody struct {
	Endpoint string `json:"endpoint" validate:"required,max=2048"`
}

// Unsubscribe answers DELETE /v1/me/push-subscriptions.
//
// The endpoint comes in the body, not the query string. Whoever knows a
// subscription's endpoint can try to send to it, which is why it is never
// logged here; a URL, though, is written down by every proxy and load
// balancer it passes through.
func (h *Handler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFrom(r.Context())
	var body unsubscribeBody
	if !httpx.Bind(w, r, &body) {
		return
	}
	if err := h.subs.Remove(r.Context(), principal.UserID, body.Endpoint); err != nil {
		httpx.WriteInternal(w, r, h.log, "unsubscribe from push", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
