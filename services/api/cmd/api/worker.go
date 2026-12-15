package main

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/redis"
	"maach/services/api/internal/storefront"
)

// newOrders builds the order service. When an order puts an item on or off
// sale, or a review moves a store's rating, the store's cached public page is
// dropped so customers see it at once.
func newOrders(pool *pgxpool.Pool, feed orders.Announcer, shops *storefront.Service, log *zap.Logger, now func() time.Time) *orders.Service {
	queries := dbgen.New(pool)
	pageChanged := func(ctx context.Context, vendorID uuid.UUID) {
		// The order is committed; refreshing the page must not depend on the
		// request that made it still being alive.
		ctx = context.WithoutCancel(ctx)
		store, err := queries.GetVendorByID(ctx, vendorID)
		if err != nil {
			log.Warn("could not refresh a store's page; it will expire by itself",
				zap.String("vendor_id", vendorID.String()), zap.Error(err))
			return
		}
		shops.Forget(ctx, store.Slug)
	}
	return orders.NewService(pool, feed, pageChanged, log, now)
}

const (
	// sweepEvery is how often the worker looks for unanswered orders. An order
	// is therefore declined between 10 minutes and 10 minutes 15 seconds after
	// it was placed.
	sweepEvery = 15 * time.Second
	// sweepBatch is how many it declines per query. A sweep keeps going while
	// batches come back full.
	sweepBatch = 100
)

// work runs the platform's background duties until ctx is done. There is one
// so far: declining orders that a store has left unanswered for ten minutes,
// which gives the fish back to the store's stock and tells the customer.
//
// Any number of workers may run at once. Each order is decided under its own
// row lock, so two workers that pick up the same order decline it once.
func work(ctx context.Context, cfg config.Config, log *zap.Logger) error {
	if err := cfg.ValidateWorker(); err != nil {
		return err
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	rdb, err := redis.Open(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	// The worker only announces changes and drops cached pages; it serves no
	// streams and no storefront, so the hub is not run and the storefront gets
	// the one pool there is.
	shops := storefront.NewService(pool, catalog.NewService(pool), redis.NewCache(rdb, "", log), log)
	svc := newOrders(pool, orders.NewHub(rdb, "", log), shops, log, time.Now)

	log.Info("worker started", zap.Duration("sweep_every", sweepEvery))
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	for {
		sweep(ctx, svc, sweepBatch, log)
		select {
		case <-ctx.Done():
			log.Info("worker stopping")
			return nil
		case <-tick.C:
		}
	}
}

// sweep declines every order that is past its deadline right now, a batch at
// a time. It stops once a batch declines fewer than it asked for: the backlog
// is cleared, or what is left was answered while the sweep ran.
func sweep(ctx context.Context, svc *orders.Service, batch int32, log *zap.Logger) {
	for ctx.Err() == nil {
		declined, err := svc.DeclineUnanswered(ctx, batch)
		if declined > 0 {
			log.Info("declined unanswered orders", zap.Int("count", declined))
		}
		if err != nil {
			// Whatever is left is still unanswered and still past its
			// deadline; the next sweep finds it again.
			log.Error("sweep for unanswered orders failed", zap.Error(err))
			return
		}
		if declined < int(batch) {
			return
		}
	}
}
