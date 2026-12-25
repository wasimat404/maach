package db_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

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

	if got := pool.Config().MaxConns; got != 14 {
		t.Errorf("MaxConns = %d, want 14", got)
	}

	var timeout string
	if err := pool.QueryRow(ctx, "SHOW statement_timeout").Scan(&timeout); err != nil {
		t.Fatalf("SHOW statement_timeout: %v", err)
	}
	if timeout != "5s" {
		t.Errorf("statement_timeout = %q, want 5s", timeout)
	}

	// Every statement is planned for the values it is run with. Left to
	// itself Postgres keeps one plan for a prepared statement after five
	// runs, and for the lists with optional filters that plan reads the
	// whole table.
	var planning string
	if err := pool.QueryRow(ctx, "SHOW plan_cache_mode").Scan(&planning); err != nil {
		t.Fatalf("SHOW plan_cache_mode: %v", err)
	}
	if planning != "force_custom_plan" {
		t.Errorf("plan_cache_mode = %q, want force_custom_plan", planning)
	}
	browse, err := db.OpenBrowse(ctx, dbtest.NewDatabase(t))
	if err != nil {
		t.Fatalf("OpenBrowse: %v", err)
	}
	defer browse.Close()
	if err := browse.QueryRow(ctx, "SHOW plan_cache_mode").Scan(&planning); err != nil || planning != "force_custom_plan" {
		t.Errorf("browse pool: plan_cache_mode = %q (%v), want force_custom_plan", planning, err)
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

func TestBrowsePoolIsSmallAndReadOnly(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	url := dbtest.NewDatabase(t)
	primary, err := db.Open(ctx, url)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer primary.Close()
	browse, err := db.OpenBrowse(ctx, url)
	if err != nil {
		t.Fatalf("OpenBrowse: %v", err)
	}
	defer browse.Close()

	// Handoff section 8: at most 20 connections per pod, however they are split.
	if total := primary.Config().MaxConns + browse.Config().MaxConns; total != db.MaxConns {
		t.Errorf("the two pools allow %d connections together, want %d", total, db.MaxConns)
	}

	if _, err := primary.Exec(ctx, `CREATE TABLE note (body text)`); err != nil {
		t.Fatal(err)
	}
	if _, err := primary.Exec(ctx, `INSERT INTO note VALUES ('fresh today')`); err != nil {
		t.Fatal(err)
	}

	var body, name string
	if err := browse.QueryRow(ctx, `SELECT body, current_setting('application_name') FROM note`).Scan(&body, &name); err != nil {
		t.Fatalf("read through the browse pool: %v", err)
	}
	if body != "fresh today" || name != "maach-api-browse" {
		t.Errorf("got body %q from %q", body, name)
	}

	_, err = browse.Exec(ctx, `INSERT INTO note VALUES ('should not land')`)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "25006" {
		t.Fatalf("write through the browse pool: err = %v, want read_only_sql_transaction (25006)", err)
	}
}
