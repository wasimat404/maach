package config

import (
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	t.Run("defaults apply when only connection strings are set", func(t *testing.T) {
		t.Setenv("MAACH_ENV", "")
		t.Setenv("HTTP_ADDR", "")
		t.Setenv("LOG_LEVEL", "")
		t.Setenv("DATABASE_URL", "postgres://u:p@localhost/db")
		t.Setenv("REDIS_URL", "redis://localhost:6379/0")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		want := Config{
			Env:         EnvDevelopment,
			HTTPAddr:    ":8080",
			DatabaseURL: "postgres://u:p@localhost/db",
			RedisURL:    "redis://localhost:6379/0",
			LogLevel:    "info",
		}
		if cfg != want {
			t.Fatalf("got %+v, want %+v", cfg, want)
		}
	})

	t.Run("explicit values override defaults", func(t *testing.T) {
		t.Setenv("MAACH_ENV", EnvProduction)
		t.Setenv("HTTP_ADDR", ":9000")
		t.Setenv("LOG_LEVEL", "debug")
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("REDIS_URL", "redis://y")

		cfg, err := Load()
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if cfg.Env != EnvProduction || cfg.HTTPAddr != ":9000" || cfg.LogLevel != "debug" {
			t.Fatalf("overrides not applied: %+v", cfg)
		}
	})

	t.Run("missing connection strings and bad env are all reported", func(t *testing.T) {
		t.Setenv("MAACH_ENV", "staging")
		t.Setenv("DATABASE_URL", "")
		t.Setenv("REDIS_URL", "")

		_, err := Load()
		if err == nil {
			t.Fatal("expected an error")
		}
		for _, want := range []string{"MAACH_ENV", "DATABASE_URL", "REDIS_URL"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not mention %s", err, want)
			}
		}
	})
}
