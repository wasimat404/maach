package redis_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/redis"
)

type stall struct {
	Name  string `json:"name"`
	Fish  int    `json:"fish"`
	Empty []int  `json:"empty"`
}

func TestCacheGetSetDelete(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	key := uniqueKey(t)

	var got stall
	if found, err := cache.Get(ctx, key, &got); found || err != nil {
		t.Fatalf("empty cache: found=%v err=%v", found, err)
	}
	want := stall{Name: "Gariahat", Fish: 12}
	if err := cache.Set(ctx, key, want, time.Minute); err != nil {
		t.Fatal(err)
	}
	if found, err := cache.Get(ctx, key, &got); !found || err != nil || got.Name != want.Name || got.Fish != want.Fish {
		t.Fatalf("after Set: found=%v err=%v got=%+v", found, err, got)
	}
	if err := cache.Delete(ctx, key, uniqueKey(t)); err != nil {
		t.Fatalf("Delete (one present, one absent): %v", err)
	}
	if found, _ := cache.Get(ctx, key, &got); found {
		t.Fatal("key survived Delete")
	}
	if err := cache.Delete(ctx); err != nil {
		t.Fatalf("Delete of nothing: %v", err)
	}
}

func TestCacheExpiryIsJitteredButNeverLonger(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := dbtest.NewRedis(t)
	cache := redis.NewCache(client, "", zap.NewNop())

	const ttl = 30 * time.Second
	seen := map[time.Duration]bool{}
	for range 40 {
		key := uniqueKey(t)
		if err := cache.Set(ctx, key, 1, ttl); err != nil {
			t.Fatal(err)
		}
		left, err := client.PTTL(ctx, key).Result()
		if err != nil {
			t.Fatal(err)
		}
		// A little slack below for the time between SET and PTTL.
		if left > ttl || left < ttl*9/10-time.Second {
			t.Fatalf("expiry %v is outside %v..%v", left, ttl*9/10, ttl)
		}
		seen[left.Round(100*time.Millisecond)] = true
	}
	if len(seen) < 5 {
		t.Fatalf("40 keys got only %d distinct expiries; they would expire together", len(seen))
	}
}

func TestFetchLoadsOnceAndThenServesFromTheCache(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	key := uniqueKey(t)

	var loads atomic.Int32
	load := func(context.Context) (stall, error) {
		loads.Add(1)
		return stall{Name: "Lake Market", Fish: 7, Empty: []int{}}, nil
	}
	for i := range 3 {
		got, err := redis.Fetch(ctx, cache, key, time.Minute, load)
		if err != nil || got.Name != "Lake Market" || got.Fish != 7 {
			t.Fatalf("fetch %d = (%+v, %v)", i, got, err)
		}
		// An empty list must come back as an empty list, not as null, whether
		// the value was just loaded or read back from Redis.
		if got.Empty == nil {
			t.Fatalf("fetch %d lost the empty slice", i)
		}
	}
	if n := loads.Load(); n != 1 {
		t.Fatalf("load ran %d times, want 1", n)
	}

	if err := cache.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := redis.Fetch(ctx, cache, key, time.Minute, load); err != nil || loads.Load() != 2 {
		t.Fatalf("after Delete: err=%v loads=%d, want a second load", err, loads.Load())
	}
}

func TestFetchCollapsesConcurrentMisses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	key := uniqueKey(t)

	const callers = 50
	var loads atomic.Int32
	release := make(chan struct{})
	load := func(context.Context) (int, error) {
		loads.Add(1)
		<-release // hold the load open until every caller is waiting on it
		return 42, nil
	}

	var wg sync.WaitGroup
	results := make([]int, callers)
	errs := make([]error, callers)
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = redis.Fetch(ctx, cache, key, time.Minute, load)
		}()
	}
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	for i := range callers {
		if errs[i] != nil || results[i] != 42 {
			t.Fatalf("caller %d = (%d, %v)", i, results[i], errs[i])
		}
	}
	if n := loads.Load(); n != 1 {
		t.Fatalf("%d concurrent misses ran the load %d times, want 1", callers, n)
	}
}

func TestFetchDoesNotCacheFailures(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	key := uniqueKey(t)

	boom := errors.New("database is away")
	if _, err := redis.Fetch(ctx, cache, key, time.Minute, func(context.Context) (int, error) { return 0, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want the load's error", err)
	}
	got, err := redis.Fetch(ctx, cache, key, time.Minute, func(context.Context) (int, error) { return 7, nil })
	if err != nil || got != 7 {
		t.Fatalf("after a failed load: (%d, %v), want a fresh load to succeed", got, err)
	}
}

// One caller giving up must not fail the load for the others waiting on it.
func TestFetchLoadOutlivesTheCallerThatStartedIt(t *testing.T) {
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	key := uniqueKey(t)

	first, giveUp := context.WithCancel(context.Background())
	started := make(chan struct{})
	release := make(chan struct{})
	load := func(ctx context.Context) (int, error) {
		close(started)
		<-release
		return 9, ctx.Err()
	}

	firstDone := make(chan error, 1)
	go func() {
		_, err := redis.Fetch(first, cache, key, time.Minute, load)
		firstDone <- err
	}()
	<-started

	secondDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		got, err := redis.Fetch(ctx, cache, key, time.Minute, func(context.Context) (int, error) {
			return 0, errors.New("the second caller must join the first load, not start its own")
		})
		if err == nil && got != 9 {
			err = errors.New("second caller got the wrong value")
		}
		secondDone <- err
	}()
	time.Sleep(200 * time.Millisecond)

	giveUp()
	close(release)
	if err := <-secondDone; err != nil {
		t.Fatalf("second caller: %v", err)
	}
	// The caller that gave up still gets the value: the load it started
	// finished, and nothing is gained by throwing the answer away.
	if err := <-firstDone; err != nil {
		t.Fatalf("first caller: %v", err)
	}
}

func TestFetchStillAnswersWhenRedisIsDown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := redis.Open(ctx, dbtest.RedisURL(t))
	if err != nil {
		t.Fatal(err)
	}
	core, logs := observer.New(zap.WarnLevel)
	cache := redis.NewCache(client, "", zap.New(core))
	_ = client.Close() // every command now fails

	got, err := redis.Fetch(ctx, cache, uniqueKey(t), time.Minute, func(context.Context) (int, error) { return 5, nil })
	if err != nil || got != 5 {
		t.Fatalf("with Redis down: (%d, %v), want the loaded value", got, err)
	}
	if logs.FilterMessage("cache read failed, loading instead").Len() != 1 || logs.FilterMessage("cache write failed").Len() != 1 {
		t.Fatalf("expected one read warning and one write warning, got %v", logs.All())
	}
}

// A storefront key ends in what somebody searched for and the cell they are
// in. When a cache command fails, the log says what kind of key it was and no
// more.
func TestCacheFailuresDoNotLogTheWholeKey(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := redis.Open(ctx, dbtest.RedisURL(t))
	if err != nil {
		t.Fatal(err)
	}
	core, logs := observer.New(zap.WarnLevel)
	cache := redis.NewCache(client, "", zap.New(core))
	_ = client.Close()

	const key = "sf2:browse:tun9xk:someone's private search"
	if _, err := redis.Fetch(ctx, cache, key, time.Minute, func(context.Context) (int, error) { return 1, nil }); err != nil {
		t.Fatal(err)
	}
	if logs.Len() == 0 {
		t.Fatal("nothing was logged")
	}
	for _, entry := range logs.All() {
		line := entry.Message
		for name, value := range entry.ContextMap() {
			line += fmt.Sprintf(" %s=%v", name, value)
		}
		if strings.Contains(line, "tun9xk") || strings.Contains(line, "private search") {
			t.Errorf("the log carries the key: %s", line)
		}
		if entry.ContextMap()["kind"] != "sf2:browse" {
			t.Errorf("kind = %v, want sf2:browse", entry.ContextMap()["kind"])
		}
	}
}

// A value the caller does not want kept is returned and not stored, so the
// next request loads again.
func TestFetchIfStoresOnlyWhatIsWorthKeeping(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := dbtest.NewRedis(t)
	cache := redis.NewCache(client, "", zap.NewNop())
	found := func(n int) bool { return n > 0 }

	missing, loads := uniqueKey(t), 0
	for range 3 {
		got, err := redis.FetchIf(ctx, cache, missing, time.Minute, func(context.Context) (int, error) { loads++; return 0, nil }, found)
		if err != nil || got != 0 {
			t.Fatalf("got (%d, %v)", got, err)
		}
	}
	if n, err := client.Exists(ctx, missing).Result(); err != nil || n != 0 || loads != 3 {
		t.Fatalf("an unwanted value was stored: exists=%d loads=%d (%v)", n, loads, err)
	}

	present, loads := uniqueKey(t), 0
	for range 3 {
		got, err := redis.FetchIf(ctx, cache, present, time.Minute, func(context.Context) (int, error) { loads++; return 7, nil }, found)
		if err != nil || got != 7 {
			t.Fatalf("got (%d, %v)", got, err)
		}
	}
	if loads != 1 {
		t.Fatalf("a wanted value was loaded %d times, want once", loads)
	}
}

func TestCacheNamespacesDoNotSeeEachOther(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := dbtest.NewRedis(t)
	key := uniqueKey(t)
	one := redis.NewCache(client, "one:", zap.NewNop())
	two := redis.NewCache(client, "two:", zap.NewNop())

	if err := one.Set(ctx, key, "from one", time.Minute); err != nil {
		t.Fatal(err)
	}
	var got string
	if found, err := two.Get(ctx, key, &got); found || err != nil {
		t.Fatalf("namespace two read namespace one's entry: found=%v err=%v", found, err)
	}
	if err := two.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	if found, err := one.Get(ctx, key, &got); !found || err != nil || got != "from one" {
		t.Fatalf("namespace two deleted namespace one's entry: found=%v err=%v", found, err)
	}
	// The key really is stored under the namespace.
	if n, err := client.Exists(ctx, "one:"+key).Result(); err != nil || n != 1 {
		t.Fatalf("expected the entry at %q: exists=%d err=%v", "one:"+key, n, err)
	}
}
