package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type (
	httpMetrics interface {
		RequestSize() *prometheus.HistogramVec
		RequestTotal() *prometheus.CounterVec
		RequestDuration() *prometheus.HistogramVec
		ResponseSize() *prometheus.HistogramVec
	}
)

// UnmatchedPath is the "path" label of a request that matched no route.
const UnmatchedPath = "unmatched"

// PathLabeler names a request for the "path" label of the HTTP metrics. It must return one of a small, fixed set
// of values: a label value per distinct URL (one per id) is a new set of series in the process and in Prometheus
// for every id ever requested, and none of them is ever dropped.
type PathLabeler func(r *http.Request) string

type metricsOptions struct {
	pathLabeler PathLabeler
}

// MetricsOption configures Metrics.
type MetricsOption func(*metricsOptions)

// WithPathLabeler replaces RoutePattern as the source of the "path" label, for a service that does not route
// with http.ServeMux (the gateway names the route prefix a request is proxied under).
func WithPathLabeler(l PathLabeler) MetricsOption {
	return func(o *metricsOptions) { o.pathLabeler = l }
}

// RoutePattern is the default PathLabeler: the route template http.ServeMux matched, such as
// "/api/v1/activity-groups/{id}", without its method. It is set before the handler runs, so the middleware chain has
// to be applied per route (mux.Handle(pattern, chain.Then(h))), as the services do. A request the mux did not match
// to a specific route is UnmatchedPath.
func RoutePattern(r *http.Request) string {
	pattern := r.Pattern
	if _, rest, hasMethod := strings.Cut(pattern, " "); hasMethod {
		pattern = rest
	}
	if pattern == "" || pattern == "/" {
		return UnmatchedPath
	}
	return pattern
}

func Metrics(m httpMetrics, opts ...MetricsOption) func(http.Handler) http.Handler {
	o := metricsOptions{pathLabeler: RoutePattern}
	for _, opt := range opts {
		opt(&o)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			path := o.pathLabeler(r)

			rw := newResponseWriter(w)

			if r.ContentLength > 0 {
				m.RequestSize().WithLabelValues(
					r.Method,
					path,
				).Observe(float64(r.ContentLength))
			}

			next.ServeHTTP(rw, r)

			status := strconv.Itoa(rw.statusCode)

			m.RequestTotal().WithLabelValues(
				r.Method,
				path,
				status,
			).Inc()

			// A server-sent-events stream stays open for minutes: its duration
			// and size would only skew the latency histograms. It is still
			// counted above.
			if strings.HasPrefix(rw.Header().Get("Content-Type"), "text/event-stream") {
				return
			}

			duration := time.Since(start).Seconds()

			m.RequestDuration().WithLabelValues(
				r.Method,
				path,
				status,
			).Observe(duration)

			m.ResponseSize().WithLabelValues(
				r.Method,
				path,
				status,
			).Observe(float64(rw.written))
		})
	}
}
