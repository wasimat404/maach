package httpx_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"go.uber.org/zap"

	"maach/services/api/internal/platform/httpx"
)

func TestReadyzSaysWhatItCanDoWithout(t *testing.T) {
	ok := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("dial tcp 10.0.0.9:6379: i/o timeout") }
	probe := func(readiness httpx.Readiness) (*httptest.ResponseRecorder, httpx.HealthResponse, int) {
		t.Helper()
		log, logs := observedLogger()
		rec := httptest.NewRecorder()
		httpx.Readyz(log, readiness).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		return rec, decode[httpx.HealthResponse](t, rec), logs.FilterMessage("readiness check failed").Len()
	}

	t.Run("something it uses being down leaves it ready, and is said", func(t *testing.T) {
		rec, body, logged := probe(httpx.Readiness{
			Needs: map[string]httpx.Check{"postgres": ok},
			Uses:  map[string]httpx.Check{"redis": down},
		})
		if rec.Code != http.StatusOK || body.Status != "degraded" || body.Checks["redis"] != "unavailable" || body.Checks["postgres"] != "ok" {
			t.Fatalf("%d %+v", rec.Code, body)
		}
		if logged != 1 {
			t.Fatalf("%d log lines about the failed check, want 1", logged)
		}
	})

	t.Run("something it needs being down does not", func(t *testing.T) {
		rec, body, _ := probe(httpx.Readiness{
			Needs: map[string]httpx.Check{"postgres": down},
			Uses:  map[string]httpx.Check{"redis": ok},
		})
		if rec.Code != http.StatusServiceUnavailable || body.Status != "unavailable" {
			t.Fatalf("%d %+v", rec.Code, body)
		}
	})

	t.Run("a process that is leaving says so whatever its dependencies say", func(t *testing.T) {
		leaving := false
		asked := 0
		counted := func(context.Context) error { asked++; return nil }
		log, _ := observedLogger()
		h := httpx.Readyz(log, httpx.Readiness{Needs: map[string]httpx.Check{"postgres": counted}, Leaving: func() bool { return leaving }})

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("before: %d", rec.Code)
		}
		leaving = true
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if body := decode[httpx.HealthResponse](t, rec); rec.Code != http.StatusServiceUnavailable || body.Status != "leaving" {
			t.Fatalf("leaving: %d %+v", rec.Code, body)
		}
		if asked != 1 {
			t.Fatalf("the dependency was asked %d times, want once: a leaving process has no need to ask", asked)
		}
	})
}

func TestShedTurnsAwayWhatItCannotAnswer(t *testing.T) {
	const atOnce = 3
	release := make(chan struct{})
	entered := make(chan struct{}, 16)
	slow := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		entered <- struct{}{}
		<-release
		w.WriteHeader(http.StatusOK)
	})
	h := httpx.Shed(atOnce)(slow)

	// Three requests are being answered.
	var served sync.WaitGroup
	codes := make(chan int, atOnce)
	for range atOnce {
		served.Add(1)
		go func() {
			defer served.Done()
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/vendors", nil))
			codes <- rec.Code
		}()
	}
	for range atOnce {
		<-entered
	}

	t.Run("the next is refused at once, and told when to come back", func(t *testing.T) {
		rec := httptest.NewRecorder()
		began := time.Now()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/vendors", nil))
		if took := time.Since(began); took > 200*time.Millisecond {
			t.Fatalf("refused after %s: it should not have waited", took)
		}
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
		}
		if body := decode[httpx.ErrorBody](t, rec); body.Error.Code != "busy" {
			t.Fatalf("body %+v", body)
		}
	})

	t.Run("a live stream is not counted", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/orders/x/events", nil)
		req.Header.Set("Accept", "text/event-stream")
		reached := false
		httpx.Shed(atOnce)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })).ServeHTTP(httptest.NewRecorder(), req)
		full := httptest.NewRecorder()
		done := make(chan struct{})
		go func() {
			defer close(done)
			h.ServeHTTP(full, req)
		}()
		<-entered
		if !reached {
			t.Fatal("a stream did not get through an empty limiter")
		}
		// The stream above is inside the full limiter's handler, uncounted.
		close(release)
		<-done
		if full.Code != http.StatusOK {
			t.Fatalf("a stream was turned away by a full limiter: %d", full.Code)
		}
	})

	served.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusOK {
			t.Fatalf("a request that had its place was answered %d", code)
		}
	}

	t.Run("and a place that has been left can be taken", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/vendors", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("after the others finished: %d", rec.Code)
		}
	})
}

// says is a dependency's error that calls itself the try-again kind, as
// redis.ErrUnreachable does.
type says struct{}

func (says) Error() string     { return "redis: not answering; not asked" }
func (says) Unavailable() bool { return true }

func TestDeadline(t *testing.T) {
	waits := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			httpx.WriteInternal(w, r, zap.NewNop(), "wait", fmt.Errorf("waiting for a connection: %w", r.Context().Err()))
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusOK)
		}
	})
	h := httpx.Deadline(50 * time.Millisecond)(waits)

	t.Run("a request that takes too long is told the service is busy", func(t *testing.T) {
		rec := httptest.NewRecorder()
		began := time.Now()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/orders", nil))
		if took := time.Since(began); took > time.Second {
			t.Fatalf("answered after %s, want it soon after the 50 ms it was given", took)
		}
		if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
		}
		if body := decode[httpx.ErrorBody](t, rec); body.Error.Code != "busy" {
			t.Fatalf("body %+v", body)
		}
	})

	t.Run("a live stream is left alone", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/orders/x/events", nil)
		req.Header.Set("Accept", "text/event-stream")
		var deadline bool
		httpx.Deadline(50*time.Millisecond)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, deadline = r.Context().Deadline()
		})).ServeHTTP(httptest.NewRecorder(), req)
		if deadline {
			t.Fatal("a stream was given a deadline")
		}
	})
}

// A failure nobody expected is a 500, except when it is the service being
// busy or the client having gone.
func TestWriteInternalTellsBusyFromBroken(t *testing.T) {
	answer := func(ctx context.Context, err error) (*httptest.ResponseRecorder, map[string]int) {
		t.Helper()
		log, logs := observedLogger()
		rec := httptest.NewRecorder()
		httpx.WriteInternal(rec, httptest.NewRequest(http.MethodPost, "/v1/orders", nil).WithContext(ctx), log, "place order", err)
		levels := map[string]int{}
		for _, entry := range logs.All() {
			levels[entry.Level.String()]++
		}
		return rec, levels
	}

	for name, err := range map[string]error{
		"the request's deadline":       fmt.Errorf("orders: place: %w", context.DeadlineExceeded),
		"postgres's statement timeout": fmt.Errorf("orders: lock items: %w", &pgconn.PgError{Code: "57014", Message: "canceling statement due to statement timeout"}),
		"a lock that could not be had": fmt.Errorf("orders: lock items: %w", &pgconn.PgError{Code: "55P03", Message: "canceling statement due to lock timeout"}),
		"postgres not there":           fmt.Errorf("orders: place: %w", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")}),
		"postgres shutting down":       fmt.Errorf("orders: place: %w", &pgconn.PgError{Code: "57P01", Message: "terminating connection due to administrator command"}),
		"postgres out of connections":  fmt.Errorf("orders: place: %w", &pgconn.PgError{Code: "53300", Message: "sorry, too many clients already"}),
		"a connection that dropped":    fmt.Errorf("orders: place: %w", io.ErrUnexpectedEOF),
		"redis given up on":            fmt.Errorf("auth: rate limit: %w", says{}),
	} {
		t.Run(name+" is busy", func(t *testing.T) {
			rec, levels := answer(context.Background(), err)
			if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "2" {
				t.Fatalf("status %d, Retry-After %q", rec.Code, rec.Header().Get("Retry-After"))
			}
			if body := decode[httpx.ErrorBody](t, rec); body.Error.Code != "busy" {
				t.Fatalf("body %+v", body)
			}
			if levels["error"] != 0 || levels["warn"] != 1 {
				t.Fatalf("logged %v, want one warning: busy is not broken", levels)
			}
		})
	}

	t.Run("anything else is a 500 and an error in the log", func(t *testing.T) {
		rec, levels := answer(context.Background(), &pgconn.PgError{Code: "23505", Message: "duplicate key value"})
		if body := decode[httpx.ErrorBody](t, rec); rec.Code != http.StatusInternalServerError || body.Error.Code != "internal" {
			t.Fatalf("status %d body %+v", rec.Code, body)
		}
		if levels["error"] != 1 {
			t.Fatalf("logged %v, want one error", levels)
		}
	})

	t.Run("a client that hung up is not an error and is not answered", func(t *testing.T) {
		gone, hangUp := context.WithCancel(context.Background())
		hangUp()
		rec, levels := answer(gone, fmt.Errorf("orders: place: %w", context.Canceled))
		if rec.Code != httpx.StatusClientClosedRequest || rec.Body.Len() != 0 {
			t.Fatalf("status %d with %d bytes of body", rec.Code, rec.Body.Len())
		}
		if levels["error"] != 0 || levels["warn"] != 0 {
			t.Fatalf("logged %v, want nothing above info", levels)
		}
	})
}
