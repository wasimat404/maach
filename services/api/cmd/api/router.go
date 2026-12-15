package main

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"maach/services/api/internal/platform/httpx"
)

// newRouter assembles the HTTP surface. Domain routes are mounted under /v1 as
// each milestone lands; M0 exposes only the probes.
func newRouter(log *zap.Logger, readiness map[string]httpx.Check) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID)
	r.Use(httpx.AccessLog(log))
	r.Use(httpx.Recover(log))

	r.NotFound(httpx.NotFound)
	r.MethodNotAllowed(httpx.MethodNotAllowed)

	r.Get("/healthz", httpx.Healthz)
	r.Get("/readyz", httpx.Readyz(log, readiness))

	return r
}
