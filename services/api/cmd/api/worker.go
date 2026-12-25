package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/zap"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/metrics"
	"maach/services/api/internal/platform/redis"
	"maach/services/api/internal/platform/storage"
	"maach/services/api/internal/push"
	"maach/services/api/internal/storefront"
)

// newOrders builds the order service. When an order puts an item on or off
// sale, or a review moves a store's rating, the store's cached public page is
// dropped so customers see it at once.
func newOrders(
	pool *pgxpool.Pool, feed orders.Announcer, shops *storefront.Service,
	notified func(context.Context, []uuid.UUID), photos *orders.Photos, log *zap.Logger, now func() time.Time,
) *orders.Service {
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
	return orders.NewService(pool, feed, pageChanged, notified, photos, log, now)
}

// noPush is what order steps call with their notifications when Web Push is
// not set up. The notifications are in the inbox all the same.
func noPush(context.Context, []uuid.UUID) {}

// vapidKeys reads the installation's Web Push keys. It returns nil, and says
// so in the log, when none are configured.
func vapidKeys(cfg config.Config, log *zap.Logger) (*push.Keys, error) {
	if !cfg.PushEnabled() {
		log.Warn("web push is off: VAPID_PRIVATE_KEY is not set (see `api vapid-keys`)")
		return nil, nil
	}
	keys, err := push.ParseKeys(cfg.VAPIDPrivateKey)
	if err != nil {
		return nil, fmt.Errorf("config: VAPID_PRIVATE_KEY: %w", err)
	}
	return &keys, nil
}

// printVAPIDKeys writes a new Web Push identity in the form the environment
// takes it. An installation does this once: browsers subscribe against the
// key, so replacing it silently ends every subscription there is.
func printVAPIDKeys(w io.Writer) error {
	keys, err := push.NewKeys()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "VAPID_PRIVATE_KEY=%s\n", keys.Private)
	return err
}

const (
	// sweepEvery is how often the worker looks for unanswered orders. An order
	// is therefore declined between 10 minutes and 10 minutes 15 seconds after
	// it was placed.
	sweepEvery = 15 * time.Second
	// sweepBatch is how many it declines per query. A sweep keeps going while
	// batches come back full.
	sweepBatch = 100

	// sessionSweepEvery is how often expired sessions are cleared out, and
	// sessionSweepBatch how many go per statement, so that no single delete
	// holds the table for long.
	sessionSweepEvery = time.Hour
	sessionSweepBatch = 5000

	// regularEvery is how often the worker places the regular orders whose
	// time of day has come. Their times are on the half hour, so one is placed
	// within a minute of its time. regularBatch is how many it reads at once.
	regularEvery = time.Minute
	regularBatch = 100
)

// work runs the platform's background duties until ctx is done. There are
// four. It declines orders that a store has left unanswered for ten minutes,
// which gives the fish back to the store's stock and tells the customer. It
// places customers' regular orders when their time of day comes. It sends
// notifications on to the browsers people have switched them on in. And once
// an hour it deletes the sessions that have expired.
//
// Any number of workers may run at once. Each order is decided under its own
// row lock, so two workers that pick up the same order decline it once; a
// regular order's day is placed under one idempotency key and recorded once,
// so two workers place it once; and each push job is taken from the queue by
// one worker.
func work(ctx context.Context, cfg config.Config, log *zap.Logger) error {
	if err := cfg.ValidateWorker(); err != nil {
		return err
	}
	pool, err := db.OpenWith(ctx, workerPool(cfg))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := checkBudget(ctx, cfg, pool, cfg.DBWorkerConns, log); err != nil {
		return err
	}
	rdb, err := redis.Open(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	// The worker only announces changes and drops cached pages; it serves no
	// streams and no storefront, so the hub is not run and the storefront gets
	// the one pool there is.
	media, err := storage.Open(ctx, storage.Options{Region: cfg.AWSRegion, Bucket: cfg.MediaBucket, Endpoint: cfg.S3Endpoint})
	if err != nil {
		return err
	}
	photos := orders.NewPhotos(media, redis.NewLimiter(rdb, ""), log)
	shops := storefront.NewService(pool, catalog.NewService(pool), redis.NewCache(rdb, "", log), photos, log)
	pushKeys, err := vapidKeys(cfg, log)
	if err != nil {
		return err
	}
	notified := noPush
	if pushKeys != nil {
		queue := push.NewQueue(rdb, push.QueueName, log)
		// The worker's own steps, the timeouts, produce notifications too.
		notified = queue.Notified
		sender := push.NewWorker(pool, rdb, push.WorkerOptions{
			Keys: *pushKeys, Subject: cfg.VAPIDSubject, Queue: queue,
		}, log)
		if err := sender.Start(); err != nil {
			return err
		}
		defer sender.Shutdown()
	}
	svc := newOrders(pool, orders.NewHub(rdb, "", log), shops, notified, photos, log, time.Now)

	sessions := dbgen.New(pool)

	// The worker answers no requests, so there is nothing to tell whether it
	// is alive by except this: when it last finished a round. An alert on
	// that number going stale is the worker's health check.
	var lastRound atomic.Int64
	numbers := metrics.New()
	numbers.WatchPool("main", pool)
	numbers.WatchRedis(rdb)
	numbers.Gauge("maach_worker_last_round_timestamp_seconds", "When the worker last finished a round of its duties, in Unix seconds.",
		func() float64 { return float64(lastRound.Load()) })
	internal := http.NewServeMux()
	internal.Handle("/", numbers.Handler())
	internal.Handle("/healthz", workerHealth(&lastRound, time.Now(), time.Now))
	serveInternal(ctx, cfg.MetricsAddr, internal, log)

	log.Info("worker started", zap.Duration("sweep_every", sweepEvery))
	tick := time.NewTicker(sweepEvery)
	defer tick.Stop()
	var sessionsSwept, regularsPlaced time.Time
	for {
		sweep(ctx, svc, sweepBatch, log)
		if time.Since(regularsPlaced) >= regularEvery {
			if err := svc.PlaceDueRegularOrders(ctx, regularBatch); err != nil {
				// Whatever was due still is; the next minute finds it again.
				log.Error("placing regular orders failed", zap.Error(err))
			}
			regularsPlaced = time.Now()
		}
		if time.Since(sessionsSwept) >= sessionSweepEvery {
			sweepSessions(ctx, sessions, sessionSweepBatch, log)
			sessionsSwept = time.Now()
		}
		lastRound.Store(time.Now().Unix())
		select {
		case <-ctx.Done():
			log.Info("worker stopping")
			return nil
		case <-tick.C:
		}
	}
}

// sweepSessions deletes the sessions that are past their expiry, a batch at a
// time until a batch comes back short. Several workers doing it at once only
// find less to delete.
func sweepSessions(ctx context.Context, q *dbgen.Queries, batch int32, log *zap.Logger) {
	var total int64
	for ctx.Err() == nil {
		deleted, err := q.DeleteExpiredSessions(ctx, batch)
		if err != nil {
			log.Error("sweep for expired sessions failed", zap.Error(err))
			break
		}
		total += deleted
		if deleted < int64(batch) {
			break
		}
	}
	if total > 0 {
		log.Info("deleted expired sessions", zap.Int64("count", total))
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
