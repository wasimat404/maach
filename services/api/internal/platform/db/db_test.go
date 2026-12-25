package db_test

import (
	"context"
	"errors"
	"strings"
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
	if total := primary.Config().MaxConns + browse.Config().MaxConns; total != 20 {
		t.Errorf("the two pools allow %d connections together by default, want 20", total)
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

func TestPoolSizeIsWhatItIsToldAndBounded(t *testing.T) {
	ctx := testContext(t)
	url := dbtest.NewDatabase(t)

	pool, err := db.OpenWith(ctx, db.Options{URL: url, Name: "sized", MaxConns: 3})
	if err != nil {
		t.Fatalf("OpenWith: %v", err)
	}
	defer pool.Close()
	if got := pool.Config().MaxConns; got != 3 {
		t.Errorf("MaxConns = %d, want 3", got)
	}
	var name string
	if err := pool.QueryRow(ctx, `SELECT current_setting('application_name')`).Scan(&name); err != nil || name != "sized" {
		t.Errorf("application_name = %q (%v), want sized", name, err)
	}

	for _, size := range []int32{0, -1, db.MaxPoolConns + 1} {
		if _, err := db.OpenWith(ctx, db.Options{URL: url, Name: "sized", MaxConns: size}); err == nil {
			t.Errorf("a pool of %d connections was opened", size)
		}
	}
}

// Behind a pooler nothing is asked for at start-up, so a role that has not
// been given the settings must be noticed and refused. Here the "pooler" is
// Postgres itself, reached as a role with nothing set: exactly what a pooler
// that dropped the settings would look like to us.
func TestAPooledPoolRefusesARoleWithoutTheSettings(t *testing.T) {
	ctx := testContext(t)
	url := dbtest.NewDatabase(t)

	_, err := db.OpenWith(ctx, db.Options{URL: url, Name: "pooled", MaxConns: 2, Pooled: true})
	if !errors.Is(err, db.ErrUnsettled) {
		t.Fatalf("OpenWith on an unprepared role: %v, want ErrUnsettled", err)
	}
	for _, want := range []string{"statement_timeout", "plan_cache_mode", "deploy/postgres/roles.sql"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not mention %s: %v", want, err)
		}
	}

	// The same role with the settings on the database is accepted, and the
	// read-only lane is refused until it has a setting of its own.
	admin, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	var database string
	if err := admin.QueryRow(ctx, `SELECT current_database()`).Scan(&database); err != nil {
		t.Fatal(err)
	}
	for _, setting := range []string{"statement_timeout = '5s'", "plan_cache_mode = 'force_custom_plan'"} {
		if _, err := admin.Exec(ctx, `ALTER DATABASE "`+database+`" SET `+setting); err != nil {
			t.Fatal(err)
		}
	}
	pooled, err := db.OpenWith(ctx, db.Options{URL: url, Name: "pooled", MaxConns: 2, Pooled: true})
	if err != nil {
		t.Fatalf("OpenWith once the settings are in force: %v", err)
	}
	pooled.Close()
	if _, err := db.OpenWith(ctx, db.Options{URL: url, Name: "pooled-browse", MaxConns: 2, Pooled: true, ReadOnly: true}); !errors.Is(err, db.ErrUnsettled) {
		t.Errorf("a read-only lane on a role that may write: %v, want ErrUnsettled", err)
	}
}

func TestConnectionBudget(t *testing.T) {
	room := db.Room{MaxConnections: 100, Reserved: 3}
	if room.Usable() != 97 {
		t.Fatalf("Usable = %d, want 97", room.Usable())
	}
	// Twenty connections a process: four fit, and one is well within half.
	if processes, err := db.WithinBudget(20, room); err != nil || processes != 4 {
		t.Errorf("WithinBudget(20) = %d, %v; want 4, nil", processes, err)
	}
	// Forty-eight is the most one process may take of ninety-seven.
	if _, err := db.WithinBudget(48, room); err != nil {
		t.Errorf("WithinBudget(48): %v, want nil", err)
	}
	if _, err := db.WithinBudget(49, room); !errors.Is(err, db.ErrOverBudget) {
		t.Errorf("WithinBudget(49): %v, want ErrOverBudget", err)
	}

	ctx := testContext(t)
	pool, err := db.Open(ctx, dbtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	got, err := db.ServerRoom(ctx, pool)
	if err != nil {
		t.Fatalf("ServerRoom: %v", err)
	}
	if got.MaxConnections < 10 || got.Reserved < 0 || got.Usable() >= got.MaxConnections+1 {
		t.Errorf("ServerRoom = %+v, which no server reports", got)
	}
}
