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

// The probe asks this machine and nothing else: not the cloud's metadata
// address, not another host on the network, not by way of a redirect.
func TestProbeAsksOnlyThisMachine(t *testing.T) {
	ctx := context.Background()
	for _, elsewhere := range []string{
		"http://169.254.169.254/latest/meta-data/", "http://10.0.0.5:8080/healthz", "http://example.com/",
		"http://[2001:db8::1]/", "http://0.0.0.0:8080/healthz", "https://127.0.0.1:8080/healthz",
	} {
		err := probe(ctx, []string{elsewhere})
		if err == nil || strings.Contains(err.Error(), "answered") || strings.Contains(err.Error(), "connect") {
			t.Errorf("probe %s: %v, want it refused before any request is made", elsewhere, err)
		}
	}

	var asked int
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { asked++ }))
	defer elsewhere.Close()
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL, http.StatusFound)
	}))
	defer redirecting.Close()
	if err := probe(ctx, []string{redirecting.URL}); err == nil || asked != 0 {
		t.Errorf("a redirect: %v, followed %d times; want a failure and nothing followed", err, asked)
	}

	for _, here := range []string{"localhost", "127.0.0.1", "[::1]"} {
		_, port, _ := strings.Cut(strings.TrimPrefix(redirecting.URL, "http://"), ":")
		// Whatever answers, the address itself must be accepted: the error,
		// if any, is about the answer.
		if err := probe(ctx, []string{"http://" + here + ":" + port + "/"}); err != nil && strings.Contains(err.Error(), "not on this machine") {
			t.Errorf("probe of %s refused as not local: %v", here, err)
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
