package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
)

// The pools a process opens, as its configuration sizes them.

func mainPool(cfg config.Config) db.Options {
	return db.Options{
		URL: cfg.DatabaseURL, Name: "maach-api", Pooled: cfg.Pooled(),
		MaxConns: int32(cfg.DBMainConns), //nolint:gosec // bounded by config.Load
	}
}

func browsePool(cfg config.Config) db.Options {
	return db.Options{
		URL: cfg.DatabaseReadURL, Name: "maach-api-browse", Pooled: cfg.Pooled(), ReadOnly: true,
		MaxConns: int32(cfg.DBBrowseConns), //nolint:gosec // bounded by config.Load
	}
}

func workerPool(cfg config.Config) db.Options {
	return db.Options{
		URL: cfg.DatabaseURL, Name: "maach-worker", Pooled: cfg.Pooled(),
		MaxConns: int32(cfg.DBWorkerConns), //nolint:gosec // bounded by config.Load
	}
}

// toolPool is what the one-off commands (seeding, granting an admin) open: a
// few connections, for one person at a terminal.
func toolPool(cfg config.Config) db.Options {
	return db.Options{URL: cfg.DatabaseURL, Name: "maach-tool", Pooled: cfg.Pooled(), MaxConns: 4}
}

// checkBudget refuses to start a process whose pools ask the server for more
// connections than it can spare (db.WithinBudget), and otherwise logs how
// many processes like this one the server has room for.
//
// Behind a pooler the question is the pooler's to answer: its own limits are
// what a process meets, and the server's count says nothing about them.
func checkBudget(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, want int, log *zap.Logger) error {
	if cfg.Pooled() {
		log.Info("database reached through a pooler; its limits, not the server's, bound this process",
			zap.Int("pool_connections", want))
		return nil
	}
	room, err := db.ServerRoom(ctx, pool)
	if err != nil {
		return err
	}
	processes, err := db.WithinBudget(want, room)
	if err != nil {
		return fmt.Errorf("%w; lower DB_MAX_CONNS, DB_BROWSE_CONNS or DB_WORKER_CONNS, raise max_connections, or put a pooler in front", err)
	}
	log.Info("database connection budget",
		zap.Int("pool_connections", want),
		zap.Int("server_max_connections", room.MaxConnections),
		zap.Int("server_reserved", room.Reserved),
		zap.Int("processes_this_size_that_fit", processes))
	return nil
}
