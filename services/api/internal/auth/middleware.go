package auth

import (
	"context"
	"net/http"
	"strings"

	"maach/services/api/internal/platform/httpx"
)

type principalKey struct{}

// PrincipalFrom returns the authenticated caller set by Authenticate.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// Authenticate requires a valid `Authorization: Bearer <access token>` header
// and stores the caller in the request context.
func Authenticate(tokens *Tokens) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
			if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
				unauthorized(w, r, "missing bearer token")
				return
			}
			principal, err := tokens.ParseAccess(strings.TrimSpace(token))
			if err != nil {
				unauthorized(w, r, "access token is invalid or expired")
				return
			}
			httpx.AddLogField(r.Context(), "user_id", principal.UserID.String())
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, principal)))
		})
	}
}

func unauthorized(w http.ResponseWriter, r *http.Request, message string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="maach"`)
	httpx.WriteError(w, r, http.StatusUnauthorized, "unauthorized", message)
}

// RequireRole allows the request only if the authenticated caller holds one of
// roles. It must run after Authenticate.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, ok := PrincipalFrom(r.Context())
			if !ok {
				unauthorized(w, r, "missing bearer token")
				return
			}
			for _, role := range roles {
				if principal.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}
			httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "your account cannot access this resource")
		})
	}
}

// ByUser names the signed-in caller, for rate limits that count per account.
// It is for routes behind Authenticate; anywhere else every caller would be
// counted as one.
func ByUser(r *http.Request) string {
	principal, _ := PrincipalFrom(r.Context())
	return principal.UserID.String()
}
