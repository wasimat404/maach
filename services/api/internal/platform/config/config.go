// Package config loads process configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// Environment names accepted in MAACH_ENV.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

// Config is everything the API process needs to start.
type Config struct {
	Env         string
	HTTPAddr    string
	DatabaseURL string
	RedisURL    string
	LogLevel    string
}

// Load reads configuration from environment variables. Connection strings have no
// defaults on purpose: a process that starts against the wrong database is worse
// than one that refuses to start.
func Load() (Config, error) {
	cfg := Config{
		Env:         getenv("MAACH_ENV", EnvDevelopment),
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		RedisURL:    os.Getenv("REDIS_URL"),
		LogLevel:    getenv("LOG_LEVEL", "info"),
	}

	var problems []string
	if cfg.Env != EnvDevelopment && cfg.Env != EnvProduction {
		problems = append(problems, fmt.Sprintf("MAACH_ENV must be %q or %q, got %q", EnvDevelopment, EnvProduction, cfg.Env))
	}
	if cfg.DatabaseURL == "" {
		problems = append(problems, "DATABASE_URL is required")
	}
	if cfg.RedisURL == "" {
		problems = append(problems, "REDIS_URL is required")
	}
	if len(problems) > 0 {
		return Config{}, errors.New("config: " + strings.Join(problems, "; "))
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
