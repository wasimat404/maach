package redis

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"go.uber.org/zap"
)

// A request that found nothing in the cache, and reaches the load only after
// another request's load has finished and stored its result, takes that
// result. It does not load again.
//
// The gap between the two is a few instructions wide, so the test puts the
// other request's load into it by hand.
func TestFetchDoesNotLoadWhatWasStoredWhileItWasOnItsWay(t *testing.T) {
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		if testing.Short() {
			t.Skip("TEST_REDIS_URL is not set; skipping in -short mode")
		}
		t.Fatal("TEST_REDIS_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	cache := NewCache(client, "", zap.NewNop())
	key := "test:flight:" + strconv.FormatInt(time.Now().UnixNano(), 36)
	defer client.Del(ctx, key)

	// The other request: it loads 42 and stores it, after this one has
	// already looked and found nothing.
	cache.missed = func(missed string) {
		if err := cache.Set(ctx, missed, 42, time.Minute); err != nil {
			t.Errorf("store the other request's result: %v", err)
		}
	}
	loads := 0
	got, err := Fetch(ctx, cache, key, time.Minute, func(context.Context) (int, error) {
		loads++
		return 7, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != 42 || loads != 0 {
		t.Fatalf("Fetch = %d after %d loads; want the stored 42 and no load", got, loads)
	}

	// With nothing stored in the gap, it loads as before, once.
	cache.missed = nil
	other := key + ":other"
	defer client.Del(ctx, other)
	got, err = Fetch(ctx, cache, other, time.Minute, func(context.Context) (int, error) {
		loads++
		return 7, nil
	})
	if err != nil || got != 7 || loads != 1 {
		t.Fatalf("Fetch of an empty key = %d, %v after %d loads; want 7 from one load", got, err, loads)
	}
}
