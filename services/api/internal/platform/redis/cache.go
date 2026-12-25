package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

// Cache stores JSON documents under string keys with an expiry. It is shared
// by every API pod, so one pod's load of a popular key serves all of them.
type Cache struct {
	client    *goredis.Client
	namespace string
	log       *zap.Logger
	// loads collapses concurrent loads of one key within this pod into one.
	loads singleflight.Group
	// missed, when set, is called between a request finding a key absent and
	// its joining the load for it. Nothing sets it but a test, which uses it
	// to stand in for another request's load finishing in that gap.
	missed func(key string)
}

// NewCache returns a cache using the given client.
//
// namespace is put in front of every key. Processes that share a Redis but not
// a database must not read each other's entries, and a namespace each is how
// they are kept apart: the test suite runs that way, one database per test.
// A deployment with its own Redis passes the empty string.
func NewCache(client *goredis.Client, namespace string, log *zap.Logger) *Cache {
	return &Cache{client: client, namespace: namespace, log: log}
}

// loadTimeout bounds one load. It is the database statement timeout plus room
// to write the result back.
const loadTimeout = 6 * time.Second

// Fetch returns the document at key. If it is not cached, Fetch calls load,
// stores what it returns for about ttl, and returns that.
//
// When many requests miss the same key at once, load runs once and they all
// get its result; without that, the expiry of a popular key would turn into as
// many database queries as there are requests in flight. The result is shared,
// so callers must not modify it.
//
// The cache is an optimisation, never a dependency: if Redis cannot be read or
// written, the failure is logged and the caller still gets a loaded value.
func Fetch[T any](ctx context.Context, c *Cache, key string, ttl time.Duration, load func(context.Context) (T, error)) (T, error) {
	return FetchIf(ctx, c, key, ttl, load, func(T) bool { return true })
}

// FetchIf is Fetch, except that a loaded value is only stored when keep says
// so. It is for keys an outsider chooses: storing an answer for every key
// that names nothing would let anyone fill the cache with as many entries as
// they can think of names.
func FetchIf[T any](
	ctx context.Context, c *Cache, key string, ttl time.Duration,
	load func(context.Context) (T, error), keep func(T) bool,
) (T, error) {
	var cached T
	found, err := c.Get(ctx, key, &cached)
	if err != nil {
		c.log.Warn("cache read failed, loading instead", zap.String("kind", kind(key)), zap.Error(err))
	} else if found {
		return cached, nil
	}

	if c.missed != nil {
		c.missed(key)
	}

	v, err, _ := c.loads.Do(key, func() (any, error) {
		// The load serves every request waiting on this key, so it must not die
		// because the one request that happened to start it went away.
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadTimeout)
		defer cancel()

		// Look once more before loading. A request reads the cache, finds
		// nothing, and only then joins the load; if an earlier load finished
		// in between, there is no load left to join and this request would
		// start a second one for a value that has just been stored. Under a
		// rush on a key that has expired, that is the moment there are most
		// such requests. The second look costs one read on a miss and saves
		// the query.
		var stored T
		if found, err := c.Get(loadCtx, key, &stored); err == nil && found {
			return stored, nil
		}

		loaded, err := load(loadCtx)
		if err != nil {
			return nil, err
		}
		if !keep(loaded) {
			return loaded, nil
		}
		if err := c.Set(loadCtx, key, loaded, ttl); err != nil {
			c.log.Warn("cache write failed", zap.String("kind", kind(key)), zap.Error(err))
		}
		return loaded, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return v.(T), nil
}

// kind is the part of a key that says what sort of thing it holds, which is
// all of it that may be logged. The rest of a storefront key is what somebody
// searched for and roughly where they are.
func kind(key string) string {
	first := strings.IndexByte(key, ':')
	if first < 0 {
		return key
	}
	if second := strings.IndexByte(key[first+1:], ':'); second >= 0 {
		return key[:first+1+second]
	}
	return key[:first]
}

// Get reads the document at key into dst. It reports false, with no error,
// when the key is absent or has expired.
func (c *Cache) Get(ctx context.Context, key string, dst any) (bool, error) {
	raw, err := c.client.Get(ctx, c.namespace+key).Bytes()
	if errors.Is(err, goredis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cache: get %s: %w", kind(key), err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return false, fmt.Errorf("cache: decode %s: %w", kind(key), err)
	}
	return true, nil
}

// Set stores v at key for about ttl.
//
// The expiry is shortened by up to a tenth, at random. Keys written together,
// after a deploy or a Redis restart, would otherwise all expire in the same
// instant and send their reloads to the database together.
func (c *Cache) Set(ctx context.Context, key string, v any, ttl time.Duration) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("cache: encode %s: %w", kind(key), err)
	}
	ttl -= time.Duration(rand.Int64N(int64(ttl)/10 + 1)) //nolint:gosec // spreading expiries, not keeping a secret
	if err := c.client.Set(ctx, c.namespace+key, raw, ttl).Err(); err != nil {
		return fmt.Errorf("cache: set %s: %w", kind(key), err)
	}
	return nil
}

// Delete removes keys. Removing a key that is not there is not an error.
func (c *Cache) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}
	namespaced := make([]string, len(keys))
	for i, key := range keys {
		namespaced[i] = c.namespace + key
	}
	if err := c.client.Del(ctx, namespaced...).Err(); err != nil {
		return fmt.Errorf("cache: delete: %w", err)
	}
	return nil
}
