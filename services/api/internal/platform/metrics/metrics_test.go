package metrics_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"maach/services/api/internal/platform/metrics"
)

func scrape(t *testing.T, m *metrics.Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics: %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	return string(body)
}

func TestRequestsAreCountedByRouteNotByPath(t *testing.T) {
	m := metrics.New()
	r := chi.NewRouter()
	r.Use(m.Requests)
	r.Get("/v1/orders/{id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	r.Post("/v1/orders", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnprocessableEntity) })

	for _, id := range []string{"3f2a9d1e-0000-4000-8000-000000000001", "3f2a9d1e-0000-4000-8000-000000000002"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/orders/"+id+"?from=+919830012345", nil))
	}
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/orders", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/wp-login.php", nil))

	text := scrape(t, m)
	for _, want := range []string{
		`maach_http_requests_total{method="GET",route="/v1/orders/{id}",status="200"} 2`,
		`maach_http_requests_total{method="POST",route="/v1/orders",status="422"} 1`,
		// Whatever a scanner asks for is one series, not one each.
		`maach_http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		`maach_http_request_duration_seconds_count{method="GET",route="/v1/orders/{id}"} 2`,
		`maach_http_requests_in_flight 0`,
		`go_goroutines`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("metrics do not contain %s", want)
		}
	}
	// Ids and query strings would make a series per order and put a phone
	// number in the monitoring system.
	for _, leak := range []string{"3f2a9d1e", "9830012345", "wp-login"} {
		if strings.Contains(text, leak) {
			t.Errorf("metrics contain %q, which came from a request's path or query", leak)
		}
	}
}

func TestAStatusNeverWrittenCountsAsOK(t *testing.T) {
	m := metrics.New()
	r := chi.NewRouter()
	r.Use(m.Requests)
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if text := scrape(t, m); !strings.Contains(text, `maach_http_requests_total{method="GET",route="/healthz",status="200"} 1`) {
		t.Fatal("a handler that wrote a body without a status was not counted as 200")
	}
}

func TestExtraNumbersAndTheProfilerAreServed(t *testing.T) {
	m := metrics.New()
	m.Gauge("maach_worker_last_round_timestamp_seconds", "When the worker last finished a round.", func() float64 { return 1798168800 })
	if text := scrape(t, m); !strings.Contains(text, "maach_worker_last_round_timestamp_seconds 1.7981688e+09") {
		t.Fatal("the gauge is not in the metrics")
	}
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "goroutine") {
		t.Fatalf("/debug/pprof/: %d", rec.Code)
	}
}
