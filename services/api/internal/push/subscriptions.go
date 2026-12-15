package push

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"maach/services/api/internal/dbgen"
)

// MaxSubscriptionsPerUser is how many browsers one person can be notified on.
// Subscribing on one more forgets the one heard from longest ago.
const MaxSubscriptionsPerUser = 10

// DefaultHosts are the push services of the browsers that implement Web Push.
// An entry that starts with a dot matches any host ending in it.
//
// The list has to be kept up: a browser whose push service is missing from it
// cannot switch notifications on. Chromium names its two hosts in
// components/push_messaging/push_messaging_constants.cc.
var DefaultHosts = []string{
	"fcm.googleapis.com",                // Chrome, Edge on Android, Samsung Internet, Opera, Brave
	"jmt17.google.com",                  // Chrome's pre-release channels and Chrome for Testing
	"updates.push.services.mozilla.com", // Firefox
	".notify.windows.com",               // Edge on Windows
	".push.apple.com",                   // Safari
}

var (
	// ErrEndpointNotAllowed means the endpoint is not at a known push service.
	ErrEndpointNotAllowed = errors.New("push: endpoint is not at a known push service")
	// ErrInvalidKeys means the subscription's keys are not what a browser makes.
	ErrInvalidKeys = errors.New("push: subscription keys are not valid")
)

// Subscription is what a browser's PushSubscription holds.
type Subscription struct {
	Endpoint string
	P256dh   string
	Auth     string
}

// Subscriptions records which browsers each person is notified on.
type Subscriptions struct {
	pool  *pgxpool.Pool
	q     *dbgen.Queries
	keys  Keys
	hosts []string
}

// NewSubscriptions returns the store of subscriptions made against keys.
// hosts lists the push services an endpoint may be at; nil means DefaultHosts.
func NewSubscriptions(pool *pgxpool.Pool, keys Keys, hosts []string) *Subscriptions {
	if hosts == nil {
		hosts = DefaultHosts
	}
	return &Subscriptions{pool: pool, q: dbgen.New(pool), keys: keys, hosts: hosts}
}

// PublicKey is what a browser must subscribe with.
func (s *Subscriptions) PublicKey() string { return s.keys.Public }

// Add records that userID is to be notified on a browser. A browser that
// subscribes again is updated, and one that someone else had been signed in
// on becomes this person's.
func (s *Subscriptions) Add(ctx context.Context, userID uuid.UUID, sub Subscription, userAgent string) error {
	// The endpoint is a URL we will later send requests to, supplied by a
	// client. Holding it to the handful of real push services keeps the
	// worker from being pointed at an address inside our own network.
	if !s.allowed(sub.Endpoint) {
		return ErrEndpointNotAllowed
	}
	p256dh, auth, err := normaliseKeys(sub.P256dh, sub.Auth)
	if err != nil {
		return err
	}
	var agent *string
	if userAgent = strings.TrimSpace(userAgent); userAgent != "" {
		if r := []rune(userAgent); len(r) > 400 {
			userAgent = string(r[:400])
		}
		agent = &userAgent
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.UpsertPushSubscription(ctx, dbgen.UpsertPushSubscriptionParams{
			UserID: userID, Endpoint: sub.Endpoint, P256dh: p256dh, Auth: auth, UserAgent: agent,
		}); err != nil {
			return err
		}
		return q.TrimPushSubscriptions(ctx, dbgen.TrimPushSubscriptionsParams{UserID: userID, Keep: MaxSubscriptionsPerUser})
	})
	if err != nil {
		return fmt.Errorf("push: subscribe: %w", err)
	}
	return nil
}

// Remove forgets one of userID's browsers. Removing one that is not there is
// not an error: the caller wanted it gone and it is.
func (s *Subscriptions) Remove(ctx context.Context, userID uuid.UUID, endpoint string) error {
	if _, err := s.q.DeletePushSubscription(ctx, dbgen.DeletePushSubscriptionParams{UserID: userID, Endpoint: endpoint}); err != nil {
		return fmt.Errorf("push: unsubscribe: %w", err)
	}
	return nil
}

// allowed reports whether endpoint is an https URL at one of the push
// services. The comparison is with the URL's host as written, port and all,
// so a known host on an unusual port is refused too.
func (s *Subscriptions) allowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" {
		return false
	}
	host := strings.ToLower(u.Host)
	for _, h := range s.hosts {
		if host == h {
			return true
		}
		if strings.HasPrefix(h, ".") && strings.HasSuffix(host, h) {
			return true
		}
	}
	return false
}

// normaliseKeys checks that the two keys are what a browser generates, a
// point on P-256 and 16 random bytes, and returns them as unpadded base64url.
// Catching a bad key here means it is refused once, at the door, rather than
// failing every send later.
func normaliseKeys(p256dh, auth string) (string, string, error) {
	point, err := decodeKey(p256dh)
	if err != nil {
		return "", "", ErrInvalidKeys
	}
	// NewPublicKey takes only the 65-byte uncompressed form, and only a point
	// that is on the curve.
	if _, err := ecdh.P256().NewPublicKey(point); err != nil {
		return "", "", ErrInvalidKeys
	}
	secret, err := decodeKey(auth)
	if err != nil || len(secret) != 16 {
		return "", "", ErrInvalidKeys
	}
	return base64.RawURLEncoding.EncodeToString(point), base64.RawURLEncoding.EncodeToString(secret), nil
}

// decodeKey reads base64url with or without padding. Browsers produce it
// unpadded; a client that built the request by hand may not have.
func decodeKey(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}
