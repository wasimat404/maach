// Package db owns the Postgres connection pool and schema migrations.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// MaxConns is the per-pod ceiling on connections, across both pools
	// (handoff section 8).
	MaxConns = 20
	// BrowseConns is the share of that ceiling set aside for public browsing.
	// Browsing answers from Redis and only reaches Postgres on a cache miss, so
	// it needs few; the point of the split is the other fourteen, which a flood
	// of searches can then never take away from orders and payments.
	BrowseConns = 6
	// StatementTimeout bounds every statement issued through either pool.
	StatementTimeout = 5 * time.Second
)

// Open creates the pool the application reads and writes through, and verifies
// connectivity.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return open(ctx, databaseURL, MaxConns-BrowseConns, "maach-api", false)
}

// OpenBrowse creates the pool that serves public browsing: nearby stores, a
// store's page, search. In production it points at a read replica; without one
// it points at the primary and still keeps browsing in its own lane.
//
// Its sessions are read-only, so a query that writes fails here in development
// exactly as it would against a replica.
func OpenBrowse(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return open(ctx, databaseURL, BrowseConns, "maach-api-browse", true)
}

func open(ctx context.Context, databaseURL string, maxConns int32, name string, readOnly bool) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("db: parse url: %w", err)
	}
	cfg.MaxConns = maxConns
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.MaxConnLifetime = time.Hour
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = fmt.Sprintf("%d", StatementTimeout.Milliseconds())
	// Plan every statement for the values it is run with.
	//
	// pgx prepares each statement once, and after five runs Postgres may stop
	// planning it afresh and keep one plan for all values. The lists here are
	// written with optional filters, "(@status IS NULL OR status = @status)",
	// and a keyset, "(@before IS NULL OR (created_at, id) < @before)". Planned
	// for the values at hand, each of those is an index condition or nothing.
	// Planned once for every possible value, neither can be, and the list is
	// read by walking the index from the top and discarding rows: measured on
	// a million orders, a deep page that reads 56 buffers when planned for
	// its values read 870,000 under the kept plan. Planning costs well under
	// a millisecond a statement; the kept plan could cost seconds.
	cfg.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_custom_plan"
	cfg.ConnConfig.RuntimeParams["application_name"] = name
	if readOnly {
		cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return pool, nil
}
