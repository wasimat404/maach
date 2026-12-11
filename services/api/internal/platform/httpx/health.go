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

// Readyz is the readiness probe. It runs every check concurrently and returns 503
// if any fails. Failure details go to the log, not the response body.
func Readyz(log *zap.Logger, checks map[string]Check) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyCheckTimeout)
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
						zap.String("request_id", RequestIDFrom(r.Context())),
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
			WriteJSON(w, http.StatusServiceUnavailable, HealthResponse{Status: "unavailable", Checks: results})
			return
		}
		WriteJSON(w, http.StatusOK, HealthResponse{Status: "ready", Checks: results})
	}
}
