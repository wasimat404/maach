package config

import (
	"strings"
	"testing"
	"time"
)

// clearEnv blanks every variable Load reads so the developer's shell cannot leak in.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"MAACH_ENV", "HTTP_ADDR", "DATABASE_URL", "DATABASE_READ_URL", "REDIS_URL", "LOG_LEVEL", "WEB_ORIGIN", "AUTH_SECRET",
		"TRUSTED_PROXY_HOPS", "SMS_PROVIDER", "MSG91_BASE_URL", "MSG91_AUTH_KEY", "MSG91_OTP_TEMPLATE_ID", "SMTP_ADDR",
		"AWS_REGION", "S3_KYC_BUCKET", "S3_MEDIA_BUCKET", "S3_ENDPOINT", "VAPID_PRIVATE_KEY", "VAPID_SUBJECT", "OTP_MAX_SENDS_PER_MINUTE",
		"SHUTDOWN_DELAY", "METRICS_ADDR",
		"DATABASE_MIGRATE_URL", "DATABASE_POOLING", "DB_MAX_CONNS", "DB_BROWSE_CONNS", "DB_WORKER_CONNS",
	} {
		t.Setenv(key, "")
	}
}

func TestLoad(t *testing.T) {
	t.Run("defaults apply when only the environment and the database are set", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("MAACH_ENV", EnvDevelopment)
		t.Setenv("DATABASE_URL", "postgres://u:p@localhost/db")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		want := Config{
			Env:         EnvDevelopment,
			HTTPAddr:    ":8080",
			DatabaseURL: "postgres://u:p@localhost/db",
			// Without a replica, browsing reads from the same database.
			DatabaseReadURL: "postgres://u:p@localhost/db",
			LogLevel:        "info",
			SMSProvider:     SMSProviderMSG91,
			MSG91BaseURL:    "https://control.msg91.com",
			SMTPAddr:        "localhost:1025",
			AWSRegion:       "ap-south-1",

			OTPMaxSendsPerMinute: 300,
			// Twenty connections a process (handoff section 8), ten a worker.
			DBMainConns: 14, DBBrowseConns: 6, DBWorkerConns: 10,
		}
		if cfg != want {
			t.Fatalf("got  %+v\nwant %+v", cfg, want)
		}
	})

	t.Run("explicit values override defaults", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("MAACH_ENV", EnvProduction)
		t.Setenv("HTTP_ADDR", ":9000")
		t.Setenv("LOG_LEVEL", "debug")
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("DATABASE_READ_URL", "postgres://replica")
		t.Setenv("WEB_ORIGIN", "https://app.maach.example/")
		t.Setenv("TRUSTED_PROXY_HOPS", "1")
		t.Setenv("AWS_REGION", "ap-south-2")
		t.Setenv("S3_KYC_BUCKET", "maach-kyc")
		t.Setenv("S3_MEDIA_BUCKET", "maach-media")
		t.Setenv("S3_ENDPOINT", "http://localhost:4566/")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Env != EnvProduction || cfg.HTTPAddr != ":9000" || cfg.LogLevel != "debug" || cfg.TrustedProxyHops != 1 {
			t.Fatalf("overrides not applied: %+v", cfg)
		}
		if cfg.DatabaseReadURL != "postgres://replica" {
			t.Fatalf("DatabaseReadURL = %q, want the replica", cfg.DatabaseReadURL)
		}
		if cfg.WebOrigin != "https://app.maach.example" {
			t.Fatalf("WebOrigin = %q, want the trailing slash trimmed", cfg.WebOrigin)
		}
	})

	// Development switches off things production depends on, so it is never
	// what a process falls back to when nobody said.
	t.Run("the environment has no default", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("DATABASE_URL", "postgres://u:p@localhost/db")
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "MAACH_ENV must be set") {
			t.Fatalf("err = %v, want MAACH_ENV to be required", err)
		}
	})

	t.Run("the ceiling on sign-in codes can be set", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("MAACH_ENV", EnvDevelopment)
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("OTP_MAX_SENDS_PER_MINUTE", "40")
		if cfg, err := Load(); err != nil || cfg.OTPMaxSendsPerMinute != 40 {
			t.Fatalf("got %d, %v", cfg.OTPMaxSendsPerMinute, err)
		}
		for _, bad := range []string{"0", "-5", "many"} {
			t.Setenv("OTP_MAX_SENDS_PER_MINUTE", bad)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "OTP_MAX_SENDS_PER_MINUTE") {
				t.Errorf("%q: err = %v", bad, err)
			}
		}
	})

	t.Run("every problem is reported at once", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("MAACH_ENV", "staging")
		t.Setenv("TRUSTED_PROXY_HOPS", "-2")

		_, err := Load()
		if err == nil {
			t.Fatal("expected an error")
		}
		for _, want := range []string{"MAACH_ENV", "DATABASE_URL", "TRUSTED_PROXY_HOPS"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not mention %s", err, want)
			}
		}
	})
}

// A server told to stop goes on serving for a moment, so that the load
// balancer hears "not ready" before the door closes. On a developer's machine
// there is no load balancer and no reason to wait.
func TestShutdownDelay(t *testing.T) {
	load := func(env, delay string) (Config, error) {
		clearEnv(t)
		t.Setenv("MAACH_ENV", env)
		t.Setenv("DATABASE_URL", "postgres://u:p@localhost/db")
		t.Setenv("SHUTDOWN_DELAY", delay)
		return Load()
	}
	for _, tt := range []struct {
		env, set string
		want     time.Duration
	}{
		{EnvDevelopment, "", 0},
		{EnvProduction, "", 5 * time.Second},
		{EnvProduction, "12s", 12 * time.Second},
		{EnvProduction, "0s", 0},
		{EnvDevelopment, "3s", 3 * time.Second},
	} {
		cfg, err := load(tt.env, tt.set)
		if err != nil || cfg.ShutdownDelay != tt.want {
			t.Errorf("%s with SHUTDOWN_DELAY=%q: %s, %v; want %s", tt.env, tt.set, cfg.ShutdownDelay, err, tt.want)
		}
	}
	for _, bad := range []string{"soon", "5", "-1s", "2m"} {
		if _, err := load(EnvProduction, bad); err == nil || !strings.Contains(err.Error(), "SHUTDOWN_DELAY") {
			t.Errorf("SHUTDOWN_DELAY=%q: %v, want it refused", bad, err)
		}
	}
}

func TestValidateServe(t *testing.T) {
	valid := Config{
		Env:                EnvProduction,
		DatabaseURL:        "postgres://maach@db.internal:5432/maach?sslmode=verify-full",
		DatabaseReadURL:    "postgres://maach@db-read.internal:5432/maach?sslmode=require",
		RedisURL:           "rediss://cache.internal:6379/0",
		HTTPAddr:           ":8080",
		MetricsAddr:        ":9100",
		WebOrigin:          "https://app.maach.example",
		AuthSecret:         strings.Repeat("k", MinAuthSecretLen),
		SMSProvider:        SMSProviderMSG91,
		MSG91BaseURL:       "https://control.msg91.com",
		MSG91AuthKey:       "key",
		MSG91OTPTemplateID: "tmpl",
		KYCBucket:          "maach-kyc",
		MediaBucket:        "maach-media",

		trustedProxyHopsSet: true,
	}
	if err := valid.ValidateServe(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"redis is required", func(c *Config) { c.RedisURL = "" }, "REDIS_URL"},
		{"origin must not be empty", func(c *Config) { c.WebOrigin = "" }, "WEB_ORIGIN"},
		{"origin must not carry a path", func(c *Config) { c.WebOrigin = "https://app.maach.example/app" }, "WEB_ORIGIN"},
		{"origin must be http(s)", func(c *Config) { c.WebOrigin = "app.maach.example" }, "WEB_ORIGIN"},
		{"origin must not be a pattern", func(c *Config) { c.WebOrigin = "https://*.maach.example" }, "not a pattern"},
		{"origin must not be every origin", func(c *Config) { c.WebOrigin = "https://*" }, "not a pattern"},
		{"origin must not carry credentials", func(c *Config) { c.WebOrigin = "https://user@app.maach.example" }, "WEB_ORIGIN"},
		{"origin must be https in production", func(c *Config) { c.WebOrigin = "http://app.maach.example" }, "https in production"},
		{"the proxies in front must be counted in production", func(c *Config) { c.trustedProxyHopsSet = false }, "TRUSTED_PROXY_HOPS"},
		{"msg91 must be reached over https", func(c *Config) { c.MSG91BaseURL = "http://control.msg91.com" }, "MSG91_BASE_URL"},
		{"short secret", func(c *Config) { c.AuthSecret = "too-short" }, "AUTH_SECRET"},
		{"the public development secret is refused in production", func(c *Config) {
			c.AuthSecret = "dev-only-secret-never-use-outside-local-development"
		}, "written in the repository"},
		{"the secret CI runs with is public too", func(c *Config) {
			c.AuthSecret = "ci-only-secret-ci-only-secret-ci-only-secret"
		}, "written in the repository"},
		{"postgres must be reached over TLS in production", func(c *Config) {
			c.DatabaseURL = "postgres://maach@db.internal:5432/maach"
		}, "DATABASE_URL must set sslmode"},
		{"and asking for TLS only if it is on offer does not count", func(c *Config) {
			c.DatabaseURL = "postgres://maach@db.internal:5432/maach?sslmode=prefer"
		}, "DATABASE_URL must set sslmode"},
		{"the read replica too", func(c *Config) {
			c.DatabaseReadURL = "postgres://maach@db-read.internal:5432/maach?sslmode=disable"
		}, "DATABASE_READ_URL must set sslmode"},
		{"redis must be reached over TLS in production", func(c *Config) { c.RedisURL = "redis://cache.internal:6379/0" }, "rediss://"},
		{"a production process serves its metrics somewhere", func(c *Config) { c.MetricsAddr = "" }, "METRICS_ADDR is required"},
		{"and not where customers are served", func(c *Config) { c.MetricsAddr = ":8080" }, "METRICS_ADDR must not be"},
		{"msg91 needs its key", func(c *Config) { c.MSG91AuthKey = "" }, "MSG91_AUTH_KEY"},
		{"msg91 needs its template", func(c *Config) { c.MSG91OTPTemplateID = "" }, "MSG91_OTP_TEMPLATE_ID"},
		{"kyc bucket is required", func(c *Config) { c.KYCBucket = "" }, "S3_KYC_BUCKET"},
		{"media bucket is required", func(c *Config) { c.MediaBucket = "" }, "S3_MEDIA_BUCKET"},
		{"media bucket is not the kyc bucket", func(c *Config) { c.MediaBucket = c.KYCBucket }, "S3_MEDIA_BUCKET must not be"},
		{"s3 endpoint must be a url", func(c *Config) { c.S3Endpoint = "localhost:4566" }, "S3_ENDPOINT"},
		{"unknown provider", func(c *Config) { c.SMSProvider = "twilio" }, "SMS_PROVIDER"},
		{"smtp transport is refused in production", func(c *Config) { c.SMSProvider = SMSProviderSMTP }, "not allowed in production"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := valid
			tt.mutate(&cfg)
			err := cfg.ValidateServe()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want mention of %q", err, tt.want)
			}
		})
	}

	t.Run("smtp transport is allowed in development without msg91 settings", func(t *testing.T) {
		cfg := valid
		cfg.Env = EnvDevelopment
		cfg.SMSProvider = SMSProviderSMTP
		cfg.MSG91AuthKey, cfg.MSG91OTPTemplateID = "", ""
		if err := cfg.ValidateServe(); err != nil {
			t.Fatalf("rejected: %v", err)
		}
	})

	t.Run("a developer's machine may use plain http and count no proxies", func(t *testing.T) {
		cfg := valid
		cfg.Env = EnvDevelopment
		cfg.WebOrigin = "http://localhost:3000"
		cfg.DatabaseURL = "postgres://maach:maach@localhost:5432/maach?sslmode=disable"
		cfg.DatabaseReadURL = cfg.DatabaseURL
		cfg.RedisURL = "redis://localhost:6379/0"
		cfg.AuthSecret = "dev-only-secret-never-use-outside-local-development"
		cfg.MetricsAddr = ""
		cfg.trustedProxyHopsSet = false
		if err := cfg.ValidateServe(); err != nil {
			t.Fatalf("rejected: %v", err)
		}
	})
}

func TestValidateWorker(t *testing.T) {
	// The worker signs nobody in and serves no HTTP: Redis is all it adds to
	// the database every command needs.
	worker := Config{RedisURL: "redis://localhost:6379/0", MediaBucket: "maach-media"}
	if err := worker.ValidateWorker(); err != nil {
		t.Errorf("a worker with Redis and its bucket rejected: %v", err)
	}
	if err := (Config{MediaBucket: "maach-media"}).ValidateWorker(); err == nil || !strings.Contains(err.Error(), "REDIS_URL") {
		t.Errorf("a worker without Redis: %v, want an error naming REDIS_URL", err)
	}
	// It tidies the bucket review photographs are kept in, and would
	// otherwise find out it has none at its first sweep.
	if err := (Config{RedisURL: "redis://localhost:6379/0"}).ValidateWorker(); err == nil || !strings.Contains(err.Error(), "S3_MEDIA_BUCKET") {
		t.Errorf("a worker without the media bucket: %v, want an error naming S3_MEDIA_BUCKET", err)
	}
	// In production it reaches Postgres and Redis over TLS like the server.
	worker.Env, worker.DatabaseURL, worker.MetricsAddr = EnvProduction, "postgres://maach@db.internal/maach?sslmode=verify-full", ":9100"
	if err := worker.ValidateWorker(); err == nil || !strings.Contains(err.Error(), "rediss://") {
		t.Errorf("a production worker on plain-text Redis: %v, want it refused", err)
	}
}

func TestWebPushSettings(t *testing.T) {
	worker := func(key, subject string) error {
		return Config{RedisURL: "redis://localhost:6379/0", MediaBucket: "maach-media", VAPIDPrivateKey: key, VAPIDSubject: subject}.ValidateWorker()
	}
	if cfg := (Config{}); cfg.PushEnabled() {
		t.Error("push is on with no key")
	}
	if cfg := (Config{VAPIDPrivateKey: "k"}); !cfg.PushEnabled() {
		t.Error("push is off with a key")
	}

	for _, subject := range []string{"mailto:ops@maach.example", "https://maach.example/contact"} {
		if err := worker("k", subject); err != nil {
			t.Errorf("subject %q rejected: %v", subject, err)
		}
	}
	for name, subject := range map[string]string{
		"missing":             "",
		"a bare address":      "ops@maach.example",
		"mailto with no host": "mailto:ops",
		"plain http":          "http://maach.example",
		"https with no host":  "https://",
	} {
		if err := worker("k", subject); err == nil || !strings.Contains(err.Error(), "VAPID_SUBJECT") {
			t.Errorf("a key with a subject that is %s: %v, want an error naming VAPID_SUBJECT", name, err)
		}
	}
	// A subject alone is a half-finished setup, most likely a lost secret.
	if err := worker("", "mailto:ops@maach.example"); err == nil || !strings.Contains(err.Error(), "VAPID_PRIVATE_KEY") {
		t.Errorf("a subject without a key: %v, want an error naming VAPID_PRIVATE_KEY", err)
	}

	t.Run("the server checks them too, and reads them from the environment", func(t *testing.T) {
		clearEnv(t)
		t.Setenv("MAACH_ENV", EnvDevelopment)
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("VAPID_PRIVATE_KEY", "k")
		t.Setenv("VAPID_SUBJECT", "ops@maach.example")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.VAPIDPrivateKey != "k" || cfg.VAPIDSubject != "ops@maach.example" {
			t.Errorf("loaded %+v", cfg)
		}
		if err := cfg.ValidateServe(); err == nil || !strings.Contains(err.Error(), "VAPID_SUBJECT") {
			t.Errorf("the server accepted a bad subject: %v", err)
		}
	})
}

func TestDatabasePools(t *testing.T) {
	load := func(t *testing.T, env map[string]string) (Config, error) {
		t.Helper()
		clearEnv(t)
		t.Setenv("MAACH_ENV", EnvDevelopment)
		t.Setenv("DATABASE_URL", "postgres://u:p@db/maach")
		for key, value := range env {
			t.Setenv(key, value)
		}
		return Load()
	}

	t.Run("sizes are taken from the environment", func(t *testing.T) {
		cfg, err := load(t, map[string]string{"DB_MAX_CONNS": "30", "DB_BROWSE_CONNS": "12", "DB_WORKER_CONNS": "4"})
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.DBMainConns != 30 || cfg.DBBrowseConns != 12 || cfg.DBWorkerConns != 4 {
			t.Fatalf("sizes = %d, %d, %d; want 30, 12, 4", cfg.DBMainConns, cfg.DBBrowseConns, cfg.DBWorkerConns)
		}
	})

	t.Run("a size that is not a sensible number is refused by name", func(t *testing.T) {
		for _, name := range []string{"DB_MAX_CONNS", "DB_BROWSE_CONNS", "DB_WORKER_CONNS"} {
			for _, bad := range []string{"0", "-3", "many", "201", "2.5"} {
				if _, err := load(t, map[string]string{name: bad}); err == nil || !strings.Contains(err.Error(), name) {
					t.Errorf("%s=%q: %v, want an error naming it", name, bad, err)
				}
			}
		}
	})

	t.Run("pooling is transaction or nothing", func(t *testing.T) {
		if _, err := load(t, map[string]string{"DATABASE_POOLING": "session"}); err == nil || !strings.Contains(err.Error(), "DATABASE_POOLING") {
			t.Errorf("DATABASE_POOLING=session: %v, want an error", err)
		}
		cfg, err := load(t, map[string]string{"DATABASE_POOLING": "transaction", "DATABASE_MIGRATE_URL": "postgres://u:p@primary/maach"})
		if err != nil || !cfg.Pooled() {
			t.Fatalf("Load: %v, pooled %v", err, cfg.Pooled())
		}
	})

	t.Run("migrations go where the application goes unless that is a pooler", func(t *testing.T) {
		cfg, err := load(t, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := cfg.MigrateURL(); err != nil || got != "postgres://u:p@db/maach" {
			t.Errorf("MigrateURL = %q, %v; want the database URL", got, err)
		}

		cfg, err = load(t, map[string]string{"DATABASE_MIGRATE_URL": "postgres://owner:p@primary/maach"})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := cfg.MigrateURL(); got != "postgres://owner:p@primary/maach" {
			t.Errorf("MigrateURL = %q, want the one given", got)
		}

		// Through a pooler the session lock a migration takes would be taken
		// on one server connection and released on another.
		cfg, err = load(t, map[string]string{"DATABASE_POOLING": "transaction"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cfg.MigrateURL(); err == nil || !strings.Contains(err.Error(), "DATABASE_MIGRATE_URL") {
			t.Errorf("MigrateURL behind a pooler with no direct URL: %v, want a refusal", err)
		}
	})

	t.Run("production wants the migration connection encrypted too", func(t *testing.T) {
		cfg := Config{
			Env: EnvProduction, DatabaseURL: "postgres://x/db?sslmode=require",
			DatabaseReadURL: "postgres://x/db?sslmode=require", DatabaseMigrateURL: "postgres://x/db",
			RedisURL: "rediss://r",
		}
		problems := cfg.transportProblems()
		if len(problems) != 1 || !strings.Contains(problems[0], "DATABASE_MIGRATE_URL") {
			t.Errorf("transportProblems = %v, want one about DATABASE_MIGRATE_URL", problems)
		}
	})
}
