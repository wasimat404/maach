package db_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/dbtest"
)

// as runs a statement on conn under another role's privileges and reports the
// SQLSTATE it failed with, or "" if it ran. The statement is rolled back
// either way: the test is about what is allowed, not about leaving anything.
func as(t *testing.T, ctx context.Context, conn *pgx.Conn, role, statement string) string {
	t.Helper()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatalf("become %s: %v", role, err)
	}
	_, err = tx.Exec(ctx, statement)
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return ""
	case errors.As(err, &pgErr):
		return pgErr.Code
	}
	t.Fatalf("%s as %s: %v", statement, role, err)
	return ""
}

const insufficientPrivilege = "42501"

func TestTheApplicationsRolesMayDoTheirJobsAndNoMore(t *testing.T) {
	ctx := testContext(t)
	url := dbtest.NewDatabase(t)
	m, err := db.NewMigrator(url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	_ = m.Close()

	owner, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(context.Background()) }()

	// Twice: the second run must find nothing to change and nothing to trip on.
	for range 2 {
		granted, err := db.ApplyRoles(ctx, owner, nil)
		if err != nil || !granted {
			t.Fatalf("ApplyRoles on a migrated database = %v, %v; want granted", granted, err)
		}
	}

	allowed := []struct{ role, statement string }{
		{db.AppRole, `SELECT count(*) FROM orders`},
		{db.AppRole, `UPDATE fish SET updated_at = now()`},
		{db.AppRole, `DELETE FROM sessions`},
		// Order numbers come from a sequence.
		{db.AppRole, `SELECT nextval('order_number_seq')`},
		{db.BrowseRole, `SELECT count(*) FROM vendor_items`},
	}
	for _, c := range allowed {
		if code := as(t, ctx, owner, c.role, c.statement); code != "" {
			t.Errorf("%s may not run %q (SQLSTATE %s)", c.role, c.statement, code)
		}
	}

	refused := []struct{ role, statement string }{
		{db.AppRole, `DROP TABLE order_events`},
		{db.AppRole, `ALTER TABLE orders ADD COLUMN extra text`},
		{db.AppRole, `TRUNCATE order_events`},
		{db.AppRole, `CREATE TABLE elsewhere (id int)`},
		// The append-only history is protected by a trigger; a role that could
		// switch triggers off could rewrite it.
		{db.AppRole, `ALTER TABLE order_events DISABLE TRIGGER order_events_no_update`},
		{db.AppRole, `SELECT * FROM goose_db_version`},
		{db.BrowseRole, `UPDATE fish SET updated_at = now()`},
		{db.BrowseRole, `INSERT INTO sessions DEFAULT VALUES`},
		{db.BrowseRole, `DELETE FROM sessions`},
		{db.BrowseRole, `SELECT nextval('order_number_seq')`},
	}
	for _, c := range refused {
		if code := as(t, ctx, owner, c.role, c.statement); code != insufficientPrivilege {
			t.Errorf("%s running %q: SQLSTATE %q, want %s (insufficient privilege)", c.role, c.statement, code, insufficientPrivilege)
		}
	}

	// What a session of each role starts with, which is what a pooler relies on.
	for role, want := range map[string][]string{
		db.AppRole:    {"statement_timeout=5s", "plan_cache_mode=force_custom_plan"},
		db.BrowseRole: {"statement_timeout=5s", "plan_cache_mode=force_custom_plan", "default_transaction_read_only=on"},
	} {
		var settings []string
		if err := owner.QueryRow(ctx, `SELECT rolconfig FROM pg_roles WHERE rolname = $1`, role).Scan(&settings); err != nil {
			t.Fatal(err)
		}
		for _, setting := range want {
			if !slices.Contains(settings, setting) {
				t.Errorf("%s starts sessions with %v, missing %s", role, settings, setting)
			}
		}
	}
}

func TestRolesBeforeTheFirstMigrationAreMadeAndNotGranted(t *testing.T) {
	ctx := testContext(t)
	owner, err := pgx.Connect(ctx, dbtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = owner.Close(context.Background()) }()

	granted, err := db.ApplyRoles(ctx, owner, nil)
	if err != nil || granted {
		t.Fatalf("ApplyRoles on an empty database = %v, %v; want not granted and no error", granted, err)
	}
}
