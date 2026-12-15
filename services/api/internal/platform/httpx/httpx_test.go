package httpx_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"maach/services/api/internal/platform/httpx"
)

func observedLogger() (*zap.Logger, *observer.ObservedLogs) {
	core, logs := observer.New(zapcore.DebugLevel)
	return zap.New(core), logs
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q, want application/json; charset=utf-8", ct)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, rec.Body.String())
	}
	return v
}

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	httpx.Healthz(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := decode[httpx.HealthResponse](t, rec)
	if body.Status != "ok" || body.Checks != nil {
		t.Fatalf("body = %+v, want status ok with no checks", body)
	}
}

func TestReadyz(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("dial tcp 10.0.0.5:5432: connection refused") }

	t.Run("ready when every check passes", func(t *testing.T) {
		log, logs := observedLogger()
		rec := httptest.NewRecorder()
		httpx.Readyz(log, map[string]httpx.Check{"postgres": ok, "redis": ok}).
			ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := decode[httpx.HealthResponse](t, rec)
		if body.Status != "ready" || body.Checks["postgres"] != "ok" || body.Checks["redis"] != "ok" {
			t.Fatalf("body = %+v", body)
		}
		if logs.Len() != 0 {
			t.Errorf("unexpected log entries: %v", logs.All())
		}
	})

	t.Run("503 names the failed dependency without leaking the error", func(t *testing.T) {
		log, logs := observedLogger()
		rec := httptest.NewRecorder()
		httpx.Readyz(log, map[string]httpx.Check{"postgres": down, "redis": ok}).
			ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
		body := decode[httpx.HealthResponse](t, rec)
		if body.Status != "unavailable" || body.Checks["postgres"] != "unavailable" || body.Checks["redis"] != "ok" {
			t.Fatalf("body = %+v", body)
		}
		if strings.Contains(rec.Body.String(), "10.0.0.5") {
			t.Errorf("response leaks the underlying error: %s", rec.Body.String())
		}
		entries := logs.FilterMessage("readiness check failed").All()
		if len(entries) != 1 || entries[0].ContextMap()["check"] != "postgres" {
			t.Fatalf("want one log entry for postgres, got %v", logs.All())
		}
	})

	t.Run("checks see the request's cancellation", func(t *testing.T) {
		log, _ := observedLogger()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		waits := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }

		rec := httptest.NewRecorder()
		httpx.Readyz(log, map[string]httpx.Check{"postgres": waits}).
			ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil).WithContext(ctx))

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
	})
}

func TestRequestID(t *testing.T) {
	var seen string
	h := httpx.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = httpx.RequestIDFrom(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))
	generated := regexp.MustCompile(`^[0-9a-f]{32}$`)

	tests := []struct {
		name    string
		inbound string
		keep    bool
	}{
		{"generated when absent", "", false},
		{"kept when well formed", "req-7f3a9c2e41", true},
		{"replaced when too short", "abc", false},
		{"replaced when it contains log-breaking characters", "abcdefgh\tinjected=true", false},
		{"replaced when too long", strings.Repeat("a", 65), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.inbound != "" {
				req.Header.Set(httpx.RequestIDHeader, tt.inbound)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			got := rec.Header().Get(httpx.RequestIDHeader)
			if got != seen {
				t.Fatalf("response header %q differs from context value %q", got, seen)
			}
			if tt.keep && got != tt.inbound {
				t.Fatalf("id = %q, want inbound %q", got, tt.inbound)
			}
			if !tt.keep && !generated.MatchString(got) {
				t.Fatalf("id = %q, want a generated 32-hex id", got)
			}
		})
	}

	if got := httpx.RequestIDFrom(context.Background()); got != "" {
		t.Errorf("RequestIDFrom outside a request = %q, want empty", got)
	}
}

func newTestRouter(log *zap.Logger) *chi.Mux {
	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.AccessLog(log), httpx.Recover(log))
	r.NotFound(httpx.NotFound)
	r.MethodNotAllowed(httpx.MethodNotAllowed)
	return r
}

func TestAccessLogRecordsRoutePatternNotURL(t *testing.T) {
	log, logs := observedLogger()
	r := newTestRouter(log)
	r.Get("/things/{id}", func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusCreated, map[string]string{"ok": "yes"})
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/things/9830012345?phone=%2B919830012345", nil))

	entries := logs.FilterMessage("http request").All()
	if len(entries) != 1 {
		t.Fatalf("want 1 access log entry, got %d", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["route"] != "/things/{id}" || fields["method"] != "GET" || fields["status"] != int64(http.StatusCreated) {
		t.Fatalf("fields = %v", fields)
	}
	if fields["request_id"] != rec.Header().Get(httpx.RequestIDHeader) || fields["request_id"] == "" {
		t.Fatalf("request_id %v does not match response header %q", fields["request_id"], rec.Header().Get(httpx.RequestIDHeader))
	}
	if fields["bytes"] == int64(0) {
		t.Errorf("bytes should count the response body")
	}
	for k, v := range fields {
		if s, ok := v.(string); ok && strings.Contains(s, "9830012345") {
			t.Errorf("field %s leaks a path or query value: %q", k, s)
		}
	}
}

func TestAccessLogLevels(t *testing.T) {
	log, logs := observedLogger()
	r := newTestRouter(log)
	r.Get("/healthz", httpx.Healthz)
	r.Get("/boom", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, r, http.StatusBadGateway, "upstream", "upstream failed")
	})

	for _, path := range []string{"/healthz", "/boom", "/missing"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}

	want := map[string]zapcore.Level{
		"/healthz":  zapcore.DebugLevel, // probes fire every few seconds; keep them out of info logs
		"/boom":     zapcore.ErrorLevel,
		"unmatched": zapcore.InfoLevel,
	}
	entries := logs.FilterMessage("http request").All()
	if len(entries) != len(want) {
		t.Fatalf("want %d entries, got %d", len(want), len(entries))
	}
	for _, e := range entries {
		route, _ := e.ContextMap()["route"].(string)
		if lvl, ok := want[route]; !ok || e.Level != lvl {
			t.Errorf("route %q logged at %s, want %s", route, e.Level, lvl)
		}
	}
}

func TestRecoverReturnsEnvelopeAndLogs(t *testing.T) {
	log, logs := observedLogger()
	r := newTestRouter(log)
	r.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("secret internal detail") })

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	body := decode[httpx.ErrorBody](t, rec)
	if body.Error.Code != "internal" || body.Error.RequestID != rec.Header().Get(httpx.RequestIDHeader) {
		t.Fatalf("body = %+v", body)
	}
	if strings.Contains(rec.Body.String(), "secret internal detail") {
		t.Errorf("panic value leaked to the client: %s", rec.Body.String())
	}
	if n := logs.FilterMessage("handler panic").Len(); n != 1 {
		t.Fatalf("want 1 panic log entry, got %d", n)
	}
	// The access log still records the request, as a 500.
	access := logs.FilterMessage("http request").All()
	if len(access) != 1 || access[0].ContextMap()["status"] != int64(http.StatusInternalServerError) {
		t.Fatalf("access log after panic = %v", access)
	}
}

func TestRecoverPassesThroughAbortHandler(t *testing.T) {
	log, logs := observedLogger()
	h := httpx.Recover(log)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	defer func() {
		rec := recover()
		if err, ok := rec.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
			t.Fatalf("recovered %v, want http.ErrAbortHandler to propagate to net/http", rec)
		}
		if logs.Len() != 0 {
			t.Errorf("an aborted response should not be logged as a panic: %v", logs.All())
		}
	}()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}

func TestFallbackHandlers(t *testing.T) {
	log, _ := observedLogger()
	r := newTestRouter(log)
	r.Get("/only-get", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	tests := []struct {
		method, path string
		status       int
		code         string
	}{
		{http.MethodGet, "/nope", http.StatusNotFound, "not_found"},
		{http.MethodPost, "/only-get", http.StatusMethodNotAllowed, "method_not_allowed"},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
		if rec.Code != tt.status {
			t.Errorf("%s %s: status = %d, want %d", tt.method, tt.path, rec.Code, tt.status)
		}
		body := decode[httpx.ErrorBody](t, rec)
		if body.Error.Code != tt.code || body.Error.Message == "" || body.Error.RequestID == "" {
			t.Errorf("%s %s: body = %+v", tt.method, tt.path, body)
		}
	}
}
