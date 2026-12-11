package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.uber.org/zap"

	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/redis"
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

func TestRouterProbes(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("down") }

	t.Run("GET /healthz", func(t *testing.T) {
		// Liveness must not depend on Postgres or Redis.
		h := newRouter(zap.NewNop(), map[string]httpx.Check{"postgres": down, "redis": down})
		rec, body := get(t, h, http.MethodGet, "/healthz")
		if rec.Code != http.StatusOK || body["status"] != "ok" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("GET /readyz when dependencies are up", func(t *testing.T) {
		h := newRouter(zap.NewNop(), map[string]httpx.Check{"postgres": ok, "redis": ok})
		rec, body := get(t, h, http.MethodGet, "/readyz")
		if rec.Code != http.StatusOK || body["status"] != "ready" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("GET /readyz when a dependency is down", func(t *testing.T) {
		h := newRouter(zap.NewNop(), map[string]httpx.Check{"postgres": ok, "redis": down})
		rec, body := get(t, h, http.MethodGet, "/readyz")
		if rec.Code != http.StatusServiceUnavailable || body["status"] != "unavailable" {
			t.Fatalf("got %d %v", rec.Code, body)
		}
	})

	t.Run("unknown paths and methods use the error envelope", func(t *testing.T) {
		h := newRouter(zap.NewNop(), nil)
		if rec, body := get(t, h, http.MethodGet, "/v1/nothing-here"); rec.Code != http.StatusNotFound || body["error"] == nil {
			t.Fatalf("got %d %v", rec.Code, body)
		}
		if rec, body := get(t, h, http.MethodPost, "/healthz"); rec.Code != http.StatusMethodNotAllowed || body["error"] == nil {
			t.Fatalf("got %d %v", rec.Code, body)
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

	h := newRouter(zap.NewNop(), map[string]httpx.Check{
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

func TestRunRejectsUnknownCommand(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("REDIS_URL", "redis://unused")
	t.Setenv("MAACH_ENV", "")
	t.Setenv("LOG_LEVEL", "")
	if err := run([]string{"frobnicate"}); err == nil {
		t.Fatal("expected an error for an unknown command")
	}
}

func TestRunRejectsBadLogLevel(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://unused")
	t.Setenv("REDIS_URL", "redis://unused")
	t.Setenv("MAACH_ENV", "")
	t.Setenv("LOG_LEVEL", "chatty")
	if err := run(nil); err == nil {
		t.Fatal("expected an error for an invalid LOG_LEVEL")
	}
}
