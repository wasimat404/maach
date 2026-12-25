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

// Counting places that are held and may be given back is a different thing
// from counting events, and needs a different rule for what a refusal costs.
// Allow counts every call, refused ones included, which is right for "this
// many attempts": trying again while blocked must not help. A place that is
// given back when its holder is done would be poisoned by that: refused
// requests would push the count past the limit, and no amount of giving back
// would bring it under again before the window ran out.
var takeScript = goredis.NewScript(`
local held = tonumber(redis.call('GET', KEYS[1]) or '0')
if held >= tonumber(ARGV[1]) then
  return {0, redis.call('PTTL', KEYS[1])}
end
held = redis.call('INCR', KEYS[1])
if held == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
end
return {1, redis.call('PTTL', KEYS[1])}
`)

// Never below nothing, and never bringing back a key that has expired: a
// place given back after its window ended was already free.
var giveBackScript = goredis.NewScript(`
local held = tonumber(redis.call('GET', KEYS[1]) or '0')
if held > 0 then
  redis.call('DECR', KEYS[1])
end
return held
`)

// Take holds one of limit places under key and reports whether there was one
// to hold. A refusal holds nothing and costs nothing. Places not given back
// are all released together, window after the first of them was taken.
func (l *Limiter) Take(ctx context.Context, key string, limit int, window time.Duration) (Decision, error) {
	res, err := takeScript.Run(ctx, l.client, []string{l.namespace + "rl:" + key}, limit, window.Milliseconds()).Int64Slice()
	if err != nil {
		return Decision{}, fmt.Errorf("ratelimit: %w", err)
	}
	if len(res) != 2 {
		return Decision{}, fmt.Errorf("ratelimit: unexpected script result %v", res)
	}
	if res[0] == 1 {
		return Decision{Allowed: true}, nil
	}
	ttl := time.Duration(res[1]) * time.Millisecond
	if ttl < 0 {
		ttl = window
	}
	return Decision{Allowed: false, RetryAfter: ttl}, nil
}

// GiveBack releases one place held under key.
func (l *Limiter) GiveBack(ctx context.Context, key string) error {
	if err := giveBackScript.Run(ctx, l.client, []string{l.namespace + "rl:" + key}).Err(); err != nil {
		return fmt.Errorf("ratelimit: give back: %w", err)
	}
	return nil
}
