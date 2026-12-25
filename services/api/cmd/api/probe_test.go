package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProbe(t *testing.T) {
	answers := map[string]int{"/healthz": http.StatusOK, "/empty": http.StatusNoContent, "/readyz": http.StatusServiceUnavailable, "/moved": http.StatusNotFound}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(answers[r.URL.Path])
	}))
	defer srv.Close()
	ctx := context.Background()

	for _, path := range []string{"/healthz", "/empty"} {
		if err := probe(ctx, []string{srv.URL + path}); err != nil {
			t.Errorf("probe %s: %v, want healthy", path, err)
		}
	}
	for _, path := range []string{"/readyz", "/moved"} {
		if err := probe(ctx, []string{srv.URL + path}); err == nil {
			t.Errorf("probe %s: healthy, want a failure", path)
		}
	}

	// Nothing listening is a failure, not a hang.
	gone := httptest.NewServer(http.NotFoundHandler())
	address := gone.URL
	gone.Close()
	if err := probe(ctx, []string{address + "/healthz"}); err == nil {
		t.Error("probe of a closed port: healthy")
	}

	for _, args := range [][]string{nil, {"a", "b"}, {"localhost:8080/healthz"}, {"file:///etc/passwd"}, {"http://"}} {
		if err := probe(ctx, args); err == nil {
			t.Errorf("probe %v: accepted", args)
		}
	}
}

// The probe runs before any setting is read: a container whose settings are
// wrong must still be able to say it is unhealthy, and why is in its log.
func TestProbeNeedsNoConfiguration(t *testing.T) {
	t.Setenv("MAACH_ENV", "")
	t.Setenv("DATABASE_URL", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer srv.Close()
	if err := run([]string{"probe", srv.URL}); err != nil {
		t.Fatalf("run probe with no settings: %v", err)
	}
	if err := run([]string{"probe"}); err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("run probe with no URL: %v, want usage", err)
	}
}

func TestWorkerHealth(t *testing.T) {
	started := time.Date(2026, 12, 25, 6, 0, 0, 0, time.UTC)
	clock := started
	var lastRound atomic.Int64
	health := workerHealth(&lastRound, started, func() time.Time { return clock })
	status := func() int {
		rec := httptest.NewRecorder()
		health(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		return rec.Code
	}

	// Starting up, before any round has finished.
	if got := status(); got != http.StatusOK {
		t.Errorf("just started: %d, want 200", got)
	}
	clock = started.Add(workerStaleAfter + time.Second)
	if got := status(); got != http.StatusServiceUnavailable {
		t.Errorf("no round at all in %s: %d, want 503", workerStaleAfter, got)
	}

	// Doing its rounds.
	lastRound.Store(clock.Unix())
	clock = clock.Add(workerStaleAfter - time.Second)
	if got := status(); got != http.StatusOK {
		t.Errorf("a round within the limit: %d, want 200", got)
	}
	clock = clock.Add(2 * time.Second)
	if got := status(); got != http.StatusServiceUnavailable {
		t.Errorf("stuck past the limit: %d, want 503", got)
	}
}
