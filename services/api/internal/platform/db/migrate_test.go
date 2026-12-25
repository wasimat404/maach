package db_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/dbtest"
)

func openMigrated(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return dbtest.NewMigratedPool(t)
}

// schemaSnapshot describes everything the migrations own in the public schema:
// columns, indexes, constraints, triggers, functions and extensions.
func schemaSnapshot(ctx context.Context, t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	const q = `
SELECT 'column ' || table_name || '.' || column_name || ' ' || udt_name || ' null=' || is_nullable
       || ' default=' || coalesce(column_default, '')
  FROM information_schema.columns
 WHERE table_schema = 'public' AND table_name NOT IN ('goose_db_version', 'spatial_ref_sys')
   AND table_name NOT IN (SELECT viewname FROM pg_views WHERE schemaname = 'public')
UNION ALL
SELECT 'index ' || indexdef
  FROM pg_indexes
 WHERE schemaname = 'public' AND tablename NOT IN ('goose_db_version', 'spatial_ref_sys')
UNION ALL
SELECT 'constraint ' || c.conrelid::regclass || ' ' || c.conname || ' ' || pg_get_constraintdef(c.oid)
  FROM pg_constraint c
  JOIN pg_class r ON r.oid = c.conrelid
 WHERE c.connamespace = 'public'::regnamespace AND r.relname NOT IN ('goose_db_version', 'spatial_ref_sys')
UNION ALL
SELECT 'trigger ' || tgrelid::regclass || ' ' || pg_get_triggerdef(oid)
  FROM pg_trigger
 WHERE NOT tgisinternal AND tgrelid IN (SELECT oid FROM pg_class WHERE relnamespace = 'public'::regnamespace)
UNION ALL
SELECT 'function ' || p.proname
  FROM pg_proc p
 WHERE p.pronamespace = 'public'::regnamespace
   AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')
UNION ALL
SELECT 'extension ' || extname FROM pg_extension WHERE extname <> 'plpgsql'`
	rows, err := pool.Query(ctx, q)
	if err != nil {
		t.Fatalf("schema snapshot: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("schema snapshot scan: %v", err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("schema snapshot rows: %v", err)
	}
	slices.Sort(out)
	return out
}

// Handoff ground rule: every migration is reversible. Apply everything, roll
// everything back to an empty schema, and apply again to an identical schema.
func TestMigrationsAreReversible(t *testing.T) {
	ctx := testContext(t)
	url := dbtest.NewDatabase(t)

	m, err := db.NewMigrator(url)
	if err != nil {
		t.Fatalf("NewMigrator: %v", err)
	}
	defer func() { _ = m.Close() }()

	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer pool.Close()

	applied, err := m.Up(ctx)
	if err != nil {
		t.Fatalf("first Up: %v", err)
	}
	if len(applied) == 0 {
		t.Fatal("first Up applied no migrations")
	}
	for i, v := range applied {
		if v != int64(i+1) {
			t.Fatalf("migration versions must be contiguous from 1, got %v", applied)
		}
	}
	first := schemaSnapshot(ctx, t, pool)
	if len(first) == 0 {
		t.Fatal("schema snapshot is empty after Up")
	}

	rolledBack, err := m.DownAll(ctx)
	if err != nil {
		t.Fatalf("DownAll: %v", err)
	}
	if len(rolledBack) != len(applied) {
		t.Fatalf("rolled back %d migrations, applied %d", len(rolledBack), len(applied))
	}
	if leftovers := schemaSnapshot(ctx, t, pool); len(leftovers) != 0 {
		t.Fatalf("down migrations left objects behind:\n%s", strings.Join(leftovers, "\n"))
	}

	if _, err := m.Up(ctx); err != nil {
		t.Fatalf("second Up: %v", err)
	}
	second := schemaSnapshot(ctx, t, pool)
	if !slices.Equal(first, second) {
		t.Fatalf("schema differs after down+up\nfirst:\n%s\nsecond:\n%s", strings.Join(first, "\n"), strings.Join(second, "\n"))
	}
}

func TestMigratorStepsAndStatus(t *testing.T) {
	ctx := testContext(t)
	m, err := db.NewMigrator(dbtest.NewDatabase(t))
	if err != nil {
		t.Fatalf("NewMigrator: %v", err)
	}
	defer func() { _ = m.Close() }()

	if v, err := m.Down(ctx); err != nil || v != 0 {
		t.Fatalf("Down on empty database = (%d, %v), want (0, nil)", v, err)
	}

	applied, err := m.Up(ctx)
	if err != nil {
		t.Fatalf("Up: %v", err)
	}
	latest := applied[len(applied)-1]

	if again, err := m.Up(ctx); err != nil || len(again) != 0 {
		t.Fatalf("second Up = (%v, %v), want no-op", again, err)
	}

	v, err := m.Down(ctx)
	if err != nil {
		t.Fatalf("Down: %v", err)
	}
	if v != latest {
		t.Fatalf("Down rolled back %d, want %d", v, latest)
	}

	statuses, err := m.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != len(applied) {
		t.Fatalf("Status lists %d migrations, want %d", len(statuses), len(applied))
	}
	for _, s := range statuses {
		wantApplied := s.Version != latest
		if s.Applied != wantApplied {
			t.Errorf("migration %d applied = %v, want %v", s.Version, s.Applied, wantApplied)
		}
		if s.Name == "" {
			t.Errorf("migration %d has no name", s.Version)
		}
	}
}

// Handoff section 4: all tables have created_at and updated_at; section 2: a GIST
// index on every geography column. Checked against the catalog so that future
// migrations are held to the same rules.
func TestSchemaInvariants(t *testing.T) {
	ctx := testContext(t)
	pool := openMigrated(t)

	t.Run("every table has maintained timestamps", func(t *testing.T) {
		const q = `
SELECT c.relname,
       (SELECT count(*) FROM information_schema.columns ic
         WHERE ic.table_schema = 'public' AND ic.table_name = c.relname
           AND ic.column_name IN ('created_at', 'updated_at')
           AND ic.udt_name = 'timestamptz' AND ic.is_nullable = 'NO' AND ic.column_default = 'now()') AS ts_cols,
       EXISTS (SELECT 1 FROM pg_trigger tg JOIN pg_proc p ON p.oid = tg.tgfoid
                WHERE tg.tgrelid = c.oid AND NOT tg.tgisinternal AND p.proname = 'set_updated_at') AS has_trigger
  FROM pg_class c
 WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'
   AND c.relname NOT IN ('goose_db_version', 'spatial_ref_sys')
   -- An append-only log has nothing to update; see the next subtest.
   AND c.relname NOT IN ('order_events', 'cash_collections', 'ledger_transfers', 'ledger_entries')`
		rows, err := pool.Query(ctx, q)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		defer rows.Close()
		tables := 0
		for rows.Next() {
			var (
				table      string
				tsCols     int
				hasTrigger bool
			)
			if err := rows.Scan(&table, &tsCols, &hasTrigger); err != nil {
				t.Fatalf("scan: %v", err)
			}
			tables++
			if tsCols != 2 {
				t.Errorf("table %s must have created_at and updated_at as timestamptz NOT NULL DEFAULT now()", table)
			}
			if !hasTrigger {
				t.Errorf("table %s has no set_updated_at trigger", table)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rows: %v", err)
		}
		if tables == 0 {
			t.Fatal("no tables found")
		}
	})

	// The order history and the records of money are logs: a row is a fact
	// that happened, and is never changed. Each has when it was written and a
	// trigger that refuses a change; none has an updated_at to maintain.
	t.Run("the order history and the records of money are append-only", func(t *testing.T) {
		for table, refuser := range map[string]string{
			"order_events":     "order_events_are_append_only",
			"cash_collections": "money_rows_are_append_only",
			"ledger_transfers": "money_rows_are_append_only",
			"ledger_entries":   "money_rows_are_append_only",
		} {
			var createdAt, refusesUpdate bool
			err := pool.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM information_schema.columns
                WHERE table_schema = 'public' AND table_name = $1 AND column_name = 'created_at'
                  AND udt_name = 'timestamptz' AND is_nullable = 'NO' AND column_default = 'now()'),
       EXISTS (SELECT 1 FROM pg_trigger tg JOIN pg_proc p ON p.oid = tg.tgfoid
                WHERE tg.tgrelid = $1::regclass AND NOT tg.tgisinternal
                  -- tgtype bit 4 is UPDATE: the trigger fires on one.
                  AND tg.tgtype & 16 <> 0 AND p.proname = $2)`, table, refuser).Scan(&createdAt, &refusesUpdate)
			if err != nil {
				t.Fatalf("%s: %v", table, err)
			}
			if !createdAt {
				t.Errorf("%s must have created_at as timestamptz NOT NULL DEFAULT now()", table)
			}
			if !refusesUpdate {
				t.Errorf("%s has no trigger refusing updates", table)
			}
		}
	})

	t.Run("every geography column has a GIST index", func(t *testing.T) {
		const q = `
SELECT g.f_table_name, g.f_geography_column,
       EXISTS (
         SELECT 1
           FROM pg_index i
           JOIN pg_class ic ON ic.oid = i.indexrelid
           JOIN pg_am am ON am.oid = ic.relam
           JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = i.indkey[0]
          WHERE i.indrelid = (quote_ident(g.f_table_schema) || '.' || quote_ident(g.f_table_name))::regclass
            AND am.amname = 'gist' AND a.attname = g.f_geography_column
            AND i.indpred IS NULL
       )
  FROM geography_columns g
 WHERE g.f_table_schema = 'public'`
		rows, err := pool.Query(ctx, q)
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		defer rows.Close()
		columns := 0
		for rows.Next() {
			var (
				table, column string
				indexed       bool
			)
			if err := rows.Scan(&table, &column, &indexed); err != nil {
				t.Fatalf("scan: %v", err)
			}
			columns++
			if !indexed {
				t.Errorf("%s.%s has no full GIST index", table, column)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rows: %v", err)
		}
		if columns == 0 {
			t.Fatal("no geography columns found")
		}
	})
}
