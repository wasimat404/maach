// Package redis owns the Redis client used for OTPs, rate limits, caches and jobs.
package redis

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// How long the client waits on Redis before giving up on a command.
//
// The library's own defaults are five seconds to connect, three to read,
// three to write, four for a free connection and three retries of all of it:
// a Redis that has stopped answering held every request that touches it, and
// every request does, for upwards of twelve seconds. Nothing asked of Redis
// here is worth that. A healthy one answers in well under a millisecond, and
// what is asked of it is either optional (a cache, a throttle) or has to fail
// promptly so that the person can try again (a sign-in code).
const (
	dialTimeout  = time.Second
	replyTimeout = time.Second
	poolTimeout  = time.Second
	// One retry covers a connection the server closed while it sat idle.
	maxRetries = 1
)

// Open creates a client from a redis:// or rediss:// URL and verifies connectivity.
func Open(ctx context.Context, redisURL string) (*goredis.Client, error) {
	opts, err := goredis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("redis: parse url: %w", err)
	}
	opts.DialTimeout = dialTimeout
	opts.ReadTimeout = replyTimeout
	opts.WriteTimeout = replyTimeout
	opts.PoolTimeout = poolTimeout
	opts.MaxRetries = maxRetries
	// A caller's deadline counts too, whichever comes first.
	opts.ContextTimeoutEnabled = true

	client := goredis.NewClient(opts)
	client.AddHook(newBreaker(breakAfter, breakFor, time.Now))
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis: ping: %w", err)
	}
	return client, nil
}

// ErrUnreachable is what a command fails with while the client has given up
// on Redis for the moment (see breaker).
var ErrUnreachable error = unreachableError{}

type unreachableError struct{}

func (unreachableError) Error() string { return "redis: not answering; not asked" }

// Unavailable marks the error as the kind a request should be answered
// "try again in a moment" for (see httpx.WriteInternal): what needed Redis
// could not be done, and nothing about the request was wrong.
func (unreachableError) Unavailable() bool { return true }

const (
	// breakAfter is how many commands in a row have to fail to reach Redis
	// before the client stops asking.
	breakAfter = 3
	// breakFor is how long it then goes without asking.
	breakFor = 2 * time.Second
)

// breaker stops the client waiting on a Redis that is not there.
//
// A timeout bounds one command. Every request makes at least one, the
// throttle's, so with Redis gone every request would still wait out a
// timeout before carrying on without it. After a few failures in a row the
// breaker fails commands at once instead, for a couple of seconds, and then
// lets one through to see whether Redis is back. Callers already treat a
// failed command as "do without"; this only makes the answer immediate.
//
// Only failing to reach Redis counts: a timeout, a refused or dropped
// connection. A reply that happens to be an error (a wrong type, a script
// that raised) is Redis working.
type breaker struct {
	after int
	rest  time.Duration
	now   func() time.Time

	mu       sync.Mutex
	failures int
	// until is when the next command may be tried; zero while closed.
	until time.Time
}

func newBreaker(after int, rest time.Duration, now func() time.Time) *breaker {
	return &breaker{after: after, rest: rest, now: now}
}

// allow reports whether a command may be sent. While the breaker is open it
// lets one through each time the rest period ends and holds the others back
// for another period, so a Redis that is still down costs one caller a
// timeout every couple of seconds and nobody else anything.
func (b *breaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.until.IsZero() {
		return true
	}
	if now := b.now(); !now.Before(b.until) {
		b.until = now.Add(b.rest)
		return true
	}
	return false
}

func (b *breaker) record(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !unreachable(err) {
		b.failures, b.until = 0, time.Time{}
		return
	}
	if b.failures++; b.failures >= b.after {
		b.until = b.now().Add(b.rest)
	}
}

// unreachable reports whether err means Redis could not be reached, as
// opposed to having answered.
func unreachable(err error) bool {
	if err == nil || errors.Is(err, goredis.Nil) {
		return false
	}
	// The caller going away is not Redis's doing.
	if errors.Is(err, context.Canceled) {
		return false
	}
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, goredis.ErrClosed) ||
		errors.Is(err, goredis.ErrPoolTimeout) || errors.Is(err, net.ErrClosed)
}

// DialHook, ProcessHook and ProcessPipelineHook make breaker a go-redis hook.
// Dialling is left alone: it happens inside a command, which is where the
// failure is counted.
func (b *breaker) DialHook(next goredis.DialHook) goredis.DialHook { return next }

func (b *breaker) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		if !b.allow() {
			cmd.SetErr(ErrUnreachable)
			return ErrUnreachable
		}
		err := next(ctx, cmd)
		b.record(err)
		return err
	}
}

func (b *breaker) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []goredis.Cmder) error {
		if !b.allow() {
			for _, cmd := range cmds {
				cmd.SetErr(ErrUnreachable)
			}
			return ErrUnreachable
		}
		err := next(ctx, cmds)
		b.record(err)
		return err
	}
}
