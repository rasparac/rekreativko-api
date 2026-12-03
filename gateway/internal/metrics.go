package gateway

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Metrics struct {
	// HTTP metrics
	HTTPRequestTotal    *prometheus.CounterVec
	HTTPRequestDuration *prometheus.HistogramVec
	HTTPResponseSize    *prometheus.HistogramVec
	HTTPRequestSize     *prometheus.HistogramVec

	// AppKeyRejections counts requests with a missing or invalid X-App-Key.
	// enforced is false while the check only reports.
	AppKeyRejections *prometheus.CounterVec

	// AppVersionRejections counts requests from an app version below the minimum of its platform (or without a
	// readable version). platform is one of the configured platforms, reason one of too_old, missing, invalid;
	// enforced is false while the check only reports.
	AppVersionRejections *prometheus.CounterVec
}

func New() *Metrics {
	return &Metrics{
		HTTPRequestTotal: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "http_requests_total",
				Help: "Total number of HTTP requests",
			},
			[]string{"method", "path", "status"},
		),
		HTTPRequestDuration: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "http_request_duration_seconds",
				Help:    "Duration of HTTP requests in seconds",
				Buckets: prometheus.DefBuckets,
			},
			[]string{"method", "path", "status"},
		),
		HTTPResponseSize: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "http_response_size_bytes",
				Help:    "Size of HTTP responses in bytes",
				Buckets: prometheus.ExponentialBuckets(100, 10, 7),
			},
			[]string{"method", "path", "status"},
		),
		HTTPRequestSize: promauto.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "http_request_size_bytes",
				Help:    "Size of HTTP requests in bytes",
				Buckets: prometheus.ExponentialBuckets(100, 10, 7),
			},
			[]string{"method", "path"},
		),
		AppKeyRejections: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "gateway_app_key_rejections_total",
				Help: "Requests with a missing or invalid app key",
			},
			[]string{"reason", "enforced"},
		),
		AppVersionRejections: promauto.NewCounterVec(
			prometheus.CounterOpts{
				Name: "gateway_app_version_rejections_total",
				Help: "Requests from an app version below the minimum of its platform",
			},
			[]string{"platform", "reason", "enforced"},
		),
	}
}

func (m *Metrics) RequestSize() *prometheus.HistogramVec {
	return m.HTTPRequestSize
}

func (m *Metrics) RequestTotal() *prometheus.CounterVec {
	return m.HTTPRequestTotal
}

func (m *Metrics) RequestDuration() *prometheus.HistogramVec {
	return m.HTTPRequestDuration
}

func (m *Metrics) ResponseSize() *prometheus.HistogramVec {
	return m.HTTPResponseSize
}
