// Package config loads process configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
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

// MinAuthSecretLen is the shortest AUTH_SECRET accepted (bytes).
const MinAuthSecretLen = 32

// DevSecretMarker appears in the AUTH_SECRET that the Makefile exports for local
// development. That value is public (it is in the repository), so production
// refuses to start with it.
const DevSecretMarker = "dev-only"

// Config is everything the API process reads from the environment.
type Config struct {
	Env         string
	HTTPAddr    string
	DatabaseURL string
	// DatabaseReadURL is where public browsing reads from: a read replica in
	// production. It defaults to DatabaseURL.
	DatabaseReadURL string
	RedisURL        string
	LogLevel        string

	// WebOrigin is the single browser origin allowed by CORS.
	WebOrigin string
	// AuthSecret keys access tokens and OTP hashes (separate keys are derived from it).
	AuthSecret string
	// TrustedProxyHops is how many reverse proxies sit in front of the API and
	// append to X-Forwarded-For (1 behind an AWS load balancer, 0 locally).
	TrustedProxyHops int
	// trustedProxyHopsSet records that the variable was given, zero included.
	trustedProxyHopsSet bool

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
		DatabaseURL: os.Getenv("DATABASE_URL"),
		// An unset replica is not an error: one database then does both jobs.
		DatabaseReadURL: getenv("DATABASE_READ_URL", os.Getenv("DATABASE_URL")),
		RedisURL:        os.Getenv("REDIS_URL"),
		LogLevel:        getenv("LOG_LEVEL", "info"),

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
	if c.Env == EnvProduction && strings.Contains(c.AuthSecret, DevSecretMarker) {
		problems = append(problems, "AUTH_SECRET is the local development secret; set a real one in production")
	}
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
	problems = append(problems, c.pushProblems()...)
	if len(problems) > 0 {
		return errors.New("config: " + strings.Join(problems, "; "))
	}
	return nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
