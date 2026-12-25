package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
)

// probeTimeout is how long a health check waits for its answer. Whatever
// runs the container gives a check a few seconds; this has to finish first.
const probeTimeout = 3 * time.Second

// probe is the container's health check: it asks the URL and fails unless
// the answer is a 2xx.
//
// The image holds this binary and nothing else, no shell and no curl, so the
// binary checks on itself. It takes no configuration: a process that could
// not load its settings is exactly the one a health check must still be able
// to report on.
//
// It asks only this machine. A health check is about the process beside it,
// and a command that fetched whatever address it was handed would be a way
// to make requests from inside the network that nothing here needs.
func probe(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: api probe http://127.0.0.1:8080/healthz")
	}
	target, err := url.Parse(args[0])
	if err != nil || target.Scheme != "http" || target.Host == "" {
		return fmt.Errorf("probe: %q is not an http URL", args[0])
	}
	if !local(target.Hostname()) {
		return fmt.Errorf("probe: %q is not on this machine; a health check asks 127.0.0.1", target.Hostname())
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil) //nolint:gosec // G704: the host was just checked to be this machine
	if err != nil {
		return fmt.Errorf("probe: %w", err)
	}
	// Redirects are not followed: one could lead off this machine.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req) //nolint:gosec // G704: as above
	if err != nil {
		return fmt.Errorf("probe: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("probe: %s answered %d", target.Redacted(), res.StatusCode)
	}
	return nil
}

// local reports whether a host is this machine: the loopback addresses, by
// number or by the one name that always means them.
func local(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// workerStaleAfter is how long a worker may go without finishing a round of
// its duties before it reports itself unhealthy. A round is seconds of work
// every fifteen seconds; a large batch of regular orders at the top of an
// hour can stretch one to a minute or two. Past five, it is stuck.
const workerStaleAfter = 5 * time.Minute

// workerHealth answers whether the worker is still doing its rounds: 200 if
// it finished one within workerStaleAfter, 503 if not. It is served beside
// the worker's metrics, and `api probe` on it is the worker's health check.
// A worker serves no requests, so without this a stuck one looks exactly
// like a healthy one to whatever runs it.
func workerHealth(lastRound *atomic.Int64, started time.Time, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		last := time.Unix(lastRound.Load(), 0)
		// Before the first round finishes, the clock runs from start-up.
		if lastRound.Load() == 0 {
			last = started
		}
		if idle := now().Sub(last); idle > workerStaleAfter {
			http.Error(w, fmt.Sprintf("no round finished for %s", idle.Round(time.Second)), http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ok\n"))
	}
}
