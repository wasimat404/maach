package db

import (
	"context"
	"database/sql"
	"fmt"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"github.com/pressly/goose/v3"

	"maach/services/api/migrations"
)

// Migrator applies the embedded migrations. It uses its own connection rather than
// the application pool so that long-running DDL is not cut off by StatementTimeout.
type Migrator struct {
	db       *sql.DB
	provider *goose.Provider
}

// NewMigrator connects to the database and loads the embedded migrations.
func NewMigrator(databaseURL string) (*Migrator, error) {
	sqlDB, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("migrate: open: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("migrate: load migrations: %w", err)
	}
	return &Migrator{db: sqlDB, provider: provider}, nil
}

// Close releases the migration connection.
func (m *Migrator) Close() error { return m.db.Close() }

// Up applies every pending migration and returns the versions applied.
func (m *Migrator) Up(ctx context.Context) ([]int64, error) {
	results, err := m.provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: up: %w", err)
	}
	return versions(results), nil
}

// Down rolls back the most recent migration and returns its version, or 0 if
// nothing was applied.
func (m *Migrator) Down(ctx context.Context) (int64, error) {
	current, err := m.provider.GetDBVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("migrate: current version: %w", err)
	}
	if current == 0 {
		return 0, nil
	}
	result, err := m.provider.Down(ctx)
	if err != nil {
		return 0, fmt.Errorf("migrate: down: %w", err)
	}
	return result.Source.Version, nil
}

// DownAll rolls back every applied migration. It exists for the reversibility
// test and is deliberately not exposed on the command line.
func (m *Migrator) DownAll(ctx context.Context) ([]int64, error) {
	results, err := m.provider.DownTo(ctx, 0)
	if err != nil {
		return nil, fmt.Errorf("migrate: down all: %w", err)
	}
	return versions(results), nil
}

// MigrationStatus describes one migration file and whether it has been applied.
type MigrationStatus struct {
	Version int64
	Name    string
	Applied bool
}

// Status lists every known migration in version order.
func (m *Migrator) Status(ctx context.Context) ([]MigrationStatus, error) {
	statuses, err := m.provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: status: %w", err)
	}
	out := make([]MigrationStatus, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, MigrationStatus{
			Version: s.Source.Version,
			Name:    s.Source.Path,
			Applied: s.State == goose.StateApplied,
		})
	}
	return out, nil
}

func versions(results []*goose.MigrationResult) []int64 {
	out := make([]int64, 0, len(results))
	for _, r := range results {
		out = append(out, r.Source.Version)
	}
	return out
}
