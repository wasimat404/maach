// Package metrics is what the process says about itself in numbers: how many
// requests it answers, how long they take, and how close its connection pools
// are to full. It is served for Prometheus to scrape, on an address of its
// own that is not the one customers reach.
//
// The access log says what happened to one request. It cannot say how many
// requests a second a route is taking or what its 99th percentile is, least
// of all once it is sampled, which it is under load. Those questions are the
// ones asked during an incident, and these numbers are their answers.
package metrics

import (
	"net/http"
	"net/http/pprof"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	goredis "github.com/redis/go-redis/v9"
)

// Metrics holds the process's numbers.
type Metrics struct {
	registry *prometheus.Registry
	requests *prometheus.CounterVec
	seconds  *prometheus.HistogramVec
	inFlight prometheus.Gauge
}

// New returns the numbers every process keeps: its own runtime's (memory,
// goroutines, garbage collection, open files) and, once Requests is in the
// router, its HTTP traffic.
func New() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "maach_http_requests_total",
			Help: "Requests answered, by route pattern, method and status code.",
		}, []string{"route", "method", "status"}),
		seconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "maach_http_request_duration_seconds",
			Help: "How long requests took to answer, by route pattern and method.",
			// Around the launch targets: half a second for a read, one for a
			// write, two at the 99th percentile; ten is the request deadline.
			Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10},
		}, []string{"route", "method"}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "maach_http_requests_in_flight",
			Help: "Requests being answered right now, open order streams included.",
		}),
	}
	m.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.requests, m.seconds, m.inFlight,
	)
	return m
}

// Requests is the middleware that counts and times every request.
//
// A request is filed under the route's pattern ("/v1/orders/{id}"), never its
// path: paths carry ids, and a label for every order ever placed would be a
// time series for every order ever placed.
func (m *Metrics) Requests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		m.inFlight.Inc()
		defer m.inFlight.Dec()
		ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)

		next.ServeHTTP(ww, r)

		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		route := "unmatched"
		if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
			route = rc.RoutePattern()
		}
		m.requests.WithLabelValues(route, r.Method, strconv.Itoa(status)).Inc()
		m.seconds.WithLabelValues(route, r.Method).Observe(time.Since(start).Seconds())
	})
}

// WatchPool reports a Postgres pool: how many connections it may have, how
// many it has, how many are in use, and how often and how long requests have
// had to wait for one. A pool whose waits are climbing is the first sign of
// the database being the limit.
func (m *Metrics) WatchPool(name string, pool *pgxpool.Pool) {
	labels := prometheus.Labels{"pool": name}
	gauge := func(metric, help string, read func(*pgxpool.Stat) float64) {
		m.registry.MustRegister(prometheus.NewGaugeFunc(
			prometheus.GaugeOpts{Name: metric, Help: help, ConstLabels: labels},
			func() float64 { return read(pool.Stat()) },
		))
	}
	counter := func(metric, help string, read func(*pgxpool.Stat) float64) {
		m.registry.MustRegister(prometheus.NewCounterFunc(
			prometheus.CounterOpts{Name: metric, Help: help, ConstLabels: labels},
			func() float64 { return read(pool.Stat()) },
		))
	}
	gauge("maach_db_pool_max_connections", "The most connections the pool may hold.", func(s *pgxpool.Stat) float64 { return float64(s.MaxConns()) })
	gauge("maach_db_pool_connections", "Connections the pool holds, idle or in use.", func(s *pgxpool.Stat) float64 { return float64(s.TotalConns()) })
	gauge("maach_db_pool_connections_in_use", "Connections a request is using right now.", func(s *pgxpool.Stat) float64 { return float64(s.AcquiredConns()) })
	counter("maach_db_pool_acquires_total", "Times a connection was taken from the pool.", func(s *pgxpool.Stat) float64 { return float64(s.AcquireCount()) })
	counter("maach_db_pool_waits_total", "Times a request had to wait because every connection was in use.", func(s *pgxpool.Stat) float64 { return float64(s.EmptyAcquireCount()) })
	counter("maach_db_pool_wait_seconds_total", "Time requests have spent getting a connection, waiting included.", func(s *pgxpool.Stat) float64 { return s.AcquireDuration().Seconds() })
}

// WatchRedis reports the Redis client's pool in the same terms.
func (m *Metrics) WatchRedis(client *goredis.Client) {
	gauge := func(metric, help string, read func(*goredis.PoolStats) float64) {
		m.registry.MustRegister(prometheus.NewGaugeFunc(
			prometheus.GaugeOpts{Name: metric, Help: help},
			func() float64 { return read(client.PoolStats()) },
		))
	}
	counter := func(metric, help string, read func(*goredis.PoolStats) float64) {
		m.registry.MustRegister(prometheus.NewCounterFunc(
			prometheus.CounterOpts{Name: metric, Help: help},
			func() float64 { return read(client.PoolStats()) },
		))
	}
	gauge("maach_redis_pool_connections", "Connections the Redis pool holds, idle or in use.", func(s *goredis.PoolStats) float64 { return float64(s.TotalConns) })
	gauge("maach_redis_pool_connections_idle", "Connections the Redis pool holds that nothing is using.", func(s *goredis.PoolStats) float64 { return float64(s.IdleConns) })
	counter("maach_redis_pool_timeouts_total", "Times a command gave up waiting for a Redis connection.", func(s *goredis.PoolStats) float64 { return float64(s.Timeouts) })
	counter("maach_redis_pool_misses_total", "Times a new Redis connection had to be made because none was free.", func(s *goredis.PoolStats) float64 { return float64(s.Misses) })
}

// Gauge reports one more number, read each time the metrics are scraped.
func (m *Metrics) Gauge(name, help string, read func() float64) {
	m.registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, read))
}

// Handler serves the numbers at /metrics and the Go profiler under
// /debug/pprof. It is for an address that only the monitoring system and an
// engineer with access to the cluster can reach: a profile is a look inside
// the process, and neither is anything a customer's browser should be able to
// ask for.
func (m *Metrics) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{}))
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}
