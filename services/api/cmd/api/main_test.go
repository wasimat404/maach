package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"maach/services/api/internal/addresses"
	"maach/services/api/internal/admin"
	"maach/services/api/internal/auth"
	"maach/services/api/internal/catalog"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/redis"
	"maach/services/api/internal/storefront"
	"maach/services/api/internal/vendors"
)

func get(t *testing.T, h http.Handler, method, path string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s %s: response is not JSON: %v\n%s", method, path, err, rec.Body.String())
	}
	if rec.Header().Get(httpx.RequestIDHeader) == "" {
		t.Errorf("%s %s: no %s response header", method, path, httpx.RequestIDHeader)
	}
	return rec, body
}

// probeRouter builds the router with stub readiness checks. The auth handler has
// no service behind it, which is fine for tests that never reach /v1/auth.
func probeRouter(checks map[string]httpx.Check) http.Handler {
	return newRouter(probeDeps(checks))
}

// probeDeps is a router's worth of handlers with nothing behind them, for
// tests of the routing itself.
func probeDeps(checks map[string]httpx.Check) routerDeps {
	tokens := auth.NewTokens(auth.DeriveKey(testSecret, "access-token"), auth.AccessTTL)
	return routerDeps{
		log:          zap.NewNop(),
		readiness:    checks,
		webOrigin:    testOrigin,
		tokens:       tokens,
		auth:         auth.NewHandler(nil, zap.NewNop(), false, 0),
		vendors:      vendors.NewHandler(nil, nil, zap.NewNop()),
		addresses:    addresses.NewHandler(nil, zap.NewNop()),
		catalog:      catalog.NewHandler(nil, zap.NewNop()),
		catalogAdmin: catalog.NewHandler(nil, zap.NewNop()),
		storefront:   storefront.NewHandler(nil, zap.NewNop(), time.Now),
		inventory:    inventory.NewHandler(nil, zap.NewNop()),
		admin:        admin.NewHandler(nil, nil, func(context.Context, string) {}, zap.NewNop()),
	}
}

const (
	testOrigin = "https://app.maach.test"
	testSecret = "test-secret-test-secret-test-secret-0123"
)

func TestRouterProbes(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("down") }

	t.Run("GET /healthz", func(t *testing.T) {
		// Liveness must not depend on Postgres or Redis.
		h := probeRouter(map[string]httpx.Check{"postgres": down, "redis": down})
		rec, body := get(t, h, http.MethodGet, "/healthz")
		if rec.Code != http.StatusOK || body["status"] != "ok" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("GET /readyz when dependencies are up", func(t *testing.T) {
		h := probeRouter(map[string]httpx.Check{"postgres": ok, "redis": ok})
		rec, body := get(t, h, http.MethodGet, "/readyz")
		if rec.Code != http.StatusOK || body["status"] != "ready" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("GET /readyz when a dependency is down", func(t *testing.T) {
		h := probeRouter(map[string]httpx.Check{"postgres": ok, "redis": down})
		rec, body := get(t, h, http.MethodGet, "/readyz")
		if rec.Code != http.StatusServiceUnavailable || body["status"] != "unavailable" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("unknown paths and methods use the error envelope", func(t *testing.T) {
		h := probeRouter(nil)
		if rec, body := get(t, h, http.MethodGet, "/v1/nothing-here"); rec.Code != http.StatusNotFound || body["error"] == nil {
			t.Fatalf("got %d %v", rec.Code, body)
		}
		if rec, body := get(t, h, http.MethodPost, "/healthz"); rec.Code != http.StatusMethodNotAllowed || body["error"] == nil {
			t.Fatalf("got %d %v", rec.Code, body)
		}
		if rec, body := get(t, h, http.MethodGet, "/v1/auth/otp/request"); rec.Code != http.StatusMethodNotAllowed || body["error"] == nil {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})
}

// Handoff section 8: CORS is locked to the web origin.
func TestCORSIsLockedToTheWebOrigin(t *testing.T) {
	h := probeRouter(nil)
	preflight := func(origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodOptions, "/v1/auth/otp/request", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		req.Header.Set("Access-Control-Request-Headers", "content-type, authorization, idempotency-key")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	t.Run("the web origin may call with credentials", func(t *testing.T) {
		rec := preflight(testOrigin)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
			t.Fatalf("Access-Control-Allow-Origin = %q, want %q", got, testOrigin)
		}
		if rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
			t.Error("credentials are not allowed; the refresh cookie would never be sent")
		}
		if rec.Header().Get("Access-Control-Allow-Headers") == "" {
			t.Error("requested headers were not allowed")
		}
	})

	for _, origin := range []string{"https://evil.example", "https://app.maach.test.evil.example", "http://app.maach.test", "null"} {
		t.Run("other origin "+origin+" gets no CORS grant", func(t *testing.T) {
			rec := preflight(origin)
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Fatalf("Access-Control-Allow-Origin = %q for a foreign origin", got)
			}
		})
	}

	t.Run("probes carry no CORS headers", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("Origin", testOrigin)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("/healthz returned Access-Control-Allow-Origin %q", got)
		}
	})
}

// The same wiring serve() uses, against the real Postgres and Redis.
func TestReadyzAgainstRealDependencies(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := db.Open(ctx, dbtest.NewDatabase(t))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer pool.Close()
	rdb, err := redis.Open(ctx, dbtest.RedisURL(t))
	if err != nil {
		t.Fatalf("redis.Open: %v", err)
	}
	defer func() { _ = rdb.Close() }()

	h := probeRouter(map[string]httpx.Check{
		"postgres": pool.Ping,
		"redis":    func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
	})

	rec, body := get(t, h, http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("ready: got %d %v", rec.Code, body)
	}

	// Losing Postgres flips readiness without affecting the Redis check.
	pool.Close()
	rec, body = get(t, h, http.MethodGet, "/readyz")
	checks, _ := body["checks"].(map[string]any)
	if rec.Code != http.StatusServiceUnavailable || checks["postgres"] != "unavailable" || checks["redis"] != "ok" {
		t.Fatalf("after closing the pool: got %d %v", rec.Code, body)
	}
}

func TestMigrateCommand(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cfg := config.Config{DatabaseURL: dbtest.NewDatabase(t)}
	log := zap.NewNop()

	for _, cmd := range []string{"status", "up", "status", "down", "up"} {
		if err := migrate(ctx, cfg, log, []string{cmd}); err != nil {
			t.Fatalf("migrate %s: %v", cmd, err)
		}
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer pool.Close()
	var tables int
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_name IN ('users', 'sessions', 'addresses', 'vendors')`).Scan(&tables); err != nil {
		t.Fatalf("count tables: %v", err)
	}
	if tables != 4 {
		t.Fatalf("found %d of the 4 M0 tables after migrate up", tables)
	}

	for _, args := range [][]string{nil, {"sideways"}, {"up", "extra"}} {
		if err := migrate(ctx, cfg, log, args); err == nil {
			t.Errorf("migrate %v: expected a usage error", args)
		}
	}
}

func setBaseEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"MAACH_ENV", "LOG_LEVEL", "REDIS_URL", "WEB_ORIGIN", "AUTH_SECRET", "SMS_PROVIDER", "TRUSTED_PROXY_HOPS"} {
		t.Setenv(key, "")
	}
	t.Setenv("DATABASE_URL", "postgres://unused")
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	setBaseEnv(t)
	if err := run([]string{"frobnicate"}); err == nil {
		t.Fatal("expected an error for an unknown command")
	}
}

func TestRunRejectsBadLogLevel(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("LOG_LEVEL", "chatty")
	if err := run(nil); err == nil {
		t.Fatal("expected an error for an invalid LOG_LEVEL")
	}
}

// Serving needs the auth and SMS settings; refusing to start beats starting
// with an empty signing secret.
func TestServeRefusesIncompleteConfig(t *testing.T) {
	setBaseEnv(t)
	err := run(nil)
	if err == nil {
		t.Fatal("expected a configuration error")
	}
	for _, want := range []string{"REDIS_URL", "WEB_ORIGIN", "AUTH_SECRET", "MSG91_AUTH_KEY"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %s", err, want)
		}
	}
}

// The deploy-time migration job must run with nothing but DATABASE_URL.
func TestMigrateNeedsOnlyTheDatabase(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("DATABASE_URL", dbtest.NewDatabase(t))
	if err := run([]string{"migrate", "up"}); err != nil {
		t.Fatalf("migrate up with only DATABASE_URL: %v", err)
	}
}

// The per-address ceiling belongs on public browsing and nowhere else: it must
// not sit in front of sign-in, which has its own limits, or of the probes.
func TestBrowseThrottleCoversThePublicReadEndpoints(t *testing.T) {
	var throttled []string
	deps := probeDeps(nil)
	deps.browseThrottle = func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			throttled = append(throttled, r.URL.Path)
			w.WriteHeader(http.StatusTooManyRequests)
		})
	}
	h := newRouter(deps)

	paths := []string{
		"/v1/fish", "/v1/cut-types", "/v1/vendors", "/v1/vendors/some-store", "/v1/search",
		"/healthz", "/readyz", "/v1/vendor/profile", "/v1/me/addresses", "/v1/admin/vendors",
	}
	for _, path := range paths {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", strings.NewReader("{}")))

	want := []string{"/v1/fish", "/v1/cut-types", "/v1/vendors", "/v1/vendors/some-store", "/v1/search"}
	if strings.Join(throttled, " ") != strings.Join(want, " ") {
		t.Fatalf("throttled %v\nwant      %v", throttled, want)
	}
}
