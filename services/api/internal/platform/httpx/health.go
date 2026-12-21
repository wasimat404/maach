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

// Readyz is the readiness probe. It runs every check concurrently and returns 503
// if any fails. Failure details go to the log, not the response body.
func Readyz(log *zap.Logger, checks map[string]Check) http.HandlerFunc {
	var (
		mu      sync.Mutex
		last    HealthResponse
		lastOK  bool
		checked time.Time
	)
	return func(w http.ResponseWriter, r *http.Request) {
		// Holding the lock across the checks also means a burst of probes runs
		// them once: the rest wait and are given the same answer.
		mu.Lock()
		if checked.IsZero() || time.Since(checked) >= readyFor {
			last, lastOK = runChecks(r.Context(), log, checks)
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

func runChecks(ctx context.Context, log *zap.Logger, checks map[string]Check) (HealthResponse, bool) {
	// The answer is shared, so the checks must not end because the one request
	// that set them off went away.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), readyCheckTimeout)
	defer cancel()

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		results = make(map[string]string, len(checks))
		ready   = true
	)
	for name, check := range checks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := check(ctx)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				ready = false
				results[name] = "unavailable"
				log.Warn("readiness check failed",
					zap.String("request_id", RequestIDFrom(ctx)),
					zap.String("check", name),
					zap.Error(err),
				)
				return
			}
			results[name] = "ok"
		}()
	}
	wg.Wait()

	if !ready {
		return HealthResponse{Status: "unavailable", Checks: results}, false
	}
	return HealthResponse{Status: "ready", Checks: results}, true
}
