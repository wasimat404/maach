package httpx

import (
	"context"
	"net/http"
	"sync"
	"time"

	"go.uber.org/zap"
)

// Check reports whether one dependency is reachable.
type Check func(ctx context.Context) error

const readyCheckTimeout = 2 * time.Second

// HealthResponse is the body of /healthz and /readyz.
type HealthResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

// Healthz is the liveness probe: the process is up and serving HTTP.
func Healthz(w http.ResponseWriter, _ *http.Request) {
	WriteJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
}

// readyFor is how long one readiness answer is reused. The probe is public,
// so without this anyone could turn requests to it into pings of Postgres and
// Redis at whatever rate they liked. An orchestrator asks every few seconds,
// and a second-old answer serves it just as well.
const readyFor = time.Second

// Readiness is what the readiness probe answers from.
type Readiness struct {
	// Needs are the dependencies this process cannot serve without. While one
	// of them is unreachable it should be sent no traffic.
	Needs map[string]Check
	// Uses are the ones it is worse off without and serves without. One of
	// them being unreachable is reported and is no reason to stop sending
	// traffic: if it were, losing it would take every process out of service
	// at once, for want of something each of them can do without.
	Uses map[string]Check
	// Leaving reports that the process has been told to stop. It says "not
	// ready" from then on, so that whatever sends it traffic stops before
	// the listener closes. May be nil.
	Leaving func() bool
}

// Readyz is the readiness probe. It runs every check concurrently and returns
// 503 if one that is needed fails, or if the process is leaving. Failure
// details go to the log, not the response body.
func Readyz(log *zap.Logger, readiness Readiness) http.HandlerFunc {
	var (
		mu      sync.Mutex
		last    HealthResponse
		lastOK  bool
		checked time.Time
	)
	return func(w http.ResponseWriter, r *http.Request) {
		// Holding the lock across the checks also means a burst of probes runs
		// them once: the rest wait and are given the same answer.
		if readiness.Leaving != nil && readiness.Leaving() {
			WriteJSON(w, http.StatusServiceUnavailable, HealthResponse{Status: "leaving"})
			return
		}
		mu.Lock()
		if checked.IsZero() || time.Since(checked) >= readyFor {
			last, lastOK = runChecks(r.Context(), log, readiness)
			checked = time.Now()
		}
		body, ready := last, lastOK
		mu.Unlock()

		status := http.StatusOK
		if !ready {
			status = http.StatusServiceUnavailable
		}
		WriteJSON(w, status, body)
	}
}

func runChecks(ctx context.Context, log *zap.Logger, readiness Readiness) (HealthResponse, bool) {
	// The answer is shared, so the checks must not end because the one request
	// that set them off went away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readyCheckTimeout)
	defer cancel()

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		results  = make(map[string]string, len(readiness.Needs)+len(readiness.Uses))
		ready    = true
		degraded = false
	)
	run := func(name string, check Check, needed bool) {
		defer wg.Done()
		err := check(ctx)
		mu.Lock()
		defer mu.Unlock()
		if err == nil {
			results[name] = "ok"
			return
		}
		results[name] = "unavailable"
		if needed {
			ready = false
		} else {
			degraded = true
		}
		log.Warn("readiness check failed",
			zap.String("request_id", RequestIDFrom(ctx)),
			zap.String("check", name),
			zap.Bool("needed", needed),
			zap.Error(err),
		)
	}
	for name, check := range readiness.Needs {
		wg.Add(1)
		go run(name, check, true)
	}
	for name, check := range readiness.Uses {
		wg.Add(1)
		go run(name, check, false)
	}
	wg.Wait()

	switch {
	case !ready:
		return HealthResponse{Status: "unavailable", Checks: results}, false
	case degraded:
		return HealthResponse{Status: "degraded", Checks: results}, true
	}
	return HealthResponse{Status: "ready", Checks: results}, true
}
