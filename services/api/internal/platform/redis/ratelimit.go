package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Limiter is a fixed-window rate limiter backed by Redis, shared by every API pod.
type Limiter struct {
	client    *goredis.Client
	namespace string
}

// NewLimiter returns a limiter using the given client. namespace is put in
// front of every key, as with NewCache and for the same reason: the test
// suite shares one Redis, and some limits count everybody together. A
// deployment passes the empty string.
func NewLimiter(client *goredis.Client, namespace string) *Limiter {
	return &Limiter{client: client, namespace: namespace}
}

// Decision is the outcome of one Allow call.
type Decision struct {
	Allowed bool
	// RetryAfter is how long until the window resets; meaningful when !Allowed.
	RetryAfter time.Duration
}

// The increment and the expiry must be one atomic step: a counter that is
// incremented but never given a TTL would block its key forever.
var allowScript = goredis.NewScript(`
local count = redis.call('INCR', KEYS[1])
if count == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return {count, redis.call('PTTL', KEYS[1])}
`)

// Allow counts one event against key and reports whether it is within limit for
// the current window. The window starts at the first event.
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (Decision, error) {
	res, err := allowScript.Run(ctx, l.client, []string{l.namespace + "rl:" + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return Decision{}, fmt.Errorf("ratelimit: %w", err)
	}
	if len(res) != 2 {
		return Decision{}, fmt.Errorf("ratelimit: unexpected script result %v", res)
	}
	count, ttl := res[0], time.Duration(res[1])*time.Millisecond
	if count <= int64(limit) {
		return Decision{Allowed: true}, nil
	}
	if ttl < 0 {
		ttl = window
	}
	return Decision{Allowed: false, RetryAfter: ttl}, nil
}
