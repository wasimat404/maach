package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/dbtest"
)

func TestAProcessThatAsksForTooManyConnectionsDoesNotStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := db.Open(ctx, dbtest.NewDatabase(t))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	room, err := db.ServerRoom(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}

	direct := config.Config{}
	if err := checkBudget(ctx, direct, pool, 20, zap.NewNop()); err != nil {
		t.Errorf("twenty connections of %d: %v", room.Usable(), err)
	}
	err = checkBudget(ctx, direct, pool, room.Usable(), zap.NewNop())
	if !errors.Is(err, db.ErrOverBudget) {
		t.Fatalf("every connection the server has: %v, want ErrOverBudget", err)
	}
	// The refusal has to say what to change.
	for _, setting := range []string{"DB_MAX_CONNS", "DB_BROWSE_CONNS", "DB_WORKER_CONNS", "max_connections"} {
		if !strings.Contains(err.Error(), setting) {
			t.Errorf("the refusal does not name %s: %v", setting, err)
		}
	}

	// Behind a pooler the server's count is not this process's to divide.
	pooled := config.Config{DatabasePooling: config.PoolingTransaction}
	if err := checkBudget(ctx, pooled, pool, room.Usable(), zap.NewNop()); err != nil {
		t.Errorf("behind a pooler: %v, want no refusal", err)
	}
}

func TestThePoolsAreSizedByTheirSettings(t *testing.T) {
	cfg := config.Config{
		DatabaseURL: "postgres://primary", DatabaseReadURL: "postgres://replica",
		DBMainConns: 30, DBBrowseConns: 12, DBWorkerConns: 5, DatabasePooling: config.PoolingTransaction,
	}
	for name, c := range map[string]struct {
		got      db.Options
		url      string
		conns    int32
		readOnly bool
	}{
		"main":   {mainPool(cfg), "postgres://primary", 30, false},
		"browse": {browsePool(cfg), "postgres://replica", 12, true},
		"worker": {workerPool(cfg), "postgres://primary", 5, false},
		"tool":   {toolPool(cfg), "postgres://primary", 4, false},
	} {
		if c.got.URL != c.url || c.got.MaxConns != c.conns || c.got.ReadOnly != c.readOnly || !c.got.Pooled || c.got.Name == "" {
			t.Errorf("%s pool = %+v", name, c.got)
		}
	}
}

func TestMigrationsRefuseToRunThroughAPooler(t *testing.T) {
	cfg := config.Config{DatabaseURL: "postgres://pooler", DatabasePooling: config.PoolingTransaction}
	err := migrate(context.Background(), cfg, zap.NewNop(), []string{"status"})
	if err == nil || !strings.Contains(err.Error(), "DATABASE_MIGRATE_URL") {
		t.Fatalf("migrate through a pooler: %v, want a refusal naming DATABASE_MIGRATE_URL", err)
	}
	if err := applyRoles(context.Background(), cfg, zap.NewNop(), []string{"apply"}); err == nil || !strings.Contains(err.Error(), "DATABASE_MIGRATE_URL") {
		t.Fatalf("db-roles apply through a pooler: %v, want the same refusal", err)
	}
}
