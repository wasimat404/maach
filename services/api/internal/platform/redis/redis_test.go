package redis_test

import (
	"context"
	"testing"
	"time"

	"maach/services/api/internal/platform/dbtest"
	"maach/services/api/internal/platform/redis"
)

func TestOpenConnects(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := redis.Open(ctx, dbtest.RedisURL(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = client.Close() }()

	if err := client.Ping(ctx).Err(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
}

func TestOpenRejectsBadURL(t *testing.T) {
	if _, err := redis.Open(context.Background(), "http://not-redis"); err == nil {
		t.Fatal("expected an error for a non-redis URL")
	}
}

func TestOpenFailsWhenServerUnreachable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Port 1 on loopback is never a Redis server.
	if _, err := redis.Open(ctx, "redis://127.0.0.1:1/0?dial_timeout=2s"); err == nil {
		t.Fatal("expected an error for an unreachable server")
	}
}
