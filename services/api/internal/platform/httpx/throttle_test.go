package httpx_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"go.uber.org/zap"

	"maach/services/api/internal/platform/httpx"
)

func TestThrottle(t *testing.T) {
	served := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		served++
		w.WriteHeader(http.StatusNoContent)
	})
	request := func(remote, forwardedFor string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/fish", nil)
		r.RemoteAddr = remote
		if forwardedFor != "" {
			r.Header.Set("X-Forwarded-For", forwardedFor)
		}
		return r
	}

	t.Run("within the allowance the request goes through", func(t *testing.T) {
		served = 0
		var keys []string
		allow := func(_ context.Context, key string) (bool, time.Duration, error) {
			keys = append(keys, key)
			return true, 0, nil
		}
		rec := httptest.NewRecorder()
		httpx.Throttle("browse", allow, httpx.ByAddress(0), zap.NewNop())(next).ServeHTTP(rec, request("203.0.113.7:4000", ""))
		if rec.Code != http.StatusNoContent || served != 1 {
			t.Fatalf("status %d, served %d", rec.Code, served)
		}
		if len(keys) != 1 || keys[0] != "browse:203.0.113.7" {
			t.Fatalf("counted against %v, want browse:203.0.113.7", keys)
		}
	})

	t.Run("over it, 429 with the wait rounded up to whole seconds", func(t *testing.T) {
		served = 0
		allow := func(context.Context, string) (bool, time.Duration, error) {
			return false, 12300 * time.Millisecond, nil
		}
		rec := httptest.NewRecorder()
		httpx.Throttle("browse", allow, httpx.ByAddress(0), zap.NewNop())(next).ServeHTTP(rec, request("203.0.113.7:4000", ""))
		if rec.Code != http.StatusTooManyRequests || served != 0 {
			t.Fatalf("status %d, served %d; the handler must not run", rec.Code, served)
		}
		if got := rec.Header().Get("Retry-After"); got != "13" {
			t.Errorf("Retry-After = %q, want 13", got)
		}
		if body := decode[httpx.ErrorBody](t, rec); body.Error.Code != "rate_limited" {
			t.Errorf("error code = %q", body.Error.Code)
		}
	})

	t.Run("clients are told apart by the address our own proxy saw", func(t *testing.T) {
		var keys []string
		allow := func(_ context.Context, key string) (bool, time.Duration, error) {
			keys = append(keys, key)
			return true, 0, nil
		}
		h := httpx.Throttle("browse", allow, httpx.ByAddress(1), zap.NewNop())(next)
		// Behind one trusted proxy, the last X-Forwarded-For entry is the client.
		// Anything before it was written by the client and proves nothing.
		h.ServeHTTP(httptest.NewRecorder(), request("10.0.0.1:4000", "198.51.100.9, 203.0.113.7"))
		h.ServeHTTP(httptest.NewRecorder(), request("10.0.0.1:4000", "198.51.100.9, 203.0.113.8"))
		if len(keys) != 2 || keys[0] != "browse:203.0.113.7" || keys[1] != "browse:203.0.113.8" {
			t.Fatalf("counted against %v", keys)
		}
	})

	t.Run("an IPv6 client is counted as its /64", func(t *testing.T) {
		var keys []string
		allow := func(_ context.Context, key string) (bool, time.Duration, error) {
			keys = append(keys, key)
			return true, 0, nil
		}
		h := httpx.Throttle("browse", allow, httpx.ByAddress(0), zap.NewNop())(next)
		h.ServeHTTP(httptest.NewRecorder(), request("[2001:db8:12:34:aaaa:bbbb:cccc:1]:4000", ""))
		h.ServeHTTP(httptest.NewRecorder(), request("[2001:db8:12:34::2]:4000", ""))
		h.ServeHTTP(httptest.NewRecorder(), request("[2001:db8:12:35::2]:4000", ""))
		want := []string{"browse:2001:db8:12:34::/64", "browse:2001:db8:12:34::/64", "browse:2001:db8:12:35::/64"}
		if !slices.Equal(keys, want) {
			t.Fatalf("counted against %v, want %v", keys, want)
		}
	})

	t.Run("who is counted is the caller's to say", func(t *testing.T) {
		var keys []string
		allow := func(_ context.Context, key string) (bool, time.Duration, error) {
			keys = append(keys, key)
			return true, 0, nil
		}
		byHeader := func(r *http.Request) string { return r.Header.Get("X-Account") }
		r := request("203.0.113.7:4000", "")
		r.Header.Set("X-Account", "u-1")
		httpx.Throttle("account", allow, byHeader, zap.NewNop())(next).ServeHTTP(httptest.NewRecorder(), r)
		if !slices.Equal(keys, []string{"account:u-1"}) {
			t.Fatalf("counted against %v", keys)
		}
	})

	t.Run("a broken limiter lets the request through and says so", func(t *testing.T) {
		served = 0
		log, logs := observedLogger()
		allow := func(context.Context, string) (bool, time.Duration, error) {
			return false, 0, errors.New("redis is away")
		}
		rec := httptest.NewRecorder()
		httpx.Throttle("browse", allow, httpx.ByAddress(0), log)(next).ServeHTTP(rec, request("203.0.113.7:4000", ""))
		if rec.Code != http.StatusNoContent || served != 1 {
			t.Fatalf("status %d, served %d; a limiter failure must not block browsing", rec.Code, served)
		}
		if logs.FilterMessage("throttle check failed, letting the request through").Len() != 1 {
			t.Fatalf("expected one warning, got %v", logs.All())
		}
	})
}
