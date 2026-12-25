// Command api is the MAACH HTTP API. Run without arguments it serves; run as
// `api migrate up|down|status` it manages the schema with the embedded migrations,
// `api grant-admin +91XXXXXXXXXX` bootstraps an administrator, and
// `api seed-demo +91XXXXXXXXXX` fills a development database with a demo store.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"maach/services/api/internal/addresses"
	"maach/services/api/internal/admin"
	"maach/services/api/internal/auth"
	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/inventory"
	"maach/services/api/internal/notifications"
	"maach/services/api/internal/notify"
	"maach/services/api/internal/orders"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/metrics"
	"maach/services/api/internal/platform/redis"
	"maach/services/api/internal/platform/storage"
	"maach/services/api/internal/push"
	"maach/services/api/internal/saved"
	"maach/services/api/internal/storefront"
	"maach/services/api/internal/vendors"
)

const shutdownTimeout = 15 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// Making keys needs no configuration; it is how part of it comes to exist.
	if len(args) > 0 && args[0] == "vapid-keys" {
		return printVAPIDKeys(os.Stdout)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log, err := newLogger(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = log.Sync() }()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	switch {
	case len(args) == 0:
		return serve(ctx, cfg, log)
	case args[0] == "migrate":
		return migrate(ctx, cfg, log, args[1:])
	case args[0] == "grant-admin":
		return grantAdmin(ctx, cfg, log, args[1:])
	case args[0] == "seed-demo":
		return seedDemo(ctx, cfg, log, args[1:])
	case args[0] == "seed-load":
		return seedLoad(ctx, cfg, log, args[1:])
	case args[0] == "worker":
		return work(ctx, cfg, log)
	default:
		return fmt.Errorf("unknown command %q (usage: api [worker | migrate up|down|status | grant-admin +91XXXXXXXXXX | seed-demo +91XXXXXXXXXX | seed-load -out FILE | vapid-keys])", args[0])
	}
}

func newLogger(cfg config.Config) (*zap.Logger, error) {
	level, err := zapcore.ParseLevel(cfg.LogLevel)
	if err != nil {
		return nil, fmt.Errorf("config: LOG_LEVEL: %w", err)
	}
	zc := zap.NewProductionConfig()
	if cfg.Env == config.EnvDevelopment {
		zc = zap.NewDevelopmentConfig()
	}
	zc.Level = zap.NewAtomicLevelAt(level)
	return zc.Build()
}

// Ceilings on how fast one client may call the API; see httpx.Throttle.
const (
	// requestsAtOncePerProcessor sets how many requests the API answers at a
	// time before turning more away: this many for each processor it has.
	// Most of a request's life is spent waiting on Postgres or Redis, not
	// computing, so the number is far above one; it is the point past which,
	// measured, taking on more made everything slower instead of getting
	// more done.
	requestsAtOncePerProcessor = 64
	// browseRequestsPerMinute is per client address, over the public browsing
	// endpoints. Fifty a second is far beyond a person, and beyond a carrier's
	// worth of people behind one address.
	browseRequestsPerMinute = 3000
	// signInRequestsPerMinute is per client address, over /v1/auth. The app
	// refreshes its token once per page load and a person signs in rarely, so
	// ten a second is again a carrier's worth of people.
	signInRequestsPerMinute = 600
	// accountRequestsPerMinute is per signed-in account, over everything a
	// session can call. A screen makes a handful of requests; someone tapping
	// a quantity up and down makes a few a second for a moment.
	accountRequestsPerMinute = 300
	// ordersPerTenMinutes is per signed-in account, over placing orders.
	// orders.MaxOpenOrders is the limit that matters; this keeps an account
	// from finding that out a thousand times a minute, each time locking
	// rows that real orders need.
	ordersPerTenMinutes = 10
)

func serve(ctx context.Context, cfg config.Config, log *zap.Logger) error {
	if err := cfg.ValidateServe(); err != nil {
		return err
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	browse, err := db.OpenBrowse(ctx, cfg.DatabaseReadURL)
	if err != nil {
		return err
	}
	defer browse.Close()

	rdb, err := redis.Open(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer func() { _ = rdb.Close() }()

	kyc, err := storage.Open(ctx, storage.Options{Region: cfg.AWSRegion, Bucket: cfg.KYCBucket, Endpoint: cfg.S3Endpoint})
	if err != nil {
		return err
	}
	media, err := storage.Open(ctx, storage.Options{Region: cfg.AWSRegion, Bucket: cfg.MediaBucket, Endpoint: cfg.S3Endpoint})
	if err != nil {
		return err
	}
	numbers := metrics.New()
	numbers.WatchPool("main", pool)
	numbers.WatchPool("browse", browse)
	numbers.WatchRedis(rdb)
	serveInternal(ctx, cfg.MetricsAddr, numbers.Handler(), log)

	limiter := redis.NewLimiter(rdb, "")
	documents := vendors.NewDocuments(pool, kyc, limiter, log)
	photos := orders.NewPhotos(media, limiter, log)
	catalogSvc := catalog.NewService(pool)
	browseCatalog := catalog.NewService(browse)
	storefrontSvc := storefront.NewService(browse, browseCatalog, redis.NewCache(rdb, "", log), photos, log)

	// The hub stops when ctx does, which ends the live order streams and lets
	// the server shut down without waiting on them.
	hub := orders.NewHub(rdb, "", log)
	go hub.Run(ctx)
	pushKeys, err := vapidKeys(cfg, log)
	if err != nil {
		return err
	}
	notified, pushHandler := noPush, (*push.Handler)(nil)
	if pushKeys != nil {
		notified = push.NewQueue(rdb, push.QueueName, log).Notified
		pushHandler = push.NewHandler(push.NewSubscriptions(pool, *pushKeys, nil), log)
	}
	ordersSvc := newOrders(pool, hub, storefrontSvc, notified, photos, log, time.Now)

	tokens := auth.NewTokens(auth.DeriveKey(cfg.AuthSecret, "access-token"), auth.AccessTTL)
	authSvc := auth.NewService(
		pool,
		auth.NewOTPStore(rdb, auth.DeriveKey(cfg.AuthSecret, "otp"), auth.OTPTTL),
		limiter,
		newOTPSender(cfg),
		tokens,
		cfg.OTPMaxSendsPerMinute,
		log,
	)
	// leaving is set when the process has been told to stop.
	var leaving atomic.Bool
	throttle := func(name string, limit int, window time.Duration, who func(*http.Request) string) func(http.Handler) http.Handler {
		return httpx.Throttle(name, func(ctx context.Context, key string) (bool, time.Duration, error) {
			d, err := limiter.Allow(ctx, key, limit, window)
			return d.Allowed, d.RetryAfter, err
		}, who, log)
	}
	byAddress := httpx.ByAddress(cfg.TrustedProxyHops)

	handler := newRouter(routerDeps{
		log: log,
		// Postgres is needed: nothing is served without it. Redis is used:
		// without it the cache, the throttles and the push queue are done
		// without and sign-in codes cannot be sent, but people who are signed
		// in can still browse and order. Taking a pod out of service for want
		// of Redis would take all of them out together.
		readiness: httpx.Readiness{
			Needs:   map[string]httpx.Check{"postgres": pool.Ping},
			Uses:    map[string]httpx.Check{"redis": func(ctx context.Context) error { return rdb.Ping(ctx).Err() }},
			Leaving: leaving.Load,
		},
		webOrigin:    cfg.WebOrigin,
		tokens:       tokens,
		auth:         auth.NewHandler(authSvc, log, cfg.Env == config.EnvProduction, cfg.TrustedProxyHops),
		vendors:      vendors.NewHandler(vendors.NewService(pool), documents, log),
		addresses:    addresses.NewHandler(addresses.NewService(pool), log),
		inbox:        notifications.NewHandler(notifications.NewService(pool, time.Now), log),
		saved:        saved.NewHandler(saved.NewService(pool), log),
		push:         pushHandler,
		catalog:      catalog.NewHandler(browseCatalog, log),
		catalogAdmin: catalog.NewHandler(catalogSvc, log),
		storefront:   storefront.NewHandler(storefrontSvc, log, time.Now),
		inventory:    inventory.NewHandler(inventory.NewService(pool, catalogSvc, time.Now), log),
		orders:       orders.NewHandler(ordersSvc, hub, log),
		admin:        admin.NewHandler(pool, documents, storefrontSvc.Forget, log),
		atOnce:       requestsAtOncePerProcessor * runtime.GOMAXPROCS(0),
		measure:      numbers.Requests,
		https:        cfg.Env == config.EnvProduction,
		throttles: throttles{
			browse:   throttle("browse", browseRequestsPerMinute, time.Minute, byAddress),
			signIn:   throttle("auth", signInRequestsPerMinute, time.Minute, byAddress),
			account:  throttle("account", accountRequestsPerMinute, time.Minute, auth.ByUser),
			ordering: throttle("ordering", ordersPerTenMinutes, 10*time.Minute, auth.ByUser),
		},
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("api listening", zap.String("addr", cfg.HTTPAddr), zap.String("env", cfg.Env))
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	// Say "not ready" first and keep serving for a moment. Whatever sends
	// this process traffic finds out it is leaving by asking /readyz, and
	// until it has asked, requests keep arriving; closing the listener at
	// once would refuse them.
	leaving.Store(true)
	log.Info("leaving: no longer ready", zap.Duration("serving_for", cfg.ShutdownDelay))
	time.Sleep(cfg.ShutdownDelay)

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}
	return nil
}

// serveInternal serves a process's metrics and profiler at addr until ctx
// ends. With no address it serves nothing, which a developer's machine may
// choose and production may not (config.ValidateServe).
//
// It fails softly: a process that cannot open this port still does its job,
// and says so in the log.
func serveInternal(ctx context.Context, addr string, handler http.Handler, log *zap.Logger) {
	if addr == "" {
		return
	}
	srv := &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		// A CPU profile is asked for by the second, thirty by default.
		WriteTimeout: 2 * time.Minute,
	}
	go func() {
		log.Info("metrics listening", zap.String("addr", addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrics server stopped", zap.Error(err))
		}
	}()
	go func() {
		<-ctx.Done()
		// ctx has just ended; closing needs a little time of its own.
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(closing)
	}()
}

var adminPhone = regexp.MustCompile(`^\+91[6-9][0-9]{9}$`)

// grantAdmin makes the user with the given phone an administrator, creating the
// user if needed. There is no API for this on purpose: the first admin has to
// come from someone with database access, and so does every later one.
func grantAdmin(ctx context.Context, cfg config.Config, log *zap.Logger, args []string) error {
	if len(args) != 1 || !adminPhone.MatchString(args[0]) {
		return errors.New("usage: api grant-admin +91XXXXXXXXXX")
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	id, err := dbgen.New(pool).GrantAdmin(ctx, &args[0])
	if err != nil {
		return fmt.Errorf("grant admin: %w", err)
	}
	log.Info("admin granted", zap.String("user_id", id.String()))
	return nil
}

// newOTPSender picks the SMS transport. config.ValidateServe has already
// rejected the development transport in production.
func newOTPSender(cfg config.Config) notify.OTPSender {
	if cfg.SMSProvider == config.SMSProviderSMTP {
		return notify.NewSMTPCatcher(cfg.SMTPAddr)
	}
	return notify.NewMSG91(cfg.MSG91BaseURL, cfg.MSG91AuthKey, cfg.MSG91OTPTemplateID, auth.OTPTTL)
}

func migrate(ctx context.Context, cfg config.Config, log *zap.Logger, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: api migrate up|down|status")
	}
	m, err := db.NewMigrator(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = m.Close() }()

	switch args[0] {
	case "up":
		applied, err := m.Up(ctx)
		if err != nil {
			return err
		}
		log.Info("migrations applied", zap.Int64s("versions", applied))
	case "down":
		version, err := m.Down(ctx)
		if err != nil {
			return err
		}
		if version == 0 {
			log.Info("nothing to roll back")
			return nil
		}
		log.Info("migration rolled back", zap.Int64("version", version))
	case "status":
		statuses, err := m.Status(ctx)
		if err != nil {
			return err
		}
		for _, s := range statuses {
			state := "pending"
			if s.Applied {
				state = "applied"
			}
			fmt.Printf("%-8s %05d  %s\n", state, s.Version, s.Name)
		}
	default:
		return fmt.Errorf("unknown migrate command %q (usage: api migrate up|down|status)", args[0])
	}
	return nil
}
