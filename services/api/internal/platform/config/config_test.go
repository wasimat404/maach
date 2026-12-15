package config

import (
	"strings"
	"testing"
)

// clearEnv blanks every variable Load reads so the developer's shell cannot leak in.
func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"MAACH_ENV", "HTTP_ADDR", "DATABASE_URL", "DATABASE_READ_URL", "REDIS_URL", "LOG_LEVEL", "WEB_ORIGIN", "AUTH_SECRET",
		"TRUSTED_PROXY_HOPS", "SMS_PROVIDER", "MSG91_BASE_URL", "MSG91_AUTH_KEY", "MSG91_OTP_TEMPLATE_ID", "SMTP_ADDR",
		"AWS_REGION", "S3_KYC_BUCKET", "S3_ENDPOINT", "VAPID_PRIVATE_KEY", "VAPID_SUBJECT",
	} {
		t.Setenv(key, "")
	}
}

func TestLoad(t *testing.T) {
	t.Run("defaults apply when only the database is set", func(t *testing.T) {
		clearEnv(t)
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

func TestValidateServe(t *testing.T) {
	valid := Config{
		Env:                EnvProduction,
		RedisURL:           "redis://localhost:6379/0",
		WebOrigin:          "https://app.maach.example",
		AuthSecret:         strings.Repeat("k", MinAuthSecretLen),
		SMSProvider:        SMSProviderMSG91,
		MSG91AuthKey:       "key",
		MSG91OTPTemplateID: "tmpl",
		KYCBucket:          "maach-kyc",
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
		{"short secret", func(c *Config) { c.AuthSecret = "too-short" }, "AUTH_SECRET"},
		{"the public development secret is refused in production", func(c *Config) {
			c.AuthSecret = "dev-only-secret-never-use-outside-local-development"
		}, "local development secret"},
		{"msg91 needs its key", func(c *Config) { c.MSG91AuthKey = "" }, "MSG91_AUTH_KEY"},
		{"msg91 needs its template", func(c *Config) { c.MSG91OTPTemplateID = "" }, "MSG91_OTP_TEMPLATE_ID"},
		{"kyc bucket is required", func(c *Config) { c.KYCBucket = "" }, "S3_KYC_BUCKET"},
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
}

func TestValidateWorker(t *testing.T) {
	// The worker signs nobody in and serves no HTTP: Redis is all it adds to
	// the database every command needs.
	if err := (Config{RedisURL: "redis://localhost:6379/0"}).ValidateWorker(); err != nil {
		t.Errorf("a worker with Redis rejected: %v", err)
	}
	if err := (Config{}).ValidateWorker(); err == nil || !strings.Contains(err.Error(), "REDIS_URL") {
		t.Errorf("a worker without Redis: %v, want an error naming REDIS_URL", err)
	}
}

func TestWebPushSettings(t *testing.T) {
	worker := func(key, subject string) error {
		return Config{RedisURL: "redis://localhost:6379/0", VAPIDPrivateKey: key, VAPIDSubject: subject}.ValidateWorker()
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
