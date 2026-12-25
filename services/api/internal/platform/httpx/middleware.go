package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"runtime/debug"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
)

// RequestIDHeader is read from the incoming request and always set on the response.
const RequestIDHeader = "X-Request-Id"

type requestIDKey struct{}

// inboundRequestID accepts ids minted by our own edge (load balancer, web app).
// Anything else is replaced so that a caller cannot inject arbitrary text into logs.
var inboundRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

// RequestID attaches a request id to the context and the response.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(RequestIDHeader)
		if !inboundRequestID.MatchString(id) {
			id = newRequestID()
		}
		w.Header().Set(RequestIDHeader, id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey{}, id)))
	})
}

// RequestIDFrom returns the request id stored by RequestID, or "" outside a request.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func newRequestID() string {
	var b [16]byte
	// crypto/rand.Read does not fail on supported platforms (it aborts the process instead).
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type logFieldsKey struct{}

// logFields collects fields that inner middleware (authentication, vendor
// loading) attach to the request's access log line.
type logFields struct {
	mu     sync.Mutex
	fields []zap.Field
}

// AddLogField attaches an id to the current request's access log line, for
// example user_id once the caller is authenticated. Ids only: no PII.
func AddLogField(ctx context.Context, key, value string) {
	lf, ok := ctx.Value(logFieldsKey{}).(*logFields)
	if !ok {
		return
	}
	lf.mu.Lock()
	defer lf.mu.Unlock()
	lf.fields = append(lf.fields, zap.String(key, value))
}

// AccessLog writes one structured line per request. It logs the matched route
// pattern rather than the raw URL so that path and query values (phone numbers,
// coordinates) never reach the logs.
func AccessLog(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
			extra := &logFields{}
			r = r.WithContext(context.WithValue(r.Context(), logFieldsKey{}, extra))

			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			route := chi.RouteContext(r.Context()).RoutePattern()
			if route == "" {
				route = "unmatched"
			}
			fields := []zap.Field{
				zap.String("request_id", RequestIDFrom(r.Context())),
				zap.String("method", r.Method),
				zap.String("route", route),
				zap.Int("status", status),
				zap.Int("bytes", ww.BytesWritten()),
				zap.Duration("duration", time.Since(start)),
			}
			extra.mu.Lock()
			fields = append(fields, extra.fields...)
			extra.mu.Unlock()
			switch {
			case status >= 500:
				log.Error("http request", fields...)
			case route == "/healthz" || route == "/readyz":
				log.Debug("http request", fields...)
			default:
				log.Info("http request", fields...)
			}
		})
	}
}

// SecureHeaders sets the response headers every answer from the API carries.
//
//   - nosniff: a browser must take a response for the type we say it is.
//   - no-store, unless the handler says otherwise: most of what the API
//     returns is one person's own data and must not be kept by a shared cache
//     or shown by the back button after they sign out. The public catalogue
//     endpoints set their own Cache-Control and so replace it.
//   - the content policy and frame options make any response that a browser
//     is somehow brought to render as a page inert, and unframeable.
//   - HSTS, when hsts is set, which is wherever the API is served over HTTPS.
//
// Deadline gives every request at most d to be answered in. When the time is
// up the request's context ends, whatever the handler is waiting on (a
// database connection, a lock, another service) gives up, and the client is
// told the service is busy (see WriteInternal) while it is still listening.
//
// Without it the only bounds were the database's own statement timeout, which
// does nothing for a request still queueing for a connection, and the
// client's patience. A slow dependency then filled the process with requests
// that nobody was waiting for any more.
//
// A live stream is open for minutes by design and has bounds of its own; a
// request that asks for one (Accept: text/event-stream) is left alone.
func Deadline(d time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Accept") == "text/event-stream" {
				next.ServeHTTP(w, r)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Shed turns requests away, at once, while atOnce others are already being
// answered: 503 "busy" with Retry-After, the same answer as a request that
// ran out of time, given before any time has been spent on it.
//
// A server with no such limit does not slow down gracefully when more arrives
// than it can answer. Every request is accepted, every one of them takes a
// share of the processor, and each takes longer the more there are, until
// all of them are slower than anyone will wait: measured on two processors,
// a thousand requests a second were answered in about a second, and twice
// that many were answered at a few hundred a second in twenty or thirty.
// Refusing the excess straight away keeps the ones accepted quick, and the
// ones refused can be sent again in a moment by an app that already knows
// how; that is also what lets an autoscaler add capacity before anything
// has gone wrong.
//
// A live stream holds its place for minutes doing nothing; counting it
// would let a few thousand idle streams shut out everything else. Streams
// have their own limit (orders.Hub) and are not counted here.
func Shed(atOnce int) func(http.Handler) http.Handler {
	places := make(chan struct{}, atOnce)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Accept") == "text/event-stream" {
				next.ServeHTTP(w, r)
				return
			}
			select {
			case places <- struct{}{}:
				defer func() { <-places }()
				next.ServeHTTP(w, r)
			default:
				w.Header().Set("Retry-After", strconv.Itoa(busyRetryAfterSeconds))
				WriteError(w, r, http.StatusServiceUnavailable, "busy", "the service is busy; try again in a moment")
			}
		})
	}
}

func SecureHeaders(hsts bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Cache-Control", "no-store")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// Recover turns a handler panic into a logged 500 with the standard envelope.
func Recover(log *zap.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				// net/http's own sentinel for "abort this response quietly"; pass it through.
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(rec)
				}
				log.Error("handler panic",
					zap.String("request_id", RequestIDFrom(r.Context())),
					zap.Any("panic", rec),
					zap.ByteString("stack", debug.Stack()),
				)
				WriteError(w, r, http.StatusInternalServerError, "internal", "internal server error")
			}()
			next.ServeHTTP(w, r)
		})
	}
}
