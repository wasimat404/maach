package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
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
	"maach/services/api/internal/saved"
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
func probeRouter(checks httpx.Readiness) http.Handler {
	return newRouter(probeDeps(checks))
}

// probeDeps is a router's worth of handlers with nothing behind them, for
// tests of the routing itself.
func probeDeps(checks httpx.Readiness) routerDeps {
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
		saved:        saved.NewHandler(nil, zap.NewNop()),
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
		h := probeRouter(httpx.Readiness{Needs: map[string]httpx.Check{"postgres": down}, Uses: map[string]httpx.Check{"redis": down}})
		rec, body := get(t, h, http.MethodGet, "/healthz")
		if rec.Code != http.StatusOK || body["status"] != "ok" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("GET /readyz when dependencies are up", func(t *testing.T) {
		h := probeRouter(httpx.Readiness{Needs: map[string]httpx.Check{"postgres": ok}, Uses: map[string]httpx.Check{"redis": ok}})
		rec, body := get(t, h, http.MethodGet, "/readyz")
		if rec.Code != http.StatusOK || body["status"] != "ready" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("GET /readyz when Postgres is down", func(t *testing.T) {
		h := probeRouter(httpx.Readiness{Needs: map[string]httpx.Check{"postgres": down}, Uses: map[string]httpx.Check{"redis": ok}})
		rec, body := get(t, h, http.MethodGet, "/readyz")
		if rec.Code != http.StatusServiceUnavailable || body["status"] != "unavailable" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	// Without Redis the API is worse off and still serves. Saying "not ready"
	// would have every pod taken out of service at the same moment, for want
	// of something each of them can do without.
	t.Run("GET /readyz when Redis is down", func(t *testing.T) {
		h := probeRouter(httpx.Readiness{Needs: map[string]httpx.Check{"postgres": ok}, Uses: map[string]httpx.Check{"redis": down}})
		rec, body := get(t, h, http.MethodGet, "/readyz")
		checks, _ := body["checks"].(map[string]any)
		if rec.Code != http.StatusOK || body["status"] != "degraded" || checks["redis"] != "unavailable" || checks["postgres"] != "ok" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("unknown paths and methods use the error envelope", func(t *testing.T) {
		h := probeRouter(httpx.Readiness{})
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

// The web app is on another origin, so a browser asks permission before any
// call that is not a plain GET. A route whose method the CORS policy leaves
// out answers every handler test and still cannot be reached from a browser,
// which is how saving a fish (the first PUT) was broken once. This asks that
// permission for every route the API serves.
func TestTheWebAppMayCallEveryRoute(t *testing.T) {
	h := newApp(t).h
	routes, ok := h.(chi.Routes)
	if !ok {
		t.Fatalf("the router is a %T, which cannot be walked", h)
	}
	param := regexp.MustCompile(`\{[^}]+\}`)
	asked := 0
	err := chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/v1/") {
			return nil
		}
		path := strings.TrimSuffix(param.ReplaceAllString(route, "x"), "/")
		req := httptest.NewRequest(http.MethodOptions, path, nil)
		req.Header.Set("Origin", testOrigin)
		req.Header.Set("Access-Control-Request-Method", method)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
			t.Errorf("%s %s: a browser on the web origin is refused the call", method, route)
		}
		asked++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Guards the test itself: a walk that finds nothing would pass.
	if asked < 40 {
		t.Fatalf("only %d routes were found under /v1", asked)
	}
}

// Handoff section 8: CORS is locked to the web origin.
func TestCORSIsLockedToTheWebOrigin(t *testing.T) {
	h := probeRouter(httpx.Readiness{})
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

	h := probeRouter(httpx.Readiness{
		Needs: map[string]httpx.Check{"postgres": pool.Ping},
		Uses:  map[string]httpx.Check{"redis": func(ctx context.Context) error { return rdb.Ping(ctx).Err() }},
	})

	rec, body := get(t, h, http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("ready: got %d %v", rec.Code, body)
	}

	// Losing Postgres flips readiness without affecting the Redis check, once
	// the answer just given is too old to be given again.
	pool.Close()
	time.Sleep(1100 * time.Millisecond)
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
	for _, key := range []string{"LOG_LEVEL", "REDIS_URL", "WEB_ORIGIN", "AUTH_SECRET", "SMS_PROVIDER", "TRUSTED_PROXY_HOPS"} {
		t.Setenv(key, "")
	}
	t.Setenv("MAACH_ENV", config.EnvDevelopment)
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

// Each ceiling on request rates covers its own routes and no others. The
// probes are under none: an orchestrator that is told to slow down takes the
// pod out of service.
func TestThrottlesCoverTheirRoutes(t *testing.T) {
	var (
		mu   sync.Mutex
		seen []string
	)
	recording := func(name string) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				seen = append(seen, name+" "+r.Method+" "+r.URL.Path)
				mu.Unlock()
				next.ServeHTTP(w, r)
			})
		}
	}
	a := newApp(t, func(d *routerDeps) {
		d.throttles = throttles{
			browse: recording("browse"), signIn: recording("signIn"),
			account: recording("account"), ordering: recording("ordering"),
		}
	})
	customer := a.signIn(dbtest.RandomPhone(t), "customer")
	vendor := a.signIn(dbtest.RandomPhone(t), "vendor")
	admin := a.adminToken()
	seen = nil

	a.call(http.MethodGet, "/healthz", "", nil)
	a.call(http.MethodGet, "/readyz", "", nil)
	a.call(http.MethodPost, "/v1/auth/refresh", "", nil)
	a.call(http.MethodPost, "/v1/auth/logout", "", nil)
	a.call(http.MethodGet, "/v1/fish", "", nil)
	a.call(http.MethodGet, "/v1/search", "", nil)
	a.call(http.MethodGet, "/v1/me/addresses", customer, nil)
	a.call(http.MethodPost, "/v1/cart/price", customer, map[string]any{})
	a.call(http.MethodGet, "/v1/orders", customer, nil)
	a.call(http.MethodPost, "/v1/orders", customer, map[string]any{})
	a.call(http.MethodGet, "/v1/vendor/profile", vendor, nil)
	a.call(http.MethodGet, "/v1/admin/vendors", admin, nil)
	// A request nobody is signed in for is refused before it is counted
	// against anybody.
	a.call(http.MethodGet, "/v1/me/addresses", "", nil)

	want := []string{
		"signIn POST /v1/auth/refresh",
		"signIn POST /v1/auth/logout",
		"browse GET /v1/fish",
		"browse GET /v1/search",
		"account GET /v1/me/addresses",
		"account POST /v1/cart/price",
		"account GET /v1/orders",
		"account POST /v1/orders",
		"ordering POST /v1/orders",
		"account GET /v1/vendor/profile",
		"account GET /v1/admin/vendors",
	}
	if !slices.Equal(seen, want) {
		t.Fatalf("throttled:\n  %s\nwant:\n  %s", strings.Join(seen, "\n  "), strings.Join(want, "\n  "))
	}
}

// The ceilings count a signed-in caller by account, so that two people
// behind one address do not share an allowance and one person cannot escape
// theirs by changing address.
func TestAccountThrottleCountsPerAccount(t *testing.T) {
	var keys []string
	a := newApp(t, func(d *routerDeps) {
		d.throttles.account = httpx.Throttle("account", func(_ context.Context, key string) (bool, time.Duration, error) {
			keys = append(keys, key)
			return len(keys) <= 2, time.Minute, nil
		}, auth.ByUser, zap.NewNop())
	})
	first := a.signIn(dbtest.RandomPhone(t), "customer")
	second := a.signIn(dbtest.RandomPhone(t), "customer")

	a.call(http.MethodGet, "/v1/me/addresses", first, nil)
	a.call(http.MethodGet, "/v1/me/addresses", second, nil)
	if len(keys) != 2 || keys[0] == keys[1] || !strings.HasPrefix(keys[0], "account:") {
		t.Fatalf("counted against %v, want one key per account", keys)
	}
	res := a.call(http.MethodGet, "/v1/me/addresses", first, nil)
	if res.status != http.StatusTooManyRequests || res.errorBody(t).Code != "rate_limited" || res.header.Get("Retry-After") != "60" {
		t.Fatalf("over the ceiling: %d %s", res.status, res.raw)
	}
}

// Every answer carries the headers that keep a browser from misusing it.
func TestResponsesCarrySecurityHeaders(t *testing.T) {
	a := newApp(t)
	token := a.signIn(dbtest.RandomPhone(t), "customer")

	private := a.call(http.MethodGet, "/v1/me/addresses", token, nil)
	if private.status != http.StatusOK {
		t.Fatalf("addresses: %d %s", private.status, private.raw)
	}
	if got := private.header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("a person's own data: Cache-Control = %q, want no-store", got)
	}
	public := a.call(http.MethodGet, "/v1/fish", "", nil)
	if got := public.header.Get("Cache-Control"); !strings.HasPrefix(got, "public") {
		t.Errorf("the public catalogue: Cache-Control = %q, want it cacheable", got)
	}
	for name, res := range map[string]result{"private": private, "public": public, "an error": a.call(http.MethodGet, "/v1/nowhere", "", nil)} {
		if got := res.header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q", name, got)
		}
		if got := res.header.Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: X-Frame-Options = %q", name, got)
		}
	}
}

// Text that Postgres cannot hold is the caller's mistake, on every endpoint
// that takes a query string, and never reaches a query.
func TestUnstorableQueryTextIsABadRequest(t *testing.T) {
	a := newApp(t)
	token := a.signIn(dbtest.RandomPhone(t), "customer")
	for _, path := range []string{
		"/v1/fish?q=ro%00hu", "/v1/search?lat=22.5&lng=88.3&q=%ff%fe", "/v1/vendors/x?a=%00",
	} {
		if res := a.call(http.MethodGet, path, "", nil); res.status != http.StatusBadRequest || res.errorBody(t).Code != "invalid_query" {
			t.Errorf("%s: %d %s", path, res.status, res.raw)
		}
	}
	if res := a.call(http.MethodGet, "/v1/orders?q=%00", token, nil); res.status != http.StatusBadRequest {
		t.Errorf("order search: %d %s", res.status, res.raw)
	}
	if errs := a.logs.FilterLevelExact(zap.ErrorLevel).Len(); errs != 0 {
		t.Errorf("%d errors were logged for what were bad requests", errs)
	}
}
