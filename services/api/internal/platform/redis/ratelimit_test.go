package redis_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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
