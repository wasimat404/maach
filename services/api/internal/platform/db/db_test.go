package db_test

import (
	"context"
	"testing"
	"time"

	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/dbtest"
)

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestOpenAppliesPoolLimits(t *testing.T) {
	ctx := testContext(t)
	pool, err := db.Open(ctx, dbtest.NewDatabase(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer pool.Close()

	if got := pool.Config().MaxConns; got != 20 {
		t.Errorf("MaxConns = %d, want 20", got)
	}

	var timeout string
	if err := pool.QueryRow(ctx, "SHOW statement_timeout").Scan(&timeout); err != nil {
		t.Fatalf("SHOW statement_timeout: %v", err)
	}
	if timeout != "5s" {
		t.Errorf("statement_timeout = %q, want 5s", timeout)
	}
}

func TestOpenRejectsBadURL(t *testing.T) {
	if _, err := db.Open(context.Background(), "not a url"); err == nil {
		t.Fatal("expected an error for an unparseable URL")
	}
}

func TestOpenFailsWhenServerUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Port 1 on loopback is never a Postgres server.
	if _, err := db.Open(ctx, "postgres://u:p@127.0.0.1:1/none?connect_timeout=2"); err == nil {
		t.Fatal("expected an error for an unreachable server")
	}
}
