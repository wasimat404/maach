// Package config loads process configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Environment names accepted in MAACH_ENV.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

// SMS providers accepted in SMS_PROVIDER.
const (
	SMSProviderMSG91 = "msg91"
	// SMSProviderSMTP delivers OTP messages to the local mail catcher from
	// docker-compose. It exists so that a developer can sign in without SMS
	// credentials, and is rejected in production.
	SMSProviderSMTP = "smtp"
)

// PoolingTransaction is the DATABASE_POOLING value for a pooler in transaction
// mode, such as PgBouncer.
const PoolingTransaction = "transaction"

// Pool sizes when nothing is set; internal/platform/db explains them. They are
// repeated here, not imported, so that this package stays free of the driver.
const (
	defaultDBMainConns   = 14
	defaultDBBrowseConns = 6
	defaultDBWorkerConns = 10
	maxDBPoolConns       = 200
)

// MinAuthSecretLen is the shortest AUTH_SECRET accepted (bytes).
const MinAuthSecretLen = 32

// DevSecretMarker appears in the AUTH_SECRET that the Makefile exports for local
// development. That value is public (it is in the repository), so production
// refuses to start with it.
const DevSecretMarker = "dev-only"

// publicSecretMarkers are what the signing secrets written down in this
// repository contain: the Makefile's, for a developer's machine, and the CI
// workflow's. Anyone can read both, and a token signed with either would be
// accepted by an API that ran with it.
var publicSecretMarkers = []string{DevSecretMarker, "ci-only"}

// defaultShutdownDelay is how long the server goes on serving in production
// after it has been told to stop and has started answering "not ready". It
// has to cover the time a load balancer takes to notice: an interval or two
// of its health check.
const defaultShutdownDelay = 5 * time.Second

// Config is everything the API process reads from the environment.
type Config struct {
	Env      string
	HTTPAddr string
	// MetricsAddr is where the process serves its metrics and the profiler
	// (METRICS_ADDR, such as ":9100"). It must not be an address customers
	// can reach. Empty, which a developer's machine may leave it, serves none.
	MetricsAddr string
	DatabaseURL string
	// DatabaseReadURL is where public browsing reads from: a read replica in
	// production. It defaults to DatabaseURL.
	DatabaseReadURL string
	// DatabaseMigrateURL is where `api migrate` connects. It defaults to
	// DatabaseURL, and must be given when that leads to a pooler: migrations
	// hold a session lock while they run, which a transaction pooler cannot
	// keep for them.
	DatabaseMigrateURL string
	// DatabasePooling says what DATABASE_URL and DATABASE_READ_URL lead to:
	// empty for Postgres itself, PoolingTransaction for a pooler in
	// transaction mode.
	DatabasePooling string
	// DBMainConns, DBBrowseConns and DBWorkerConns are the sizes of the pools:
	// the API's for everything, the API's for public browsing, and the
	// worker's (DB_MAX_CONNS, DB_BROWSE_CONNS, DB_WORKER_CONNS).
	DBMainConns   int
	DBBrowseConns int
	DBWorkerConns int
	RedisURL      string
	LogLevel      string

	// WebOrigin is the single browser origin allowed by CORS.
	WebOrigin string
	// AuthSecret keys access tokens and OTP hashes (separate keys are derived from it).
	AuthSecret string
	// TrustedProxyHops is how many reverse proxies sit in front of the API and
	// append to X-Forwarded-For (1 behind an AWS load balancer, 0 locally).
	TrustedProxyHops int
	// trustedProxyHopsSet records that the variable was given, zero included.
	trustedProxyHopsSet bool

	// ShutdownDelay is how long the server keeps serving after it is told to
	// stop (SHUTDOWN_DELAY, a duration such as "5s"). Nothing on a
	// developer's machine; defaultShutdownDelay in production.
	ShutdownDelay time.Duration

	// OTPMaxSendsPerMinute is the most sign-in codes sent in a minute to all
	// numbers together: the ceiling on what a flood of requests can cost.
	OTPMaxSendsPerMinute int

	SMSProvider        string
	MSG91BaseURL       string
	MSG91AuthKey       string
	MSG91OTPTemplateID string
	SMTPAddr           string

	// AWSRegion and KYCBucket locate the private bucket for vendor KYC documents.
	AWSRegion string
	KYCBucket string
	// MediaBucket is the private bucket for what customers upload to be shown:
	// the photographs of reviews. It is a bucket of its own so that nothing
	// meant to be seen ever shares a place, or a policy, with a store's papers.
	MediaBucket string
	// S3Endpoint overrides the S3 endpoint for LocalStack; empty means AWS.
	S3Endpoint string

	// VAPIDPrivateKey is this installation's Web Push identity; `api vapid-keys`
	// makes one. Without it the API offers no push and the worker sends none.
	VAPIDPrivateKey string
	// VAPIDSubject is whom a push service may contact about what we send: a
	// mailto: address or an https URL. Required with the key.
	VAPIDSubject string
}

// PushEnabled reports whether Web Push is set up.
func (c Config) PushEnabled() bool { return c.VAPIDPrivateKey != "" }

// pushProblems checks the two Web Push settings against each other. The key
// itself is parsed where it is used.
func (c Config) pushProblems() []string {
	switch {
	case c.VAPIDPrivateKey == "" && c.VAPIDSubject == "":
		return nil
	case c.VAPIDPrivateKey == "":
		return []string{"VAPID_SUBJECT is set but VAPID_PRIVATE_KEY is not"}
	}
	if u, err := url.Parse(c.VAPIDSubject); err == nil {
		address := u.Scheme == "mailto" && strings.Contains(u.Opaque, "@")
		site := u.Scheme == "https" && u.Host != ""
		if address || site {
			return nil
		}
	}
	return []string{"VAPID_SUBJECT must be a mailto: address or an https URL when VAPID_PRIVATE_KEY is set"}
}

// defaultOTPSendsPerMinute is 18,000 codes an hour: far more sign-ins than one
// city produces, and a bill that can be lived with if someone does hit it.
const defaultOTPSendsPerMinute = 300

// Load reads configuration from environment variables and checks what every
// command needs. Connection strings have no defaults on purpose: a process that
// starts against the wrong database is worse than one that refuses to start.
//
// MAACH_ENV has no default for the same reason. Development relaxes things
// production relies on (the refresh cookie without Secure, the repository's
// public signing secret, the mail catcher in place of SMS), so a deployment
// that forgot the variable must stop, not quietly run as development.
func Load() (Config, error) {
	cfg := Config{
		Env:         os.Getenv("MAACH_ENV"),
		HTTPAddr:    getenv("HTTP_ADDR", ":8080"),
		MetricsAddr: os.Getenv("METRICS_ADDR"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		// An unset replica is not an error: one database then does both jobs.
		DatabaseReadURL:    getenv("DATABASE_READ_URL", os.Getenv("DATABASE_URL")),
		DatabaseMigrateURL: os.Getenv("DATABASE_MIGRATE_URL"),
		DatabasePooling:    os.Getenv("DATABASE_POOLING"),
		RedisURL:           os.Getenv("REDIS_URL"),
		LogLevel:           getenv("LOG_LEVEL", "info"),

		WebOrigin:  strings.TrimRight(os.Getenv("WEB_ORIGIN"), "/"),
		AuthSecret: os.Getenv("AUTH_SECRET"),

		SMSProvider:        getenv("SMS_PROVIDER", SMSProviderMSG91),
		MSG91BaseURL:       strings.TrimRight(getenv("MSG91_BASE_URL", "https://control.msg91.com"), "/"),
		MSG91AuthKey:       os.Getenv("MSG91_AUTH_KEY"),
		MSG91OTPTemplateID: os.Getenv("MSG91_OTP_TEMPLATE_ID"),
		SMTPAddr:           getenv("SMTP_ADDR", "localhost:1025"),

		AWSRegion:   getenv("AWS_REGION", "ap-south-1"),
		KYCBucket:   os.Getenv("S3_KYC_BUCKET"),
		MediaBucket: os.Getenv("S3_MEDIA_BUCKET"),
		S3Endpoint:  strings.TrimRight(os.Getenv("S3_ENDPOINT"), "/"),

		VAPIDPrivateKey: os.Getenv("VAPID_PRIVATE_KEY"),
		VAPIDSubject:    os.Getenv("VAPID_SUBJECT"),
	}

	var problems []string
	if cfg.Env != EnvDevelopment && cfg.Env != EnvProduction {
		problems = append(problems, fmt.Sprintf("MAACH_ENV must be set to %q or %q, got %q", EnvDevelopment, EnvProduction, cfg.Env))
	}
	if cfg.DatabaseURL == "" {
		problems = append(problems, "DATABASE_URL is required")
	}
	if raw := os.Getenv("TRUSTED_PROXY_HOPS"); raw != "" {
		hops, err := strconv.Atoi(raw)
		if err != nil || hops < 0 {
			problems = append(problems, "TRUSTED_PROXY_HOPS must be a non-negative integer")
		}
		cfg.TrustedProxyHops = hops
		cfg.trustedProxyHopsSet = true
	}
	if cfg.Env == EnvProduction {
		cfg.ShutdownDelay = defaultShutdownDelay
	}
	if raw := os.Getenv("SHUTDOWN_DELAY"); raw != "" {
		delay, err := time.ParseDuration(raw)
		if err != nil || delay < 0 || delay > time.Minute {
			problems = append(problems, `SHUTDOWN_DELAY must be a duration between 0 and a minute, such as "5s"`)
		}
		cfg.ShutdownDelay = delay
	}
	if cfg.DatabasePooling != "" && cfg.DatabasePooling != PoolingTransaction {
		problems = append(problems, fmt.Sprintf("DATABASE_POOLING must be empty or %q, got %q", PoolingTransaction, cfg.DatabasePooling))
	}
	for _, pool := range []struct {
		name     string
		into     *int
		fallback int
	}{
		{"DB_MAX_CONNS", &cfg.DBMainConns, defaultDBMainConns},
		{"DB_BROWSE_CONNS", &cfg.DBBrowseConns, defaultDBBrowseConns},
		{"DB_WORKER_CONNS", &cfg.DBWorkerConns, defaultDBWorkerConns},
	} {
		*pool.into = pool.fallback
		raw := os.Getenv(pool.name)
		if raw == "" {
			continue
		}
		size, err := strconv.Atoi(raw)
		if err != nil || size < 1 || size > maxDBPoolConns {
			problems = append(problems, fmt.Sprintf("%s must be a whole number from 1 to %d", pool.name, maxDBPoolConns))
			continue
		}
		*pool.into = size
	}
	cfg.OTPMaxSendsPerMinute = defaultOTPSendsPerMinute
	if raw := os.Getenv("OTP_MAX_SENDS_PER_MINUTE"); raw != "" {
		sends, err := strconv.Atoi(raw)
		if err != nil || sends < 1 {
			problems = append(problems, "OTP_MAX_SENDS_PER_MINUTE must be a positive integer")
		}
		cfg.OTPMaxSendsPerMinute = sends
	}
	if len(problems) > 0 {
		return Config{}, errors.New("config: " + strings.Join(problems, "; "))
	}
	return cfg, nil
}

// ValidateServe checks the settings that only the HTTP server needs, so that
// `api migrate` can run with nothing but DATABASE_URL.
func (c Config) ValidateServe() error {
	var problems []string
	if c.RedisURL == "" {
		problems = append(problems, "REDIS_URL is required")
	}
	problems = append(problems, c.webOriginProblems()...)
	// Behind a proxy that is not counted, every client looks like the proxy:
	// they would all share one address's sign-in allowance, and one of them
	// could use it up for everybody. Zero is a fine answer; no answer is not.
	if c.Env == EnvProduction && !c.trustedProxyHopsSet {
		problems = append(problems, "TRUSTED_PROXY_HOPS must be set in production (0 if nothing of ours sits in front of the API)")
	}
	if len(c.AuthSecret) < MinAuthSecretLen {
		problems = append(problems, fmt.Sprintf("AUTH_SECRET must be at least %d characters", MinAuthSecretLen))
	}
	if c.Env == EnvProduction {
		for _, marker := range publicSecretMarkers {
			if strings.Contains(c.AuthSecret, marker) {
				problems = append(problems, "AUTH_SECRET is one of the secrets written in the repository, for local development and for CI; set a real one in production")
				break
			}
		}
	}
	problems = append(problems, c.transportProblems()...)
	problems = append(problems, c.metricsProblems()...)
	if c.KYCBucket == "" {
		problems = append(problems, "S3_KYC_BUCKET is required")
	}
	if c.MediaBucket == "" {
		problems = append(problems, "S3_MEDIA_BUCKET is required")
	}
	if c.MediaBucket != "" && c.MediaBucket == c.KYCBucket {
		problems = append(problems, "S3_MEDIA_BUCKET must not be the bucket that holds KYC documents")
	}
	if c.S3Endpoint != "" {
		if u, err := url.Parse(c.S3Endpoint); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			problems = append(problems, "S3_ENDPOINT must be a URL such as http://localhost:4566")
		}
	}
	switch c.SMSProvider {
	case SMSProviderMSG91:
		if c.MSG91AuthKey == "" || c.MSG91OTPTemplateID == "" {
			problems = append(problems, "MSG91_AUTH_KEY and MSG91_OTP_TEMPLATE_ID are required when SMS_PROVIDER=msg91")
		}
		// The auth key and every sign-in code travel to this address.
		if u, err := url.Parse(c.MSG91BaseURL); err != nil || u.Host == "" || (u.Scheme != "https" && c.Env == EnvProduction) {
			problems = append(problems, "MSG91_BASE_URL must be an https URL")
		}
	case SMSProviderSMTP:
		if c.Env == EnvProduction {
			problems = append(problems, "SMS_PROVIDER=smtp is a local development transport and is not allowed in production")
		}
	default:
		problems = append(problems, fmt.Sprintf("SMS_PROVIDER must be %q or %q, got %q", SMSProviderMSG91, SMSProviderSMTP, c.SMSProvider))
	}
	problems = append(problems, c.pushProblems()...)
	if len(problems) > 0 {
		return errors.New("config: " + strings.Join(problems, "; "))
	}
	return nil
}

// metricsProblems checks that a production process says where its numbers
// are served. One that serves none can be neither watched nor alerted on, and
// that is found out during the incident.
func (c Config) metricsProblems() []string {
	switch {
	case c.Env != EnvProduction:
		return nil
	case c.MetricsAddr == "":
		return []string{`METRICS_ADDR is required in production (such as ":9100", on a port the load balancer does not forward)`}
	case c.MetricsAddr == c.HTTPAddr:
		return []string{"METRICS_ADDR must not be the address customers are served on"}
	}
	return nil
}

// transportProblems checks that, in production, what crosses the network to
// Postgres and Redis is encrypted. Phone numbers, addresses, session hashes
// and sign-in code digests all travel those two connections.
//
// pgx's default when the URL says nothing is "prefer": it asks for TLS, does
// not verify who answered, and falls back to plain text without a word if
// refused. So the URL has to say, and say at least "require". A redis:// URL
// is plain text by definition.
func (c Config) transportProblems() []string {
	if c.Env != EnvProduction {
		return nil
	}
	var problems []string
	for name, raw := range map[string]string{
		"DATABASE_URL": c.DatabaseURL, "DATABASE_READ_URL": c.DatabaseReadURL, "DATABASE_MIGRATE_URL": c.DatabaseMigrateURL,
	} {
		if raw == "" {
			continue
		}
		u, err := url.Parse(raw)
		if err != nil {
			problems = append(problems, name+" must be a postgres:// URL")
			continue
		}
		switch u.Query().Get("sslmode") {
		case "require", "verify-ca", "verify-full":
		default:
			problems = append(problems, name+" must set sslmode to require, verify-ca or verify-full in production")
		}
	}
	if c.RedisURL != "" && !strings.HasPrefix(c.RedisURL, "rediss://") {
		problems = append(problems, "REDIS_URL must be a rediss:// (TLS) URL in production")
	}
	slices.Sort(problems)
	return problems
}

// webOriginProblems checks WEB_ORIGIN, the one browser origin CORS answers
// with credentials allowed. A pattern is refused outright: the CORS library
// would treat "https://*.example.com" as a wildcard, and any page on any
// matching host could then call the API as the person looking at it.
func (c Config) webOriginProblems() []string {
	u, err := url.Parse(c.WebOrigin)
	switch {
	case err != nil, u.Host == "", u.Path != "", u.RawQuery != "", u.Fragment != "", u.User != nil:
		return []string{"WEB_ORIGIN must be an origin such as https://app.example.com"}
	case strings.Contains(c.WebOrigin, "*"):
		return []string{"WEB_ORIGIN must be one exact origin, not a pattern"}
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && c.Env != EnvProduction:
		return nil
	case u.Scheme == "http":
		return []string{"WEB_ORIGIN must be https in production"}
	}
	return []string{"WEB_ORIGIN must be an origin such as https://app.example.com"}
}

// ValidateWorker checks the settings the background worker needs. It serves no
// HTTP and signs nobody in, so it needs far less than the server does.
func (c Config) ValidateWorker() error {
	var problems []string
	if c.RedisURL == "" {
		problems = append(problems, "REDIS_URL is required")
	}
	// The worker opens the media bucket to keep review photographs tidy; a
	// worker started without one would fail later, at the first sweep.
	if c.MediaBucket == "" {
		problems = append(problems, "S3_MEDIA_BUCKET is required")
	}
	problems = append(problems, c.transportProblems()...)
	problems = append(problems, c.metricsProblems()...)
	problems = append(problems, c.pushProblems()...)
	if len(problems) > 0 {
		return errors.New("config: " + strings.Join(problems, "; "))
	}
	return nil
}

// Pooled reports whether the database is reached through a transaction pooler.
func (c Config) Pooled() bool { return c.DatabasePooling == PoolingTransaction }

// MigrateURL is where migrations connect: straight to Postgres, always.
//
// Behind a pooler there is no guessing it. A migration run through one would
// take its lock on one server connection and release it on another, which
// releases nothing, and two releases started together would both migrate.
func (c Config) MigrateURL() (string, error) {
	switch {
	case c.DatabaseMigrateURL != "":
		return c.DatabaseMigrateURL, nil
	case c.Pooled():
		return "", errors.New("config: DATABASE_MIGRATE_URL is required when DATABASE_POOLING is set: migrations must connect to Postgres directly, not through the pooler")
	}
	return c.DatabaseURL, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
