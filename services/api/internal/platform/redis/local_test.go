package redis_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/redis"
)

// counted returns a loader that answers every key it is asked for with
// "<key>!" and records what it was asked.
func counted() (load func(context.Context, []string) (map[string]string, error), calls *atomic.Int32, asked *[]string) {
	calls, asked = new(atomic.Int32), new([]string)
	var mu sync.Mutex
	return func(_ context.Context, missing []string) (map[string]string, error) {
		calls.Add(1)
		mu.Lock()
		*asked = append(*asked, missing...)
		mu.Unlock()
		out := make(map[string]string, len(missing))
		for _, key := range missing {
			out[key] = key + "!"
		}
		return out, nil
	}, calls, asked
}

// A pod that has a document does not go back to Redis for it: the document is
// still served after Redis has lost it, until its lifetime runs out.
func TestALocalCopyIsServedWithoutRedis(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	local := redis.NewLocal[stall](10)
	key := uniqueKey(t)

	var loads atomic.Int32
	load := func(context.Context) (stall, error) {
		loads.Add(1)
		return stall{Name: "Lake Market", Fish: 7, Empty: []int{}}, nil
	}
	if _, err := redis.FetchLocal(ctx, cache, local, key, time.Minute, load); err != nil {
		t.Fatal(err)
	}
	if err := cache.Delete(ctx, key); err != nil {
		t.Fatal(err)
	}
	got, err := redis.FetchLocal(ctx, cache, local, key, time.Minute, load)
	if err != nil || got.Name != "Lake Market" || got.Empty == nil {
		t.Fatalf("second fetch = (%+v, %v)", got, err)
	}
	if n := loads.Load(); n != 1 {
		t.Fatalf("load ran %d times, want 1: the second fetch should not have needed Redis", n)
	}

	// Dropping it here as well is what a change to the document does.
	local.Drop(key)
	if _, err := redis.FetchLocal(ctx, cache, local, key, time.Minute, load); err != nil || loads.Load() != 2 {
		t.Fatalf("after Drop: err=%v loads=%d, want a second load", err, loads.Load())
	}
}

// What one pod loads, the next pod reads from Redis instead of loading, and
// keeps only for what is left of the document's life: a copy picked up late
// does not get a lifetime of its own.
func TestASecondPodReadsWhatTheFirstLoadedAndNoLonger(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	first, second := redis.NewLocal[string](10), redis.NewLocal[string](10)
	key := uniqueKey(t)
	const life = 600 * time.Millisecond

	load, calls, _ := counted()
	if _, err := redis.FetchMany(ctx, cache, first, key, []string{key}, life, load); err != nil {
		t.Fatal(err)
	}
	time.Sleep(life / 2)
	got, err := redis.FetchMany(ctx, cache, second, key, []string{key}, life, load)
	if err != nil || got[key] != key+"!" || calls.Load() != 1 {
		t.Fatalf("second pod = (%v, %v) after %d loads, want the first pod's document and one load", got, err, calls.Load())
	}

	// Half a life later the document is over everywhere, the second pod
	// included, though it has only held it for half a life.
	time.Sleep(life/2 + 100*time.Millisecond)
	if _, err := redis.FetchMany(ctx, cache, second, key, []string{key}, life, load); err != nil || calls.Load() != 2 {
		t.Fatalf("after the document's life: err=%v loads=%d, want it loaded again", err, calls.Load())
	}
}

// Asked for several documents, FetchMany loads the ones nobody has, in one
// call, and nothing else.
func TestFetchManyLoadsOnlyWhatIsMissing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	local := redis.NewLocal[string](100)
	base := uniqueKey(t)
	key := func(i int) string { return fmt.Sprintf("%s:%d", base, i) }

	load, calls, asked := counted()
	if _, err := redis.FetchMany(ctx, cache, local, base, []string{key(1), key(2)}, time.Minute, load); err != nil {
		t.Fatal(err)
	}
	// Held here: 1 and 2. In Redis only: 3, put there by another pod.
	other := redis.NewLocal[string](100)
	if _, err := redis.FetchMany(ctx, cache, other, base, []string{key(3)}, time.Minute, load); err != nil {
		t.Fatal(err)
	}
	*asked = nil
	before := calls.Load()

	got, err := redis.FetchMany(ctx, cache, local, base, []string{key(1), key(2), key(3), key(4), key(5)}, time.Minute, load)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 5; i++ {
		if got[key(i)] != key(i)+"!" {
			t.Fatalf("document %d = %q", i, got[key(i)])
		}
	}
	slices.Sort(*asked)
	if calls.Load()-before != 1 || !slices.Equal(*asked, []string{key(4), key(5)}) {
		t.Fatalf("loaded %v in %d calls, want documents 4 and 5 in one", *asked, calls.Load()-before)
	}
}

// A key the loader says nothing about holds nothing, and that is remembered
// like any other answer: a shop with nothing on sale is not asked about again
// on every request.
func TestFetchManyRemembersWhatHasNothing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	local := redis.NewLocal[[]int](10)
	key := uniqueKey(t)

	var calls atomic.Int32
	load := func(context.Context, []string) (map[string][]int, error) {
		calls.Add(1)
		return map[string][]int{}, nil
	}
	for range 3 {
		got, err := redis.FetchMany(ctx, cache, local, key, []string{key}, time.Minute, load)
		if err != nil || len(got[key]) != 0 {
			t.Fatalf("fetch = (%v, %v)", got, err)
		}
		if _, present := got[key]; !present {
			t.Fatal("the key with nothing is missing from the answer")
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("load ran %d times, want 1", calls.Load())
	}
}

func TestFetchManyCollapsesConcurrentMisses(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	local := redis.NewLocal[string](100)
	base := uniqueKey(t)
	keys := []string{base + ":a", base + ":b", base + ":c"}

	const callers = 50
	var calls atomic.Int32
	release := make(chan struct{})
	load := func(_ context.Context, missing []string) (map[string]string, error) {
		calls.Add(1)
		<-release // hold the load open until every caller is waiting on it
		out := map[string]string{}
		for _, key := range missing {
			out[key] = "v"
		}
		return out, nil
	}

	var wg sync.WaitGroup
	errs := make([]error, callers)
	sizes := make([]int, callers)
	for i := range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := redis.FetchMany(ctx, cache, local, base, keys, time.Minute, load)
			errs[i], sizes[i] = err, len(got)
		}()
	}
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()

	for i := range callers {
		if errs[i] != nil || sizes[i] != len(keys) {
			t.Fatalf("caller %d got %d documents, err %v", i, sizes[i], errs[i])
		}
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d concurrent misses ran the load %d times, want 1", callers, n)
	}
}

// Two requests that name the same flight but want different documents both
// get theirs: the one that waited on the other's fetch and came away short
// fetches for itself.
func TestFetchManyWithASharedFlightStillAnswersEveryone(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	local := redis.NewLocal[string](100)
	base := uniqueKey(t)

	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	load := func(_ context.Context, missing []string) (map[string]string, error) {
		once.Do(func() { close(started); <-release })
		out := map[string]string{}
		for _, key := range missing {
			out[key] = key + "!"
		}
		return out, nil
	}

	var wg sync.WaitGroup
	answers := make([]map[string]string, 2)
	errs := make([]error, 2)
	wants := [][]string{{base + ":a"}, {base + ":b"}}
	wg.Add(1)
	go func() {
		defer wg.Done()
		answers[0], errs[0] = redis.FetchMany(ctx, cache, local, base, wants[0], time.Minute, load)
	}()
	<-started
	wg.Add(1)
	go func() {
		defer wg.Done()
		answers[1], errs[1] = redis.FetchMany(ctx, cache, local, base, wants[1], time.Minute, load)
	}()
	time.Sleep(100 * time.Millisecond)
	close(release)
	wg.Wait()

	for i, want := range wants {
		if errs[i] != nil || answers[i][want[0]] != want[0]+"!" {
			t.Fatalf("request %d = (%v, %v), want %s", i, answers[i], errs[i], want[0])
		}
	}
}

func TestFetchManyDoesNotRememberFailures(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	local := redis.NewLocal[string](10)
	key := uniqueKey(t)

	broken := errors.New("database is away")
	if _, err := redis.FetchMany(ctx, cache, local, key, []string{key}, time.Minute, func(context.Context, []string) (map[string]string, error) {
		return nil, broken
	}); !errors.Is(err, broken) {
		t.Fatalf("err = %v, want the loader's", err)
	}
	load, calls, _ := counted()
	if got, err := redis.FetchMany(ctx, cache, local, key, []string{key}, time.Minute, load); err != nil || got[key] != key+"!" || calls.Load() != 1 {
		t.Fatalf("after a failure = (%v, %v), %d loads; want a fresh load", got, err, calls.Load())
	}
}

// When the database stops answering, what a pod read before it stopped is
// still shown, past the end of its normal life. Only what the pod never had
// is an error.
func TestADocumentThatCannotBeLoadedAgainIsServedFromBefore(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	local := redis.NewLocal[string](10)
	known, unknown := uniqueKey(t), uniqueKey(t)
	const life = 200 * time.Millisecond

	load, _, _ := counted()
	if _, err := redis.FetchMany(ctx, cache, local, known, []string{known}, life, load); err != nil {
		t.Fatal(err)
	}
	time.Sleep(life + 100*time.Millisecond) // run out, here and in Redis

	away := errors.New("database is away")
	var asked atomic.Int32
	down := func(context.Context, []string) (map[string]string, error) {
		asked.Add(1)
		return nil, away
	}
	got, err := redis.FetchMany(ctx, cache, local, known, []string{known}, life, down)
	if err != nil || got[known] != known+"!" {
		t.Fatalf("with the database away = (%v, %v), want what was read before", got, err)
	}
	if asked.Load() != 1 {
		t.Fatalf("the database was asked %d times, want once: it has to be tried before the old copy is used", asked.Load())
	}

	// Something never read cannot be made up.
	if _, err := redis.FetchMany(ctx, cache, local, unknown, []string{unknown}, life, down); !errors.Is(err, away) {
		t.Fatalf("a document never read, with the database away: %v, want the loader's error", err)
	}
	// And if only part of what was asked for can be answered, none of it is.
	if _, err := redis.FetchMany(ctx, cache, local, known, []string{known, unknown}, life, down); !errors.Is(err, away) {
		t.Fatalf("half known, half not: %v, want the loader's error", err)
	}

	// When the database is back the old copy is replaced, not kept.
	fresh := func(context.Context, []string) (map[string]string, error) {
		return map[string]string{known: "fresh"}, nil
	}
	if got, err := redis.FetchMany(ctx, cache, local, known, []string{known}, life, fresh); err != nil || got[known] != "fresh" {
		t.Fatalf("after the database came back = (%v, %v), want the fresh document", got, err)
	}
}

// With Redis away the pod still answers, and goes on answering from its own
// copy instead of loading on every request: that copy is what keeps a Redis
// outage from becoming a database one.
func TestFetchManyAnswersFromItsOwnCopyWhenRedisIsDown(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := redis.Open(ctx, dbtest.RedisURL(t))
	if err != nil {
		t.Fatal(err)
	}
	cache := redis.NewCache(client, "", zap.NewNop())
	_ = client.Close()
	local := redis.NewLocal[string](10)
	keys := []string{"down:a", "down:b"}

	load, calls, _ := counted()
	for range 5 {
		got, err := redis.FetchMany(ctx, cache, local, "down", keys, time.Minute, load)
		if err != nil || got["down:a"] != "down:a!" || got["down:b"] != "down:b!" {
			t.Fatalf("fetch = (%v, %v)", got, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("load ran %d times in five requests with Redis down, want 1", calls.Load())
	}
}

// The store never holds more than it was sized for, and what it lets go of is
// simply fetched again.
func TestLocalNeverHoldsMoreThanItsLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cache := redis.NewCache(dbtest.NewRedis(t), "", zap.NewNop())
	const limit = 20
	local := redis.NewLocal[string](limit)
	base := uniqueKey(t)

	load, _, _ := counted()
	for i := range 5 * limit {
		key := fmt.Sprintf("%s:%d", base, i)
		if _, err := redis.FetchMany(ctx, cache, local, key, []string{key}, time.Minute, load); err != nil {
			t.Fatal(err)
		}
		if n := local.Len(); n > limit {
			t.Fatalf("after %d documents the store holds %d, over its limit of %d", i+1, n, limit)
		}
	}
	// Everything is still to be had, held here or not.
	all := make([]string, 5*limit)
	for i := range all {
		all[i] = fmt.Sprintf("%s:%d", base, i)
	}
	got, err := redis.FetchMany(ctx, cache, local, base, all, time.Minute, load)
	if err != nil || len(got) != len(all) {
		t.Fatalf("fetching all %d = %d documents, err %v", len(all), len(got), err)
	}
	for _, key := range slices.Sorted(maps.Keys(got)) {
		if got[key] != key+"!" {
			t.Fatalf("%s = %q", key, got[key])
		}
	}
}
