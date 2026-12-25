package redis

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Local keeps decoded documents in this process, in front of the ones Cache
// keeps in Redis.
//
// Redis alone makes a pod pay for every read of a document: a round trip, the
// bytes over the network, and the decoding. For a document every request in a
// neighbourhood reads, that is the same megabyte fetched and decoded hundreds
// of times a second to be read and thrown away. A pod that keeps the decoded
// value pays once per lifetime of the document.
//
// A document is good until a moment that is written inside it when it is
// loaded (see stamped). Redis drops it then and so does every pod's Local,
// however late the pod picked it up, so keeping a copy here does not make
// anything staler than the one lifetime it was given.
//
// There is one exception, and it is deliberate. When a document has run out
// and cannot be had again, because the database behind it is not answering,
// the copy that ran out is served for a few minutes more (staleFor). A list
// of shops that is two minutes old is a better thing to show someone than an
// error, and nothing can be bought on the strength of it: an order reads the
// database, and with the database away there are no orders.
//
// It holds at most a fixed number of documents. That is a ceiling on memory
// for keys nobody could have predicted, not a tuning knob: size it to hold
// everything there is and it never evicts.
type Local[T any] struct {
	mu      sync.RWMutex
	entries map[string]localEntry[T]
	limit   int
}

type localEntry[T any] struct {
	value T
	until time.Time
}

// NewLocal returns a store for at most limit documents.
func NewLocal[T any](limit int) *Local[T] {
	return &Local[T]{entries: make(map[string]localEntry[T]), limit: limit}
}

// Clear forgets everything. A document changed in the database is then read
// afresh on the next request, as it would be once its lifetime ran out.
func (l *Local[T]) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.entries)
}

// Len is how many documents are held, run out or not.
func (l *Local[T]) Len() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.entries)
}

// Drop forgets one document.
func (l *Local[T]) Drop(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, key)
}

func (l *Local[T]) get(key string) (T, bool) {
	l.mu.RLock()
	entry, ok := l.entries[key]
	l.mu.RUnlock()
	if !ok || !time.Now().Before(entry.until) {
		var zero T
		return zero, false
	}
	return entry.value, true
}

// staleFor is how long past its end a document may still be served when it
// cannot be loaded again.
const staleFor = 5 * time.Minute

// stale returns a document that has run out, if it is still held and ran out
// no longer than staleFor ago.
func (l *Local[T]) stale(key string) (T, bool) {
	l.mu.RLock()
	entry, ok := l.entries[key]
	l.mu.RUnlock()
	if !ok || time.Since(entry.until) > staleFor {
		var zero T
		return zero, false
	}
	return entry.value, true
}

func (l *Local[T]) put(key string, value T, until time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, replacing := l.entries[key]; !replacing && len(l.entries) >= l.limit {
		l.makeRoom()
	}
	l.entries[key] = localEntry[T]{value: value, until: until}
}

// makeRoom is called with the store full. What has run out goes first. If
// that frees nothing, a tenth of what is left goes, whichever tenth the map
// hands over: every document here can be had again from Redis, so choosing
// well is not worth keeping an order for.
func (l *Local[T]) makeRoom() {
	now := time.Now()
	for key, entry := range l.entries {
		if !now.Before(entry.until) {
			delete(l.entries, key)
		}
	}
	if len(l.entries) < l.limit {
		return
	}
	spare := l.limit / 10
	for key := range l.entries {
		if spare <= 0 {
			break
		}
		delete(l.entries, key)
		spare--
	}
}

// stamped is a document as FetchMany stores it in Redis: the value, and the
// moment it stops being good, in Unix milliseconds. A pod that reads it a
// second before then keeps it for a second, not for a whole new lifetime.
type stamped[T any] struct {
	Until int64 `json:"until"`
	Value T     `json:"v"`
}

// FetchLocal is Fetch with this process's own copy tried first.
func FetchLocal[T any](
	ctx context.Context, c *Cache, local *Local[T], key string, ttl time.Duration,
	load func(context.Context) (T, error),
) (T, error) {
	got, err := FetchMany(ctx, c, local, key, []string{key}, ttl, func(ctx context.Context, _ []string) (map[string]T, error) {
		value, err := load(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]T{key: value}, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return got[key], nil
}

// FetchMany returns the documents at keys. Each comes from this process if it
// is held here, from Redis if another pod has loaded it, and otherwise from
// load, which is given the keys nobody has and is called once for all of them.
// A key that load's answer leaves out is taken to hold the zero value, and is
// remembered as that.
//
// flight names the work, for collapsing: requests that arrive with the same
// flight while one of them is fetching wait for it instead of fetching too.
// Callers that pass the same flight should pass the same keys, which is what
// makes one request's fetch useful to the rest. If it turns out not to be,
// nothing is wrong; the request that is still short fetches for itself.
//
// The values are shared between requests. Callers must not modify them.
//
// Like Fetch, this never fails for Redis's sake: a failed read is a miss and a
// failed write is logged, and either way the caller gets what load returned.
func FetchMany[T any](
	ctx context.Context, c *Cache, local *Local[T], flight string, keys []string, ttl time.Duration,
	load func(ctx context.Context, missing []string) (map[string]T, error),
) (map[string]T, error) {
	found := make(map[string]T, len(keys))
	short := func() []string {
		var missing []string
		for _, key := range keys {
			if _, have := found[key]; have {
				continue
			}
			if value, held := local.get(key); held {
				found[key] = value
			} else {
				missing = append(missing, key)
			}
		}
		return missing
	}

	// Once behind whoever is already fetching, then once for ourselves. The
	// second pass only happens when the first fetch was for other keys than
	// ours, or its documents ran out before we read them.
	for pass := 0; ; pass++ {
		missing := short()
		if len(missing) == 0 {
			return found, nil
		}
		fetch := func() (any, error) {
			// The fetch serves every request waiting on it, so it must not
			// die because the one that started it went away.
			fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadTimeout)
			defer cancel()
			return fetchMissing(fetchCtx, c, local, missing, ttl, load)
		}
		var (
			got any
			err error
		)
		if pass == 0 {
			got, err, _ = c.loads.Do("many:"+flight, fetch)
		} else {
			got, err = fetch()
		}
		if err != nil {
			// What could not be loaded may still be held from before.
			for _, key := range missing {
				old, held := local.stale(key)
				if !held {
					return nil, err
				}
				found[key] = old
			}
			c.log.Warn("could not load; serving what was read before", zap.String("kind", kind(missing[0])), zap.Int("documents", len(missing)), zap.Error(err))
			return found, nil
		}
		for key, value := range got.(map[string]T) {
			found[key] = value
		}
		if pass > 0 {
			return found, nil
		}
	}
}

// fetchMissing gets the documents at keys from Redis, loads the ones Redis
// does not have, and leaves all of them in local and the loaded ones in Redis.
func fetchMissing[T any](
	ctx context.Context, c *Cache, local *Local[T], keys []string, ttl time.Duration,
	load func(ctx context.Context, missing []string) (map[string]T, error),
) (map[string]T, error) {
	got := make(map[string]T, len(keys))
	now := time.Now()

	names := make([]string, len(keys))
	for i, key := range keys {
		names[i] = c.namespace + key
	}
	var unloaded []string
	raw, err := c.client.MGet(ctx, names...).Result()
	if err != nil {
		c.log.Warn("cache read failed, loading instead", zap.String("kind", kind(keys[0])), zap.Error(err))
		unloaded = keys
	} else {
		for i, key := range keys {
			text, present := raw[i].(string)
			if !present {
				unloaded = append(unloaded, key)
				continue
			}
			var doc stamped[T]
			if err := json.Unmarshal([]byte(text), &doc); err != nil || !now.Before(time.UnixMilli(doc.Until)) {
				// Unreadable, or good for no time at all: as if it were not there.
				unloaded = append(unloaded, key)
				continue
			}
			got[key] = doc.Value
			local.put(key, doc.Value, time.UnixMilli(doc.Until))
		}
	}
	if len(unloaded) == 0 {
		return got, nil
	}

	loaded, err := load(ctx, unloaded)
	if err != nil {
		return nil, err
	}
	// Shortened by up to a tenth, at random, for the reason Set gives. What
	// one fetch loads runs out together, and is loaded together again by one
	// call; it is the fetches that must not all fall due in the same second.
	lifetime := ttl - time.Duration(rand.Int64N(int64(ttl)/10+1)) //nolint:gosec // spreading expiries, not keeping a secret
	until := time.Now().Add(lifetime)
	writes := c.client.Pipeline()
	for _, key := range unloaded {
		value := loaded[key]
		got[key] = value
		local.put(key, value, until)
		if text, err := json.Marshal(stamped[T]{Until: until.UnixMilli(), Value: value}); err != nil {
			c.log.Warn("cache encode failed", zap.String("kind", kind(key)), zap.Error(err))
		} else {
			writes.Set(ctx, c.namespace+key, text, lifetime)
		}
	}
	if _, err := writes.Exec(ctx); err != nil {
		c.log.Warn("cache write failed", zap.String("kind", kind(unloaded[0])), zap.Error(err))
	}
	return got, nil
}
