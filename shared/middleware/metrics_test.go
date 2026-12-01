package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type testHTTPMetrics struct {
	requestSize, requestDuration, responseSize *prometheus.HistogramVec
	requestTotal                               *prometheus.CounterVec
}

func newTestHTTPMetrics() *testHTTPMetrics {
	labels := []string{"method", "path", "status"}
	return &testHTTPMetrics{
		requestSize:     prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "request_size"}, []string{"method", "path"}),
		requestDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "request_duration"}, labels),
		responseSize:    prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "response_size"}, labels),
		requestTotal:    prometheus.NewCounterVec(prometheus.CounterOpts{Name: "request_total"}, labels),
	}
}

func (m *testHTTPMetrics) RequestSize() *prometheus.HistogramVec     { return m.requestSize }
func (m *testHTTPMetrics) RequestTotal() *prometheus.CounterVec      { return m.requestTotal }
func (m *testHTTPMetrics) RequestDuration() *prometheus.HistogramVec { return m.requestDuration }
func (m *testHTTPMetrics) ResponseSize() *prometheus.HistogramVec    { return m.responseSize }

// countSeries returns how many series the collector currently holds.
func countSeries(c prometheus.Collector) int {
	ch := make(chan prometheus.Metric, 16)
	go func() {
		c.Collect(ch)
		close(ch)
	}()

	n := 0
	for range ch {
		n++
	}
	return n
}

func TestMetrics_EventStreamsStayOutOfTheLatencyHistograms(t *testing.T) {
	tests := []struct {
		name         string
		contentType  string
		wantObserved int
	}{
		{"ordinary response is observed", "application/json", 1},
		{"event stream is not", "text/event-stream", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestHTTPMetrics()
			handler := Metrics(m)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tt.contentType)
				_, _ = w.Write([]byte("data"))
			}))

			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))

			assert.Equal(t, 1, countSeries(m.requestTotal), "every request is counted")
			assert.Equal(t, tt.wantObserved, countSeries(m.requestDuration))
			assert.Equal(t, tt.wantObserved, countSeries(m.responseSize))
		})
	}
}

// pathLabels returns every value the collector holds for its "path" label.
func pathLabels(t *testing.T, c prometheus.Collector) map[string]struct{} {
	t.Helper()
	reg := prometheus.NewRegistry()
	require.NoError(t, reg.Register(c))
	families, err := reg.Gather()
	require.NoError(t, err)

	paths := map[string]struct{}{}
	for _, f := range families {
		for _, metric := range f.GetMetric() {
			for _, l := range metric.GetLabel() {
				if l.GetName() == "path" {
					paths[l.GetValue()] = struct{}{}
				}
			}
		}
	}
	return paths
}

func TestRoutePattern(t *testing.T) {
	tests := []struct {
		pattern string
		want    string
	}{
		{"GET /api/v1/activity-groups/{id}", "/api/v1/activity-groups/{id}"},
		{"POST /api/v1/register", "/api/v1/register"},
		{"/api/v1/blocks", "/api/v1/blocks"},
		{"DELETE /api/v1/x/{a}/y/{b}", "/api/v1/x/{a}/y/{b}"},
		{"", UnmatchedPath},
		{"/", UnmatchedPath},
		{"GET /", UnmatchedPath},
	}
	for _, tt := range tests {
		t.Run(tt.pattern, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/whatever", nil)
			r.Pattern = tt.pattern
			assert.Equal(t, tt.want, RoutePattern(r))
		})
	}
}

// One label value per route, not per URL: every id would otherwise add about 25 series (a counter and three
// histograms) to the process and to Prometheus, for as long as the process lives.
func TestMetrics_ManyIDsOneRouteOneLabel(t *testing.T) {
	m := newTestHTTPMetrics()
	mux := http.NewServeMux()
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) })
	// the chain is applied per route, after the mux matched it, as the services register their routes
	mux.Handle("GET /items/{id}", Metrics(m)(ok))
	mux.Handle("POST /items", Metrics(m)(ok))

	for i := 0; i < 200; i++ {
		mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/items/"+uuid.NewString(), nil))
	}
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/items/42", nil))
	mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/items", strings.NewReader(`{"a":1}`)))

	want := map[string]struct{}{"/items/{id}": {}, "/items": {}}
	assert.Equal(t, want, pathLabels(t, m.requestTotal))
	assert.Equal(t, want, pathLabels(t, m.requestDuration))
	assert.Equal(t, want, pathLabels(t, m.responseSize))
	assert.Equal(t, map[string]struct{}{"/items": {}}, pathLabels(t, m.requestSize), "only the request with a body has a size")
	assert.Equal(t, 2, countSeries(m.requestTotal), "one counter series per method, route and status")
}

func TestMetrics_AnUnroutedRequestIsUnmatched(t *testing.T) {
	m := newTestHTTPMetrics()
	handler := Metrics(m)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	for _, p := range []string{"/a/1", "/b/2", "/c/3"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, p, nil))
	}

	assert.Equal(t, map[string]struct{}{UnmatchedPath: {}}, pathLabels(t, m.requestTotal))
	assert.Equal(t, 1, countSeries(m.requestTotal))
}

func TestMetrics_PathLabelerReplacesTheRoutePattern(t *testing.T) {
	m := newTestHTTPMetrics()
	handler := Metrics(m, WithPathLabeler(func(*http.Request) string { return "/prefix" }))(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/prefix/a/1", nil))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/prefix/b/2", nil))

	assert.Equal(t, map[string]struct{}{"/prefix": {}}, pathLabels(t, m.requestTotal))
}
