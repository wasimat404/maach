package redis_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/redis"
)

func uniqueKey(t *testing.T) string {
	t.Helper()
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return "test:" + hex.EncodeToString(b[:])
}

func TestLimiterAllow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client, err := redis.Open(ctx, dbtest.RedisURL(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = client.Close() }()
	limiter := redis.NewLimiter(client, "")

	t.Run("allows up to the limit then blocks with a retry hint", func(t *testing.T) {
		key := uniqueKey(t)
		for i := 1; i <= 3; i++ {
			d, err := limiter.Allow(ctx, key, 3, time.Minute)
			if err != nil || !d.Allowed {
				t.Fatalf("call %d = (%+v, %v), want allowed", i, d, err)
			}
		}
		d, err := limiter.Allow(ctx, key, 3, time.Minute)
		if err != nil {
			t.Fatalf("Allow: %v", err)
		}
		if d.Allowed {
			t.Fatal("4th call within the window should be blocked")
		}
		if d.RetryAfter <= 0 || d.RetryAfter > time.Minute {
			t.Fatalf("RetryAfter = %v, want within (0, 1m]", d.RetryAfter)
		}
	})

	t.Run("keys are independent", func(t *testing.T) {
		a, b := uniqueKey(t), uniqueKey(t)
		if _, err := limiter.Allow(ctx, a, 1, time.Minute); err != nil {
			t.Fatal(err)
		}
		if d, _ := limiter.Allow(ctx, a, 1, time.Minute); d.Allowed {
			t.Fatal("second call on key a should be blocked")
		}
		if d, err := limiter.Allow(ctx, b, 1, time.Minute); err != nil || !d.Allowed {
			t.Fatalf("first call on key b = (%+v, %v), want allowed", d, err)
		}
	})

	t.Run("the window resets", func(t *testing.T) {
		key := uniqueKey(t)
		window := 150 * time.Millisecond
		if _, err := limiter.Allow(ctx, key, 1, window); err != nil {
			t.Fatal(err)
		}
		if d, _ := limiter.Allow(ctx, key, 1, window); d.Allowed {
			t.Fatal("second call should be blocked")
		}
		time.Sleep(window + 100*time.Millisecond)
		if d, err := limiter.Allow(ctx, key, 1, window); err != nil || !d.Allowed {
			t.Fatalf("after the window = (%+v, %v), want allowed", d, err)
		}
	})
}

func TestPlacesAreHeldAndGivenBack(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	client := dbtest.NewRedis(t)
	limiter := redis.NewLimiter(client, "test-"+uniqueKey(t)+":")
	const key = "places"

	for i := 1; i <= 3; i++ {
		if d, err := limiter.Take(ctx, key, 3, time.Minute); err != nil || !d.Allowed {
			t.Fatalf("place %d of 3: %+v, %v", i, d, err)
		}
	}
	// Full. Being refused, however often, holds nothing.
	for range 25 {
		d, err := limiter.Take(ctx, key, 3, time.Minute)
		if err != nil || d.Allowed {
			t.Fatalf("a 4th place of 3: %+v, %v", d, err)
		}
		if d.RetryAfter <= 0 || d.RetryAfter > time.Minute {
			t.Fatalf("RetryAfter = %v, want within the window", d.RetryAfter)
		}
	}
	// One given back is one to take, and only one.
	if err := limiter.GiveBack(ctx, key); err != nil {
		t.Fatal(err)
	}
	if d, _ := limiter.Take(ctx, key, 3, time.Minute); !d.Allowed {
		t.Fatal("no place after one was given back")
	}
	if d, _ := limiter.Take(ctx, key, 3, time.Minute); d.Allowed {
		t.Fatal("two places after one was given back")
	}

	// Giving back more than was taken leaves nothing owed.
	for range 10 {
		if err := limiter.GiveBack(ctx, key); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 3; i++ {
		if d, _ := limiter.Take(ctx, key, 3, time.Minute); !d.Allowed {
			t.Fatalf("after giving everything back, place %d of 3 refused", i)
		}
	}
	if d, _ := limiter.Take(ctx, key, 3, time.Minute); d.Allowed {
		t.Fatal("giving back more than was held made a 4th place")
	}
}

func TestPlacesNotGivenBackComeFreeTogether(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	limiter := redis.NewLimiter(dbtest.NewRedis(t), "test-"+uniqueKey(t)+":")

	for range 2 {
		if d, _ := limiter.Take(ctx, "short", 2, 200*time.Millisecond); !d.Allowed {
			t.Fatal("refused within the limit")
		}
	}
	if d, _ := limiter.Take(ctx, "short", 2, 200*time.Millisecond); d.Allowed {
		t.Fatal("a third place of two")
	}
	time.Sleep(300 * time.Millisecond)
	// Giving back after the window has ended must not bring the count back.
	if err := limiter.GiveBack(ctx, "short"); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		if d, _ := limiter.Take(ctx, "short", 2, 200*time.Millisecond); !d.Allowed {
			t.Fatalf("place %d of 2 refused after the window ended", i)
		}
	}
}

// Twenty requests at once for the last place: one gets it.
func TestOnePlaceTakenByManyAtOnce(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	limiter := redis.NewLimiter(dbtest.NewRedis(t), "test-"+uniqueKey(t)+":")

	var wg sync.WaitGroup
	var got atomic.Int32
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if d, err := limiter.Take(ctx, "last", 1, time.Minute); err == nil && d.Allowed {
				got.Add(1)
			}
		}()
	}
	wg.Wait()
	if got.Load() != 1 {
		t.Fatalf("%d requests took the one place", got.Load())
	}
}
