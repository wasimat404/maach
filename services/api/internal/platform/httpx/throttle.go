package httpx

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"

	"go.uber.org/zap"
)

// AllowFunc counts one request against key and reports whether it may go
// ahead. When it may not, retryAfter is how long until it could.
type AllowFunc func(ctx context.Context, key string) (allowed bool, retryAfter time.Duration, err error)

// Throttle refuses requests from a client that has used up its allowance,
// with 429 and a Retry-After header. who names the client a request is counted
// against: ByAddress for the public endpoints, the signed-in user for the rest.
//
// It is a ceiling on one runaway client, such as a script in a loop, and is
// meant to be set far above what a person does. By address it cannot be tight:
// in India a mobile carrier puts hundreds of subscribers behind one public
// address, and they must not be made to share one person's allowance.
//
// If the limiter itself fails, the request is let through: turning a Redis
// hiccup into an outage would be the worse failure. Where a limit is what
// stands between an attacker and something of value, as with sign-in codes,
// the code that owns it counts for itself and refuses when it cannot.
func Throttle(name string, allow AllowFunc, who func(*http.Request) string, log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, retryAfter, err := allow(r.Context(), name+":"+who(r))
			if err != nil {
				log.Warn("throttle check failed, letting the request through",
					zap.String("request_id", RequestIDFrom(r.Context())), zap.Error(err))
			} else if !allowed {
				w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
				WriteError(w, r, http.StatusTooManyRequests, "rate_limited", "too many requests; slow down and try again shortly")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ByAddress counts a request against the address it came from, as seen
// through trustedHops reverse proxies of ours.
func ByAddress(trustedHops int) func(*http.Request) string {
	return func(r *http.Request) string { return RateKey(ClientIP(r, trustedHops)) }
}
