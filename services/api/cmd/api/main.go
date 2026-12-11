// Command api is the MAACH HTTP API. Run without arguments it serves; run as
// `api migrate up|down|status` it manages the schema with the embedded migrations.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"maach/services/api/internal/auth"
	"maach/services/api/internal/notify"
	"maach/services/api/internal/platform/config"
	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/redis"
)

const shutdownTimeout = 15 * time.Second

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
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
	default:
		return fmt.Errorf("unknown command %q (usage: api [migrate up|down|status])", args[0])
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

func serve(ctx context.Context, cfg config.Config, log *zap.Logger) error {
	if err := cfg.ValidateServe(); err != nil {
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

	authSvc := auth.NewService(
		pool,
		auth.NewOTPStore(rdb, auth.DeriveKey(cfg.AuthSecret, "otp"), auth.OTPTTL),
		redis.NewLimiter(rdb),
		newOTPSender(cfg),
		auth.NewTokens(auth.DeriveKey(cfg.AuthSecret, "access-token"), auth.AccessTTL),
		log,
	)

	handler := newRouter(routerDeps{
		log: log,
		readiness: map[string]httpx.Check{
			"postgres": pool.Ping,
			"redis":    func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		},
		webOrigin: cfg.WebOrigin,
		auth:      auth.NewHandler(authSvc, log, cfg.Env == config.EnvProduction, cfg.TrustedProxyHops),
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
