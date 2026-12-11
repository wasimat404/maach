// Package dbtest provisions throwaway Postgres databases and Redis URLs for
// integration tests. Tests run against the real services, never fakes.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/netip"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/redis"
)

// NewDatabase creates an empty database on the server named by TEST_DATABASE_URL
// and returns its URL. The database is dropped when the test finishes.
//
// Without TEST_DATABASE_URL the test fails, unless -short was passed, in which
// case it is skipped. A silently skipped database test in CI would be a hole.
func NewDatabase(t *testing.T) string {
	t.Helper()
	adminURL := requireEnv(t, "TEST_DATABASE_URL")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("dbtest: connect to TEST_DATABASE_URL: %v", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()

	name := "maach_test_" + randomHex(t)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("dbtest: create database: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, adminURL)
		if err != nil {
			t.Errorf("dbtest: connect for cleanup: %v", err)
			return
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("dbtest: drop database %s: %v", name, err)
		}
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("dbtest: TEST_DATABASE_URL must be a postgres:// URL: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// NewMigratedPool creates a throwaway database, applies every migration and
// returns the application pool for it.
func NewMigratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	m, err := db.NewMigrator(url)
	if err != nil {
		t.Fatalf("dbtest: migrator: %v", err)
	}
	if _, err := m.Up(ctx); err != nil {
		t.Fatalf("dbtest: migrate up: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("dbtest: close migrator: %v", err)
	}

	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatalf("dbtest: open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// NewRedis connects to TEST_REDIS_URL. The database is shared between test
// packages running in parallel, so tests must use unique keys (random phone
// numbers and addresses) rather than flushing it.
func NewRedis(t *testing.T) *goredis.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := redis.Open(ctx, RedisURL(t))
	if err != nil {
		t.Fatalf("dbtest: open redis: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// RandomPhone returns a valid, effectively unique Indian mobile number.
func RandomPhone(t *testing.T) string {
	t.Helper()
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
	if err != nil {
		t.Fatalf("dbtest: random: %v", err)
	}
	return fmt.Sprintf("+919%09d", n.Int64())
}

// RandomIP returns an effectively unique address in 10.0.0.0/8.
func RandomIP(t *testing.T) netip.Addr {
	t.Helper()
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("dbtest: random: %v", err)
	}
	return netip.AddrFrom4([4]byte{10, b[0], b[1], b[2]})
}

// RedisURL returns TEST_REDIS_URL under the same rules as NewDatabase.
func RedisURL(t *testing.T) string {
	t.Helper()
	return requireEnv(t, "TEST_REDIS_URL")
}

func requireEnv(t *testing.T, key string) string {
	t.Helper()
	v := os.Getenv(key)
	if v != "" {
		return v
	}
	if testing.Short() {
		t.Skipf("%s is not set; skipping integration test in -short mode", key)
	}
	t.Fatalf("%s is not set; run `make test` (starts Postgres and Redis) or pass -short to run unit tests only", key)
	return ""
}

func randomHex(t *testing.T) string {
	t.Helper()
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("dbtest: random: %v", err)
	}
	return hex.EncodeToString(b[:])
}
