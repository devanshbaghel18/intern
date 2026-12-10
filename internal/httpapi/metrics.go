package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

var defaultLatencyBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1.0, 2.5, 5.0, 10.0,
}

type httpReqKey struct {
	method string
	path   string
	status string
}

type httpLatencyKey struct {
	method string
	path   string
}

type histogramData struct {
	buckets []uint64
	sum     float64
	count   uint64
}

type scanKey struct {
	scope  string
	result string
}

type errKey struct {
	code   string
	status string
}

type metricsCtxKey struct{}

func metricsFromContext(ctx context.Context) *Metrics {
	if ctx == nil {
		return nil
	}
	m, _ := ctx.Value(metricsCtxKey{}).(*Metrics)
	return m
}

// Metrics collects lightweight, PII-free Prometheus-compatible telemetry for the HTTP API.
type Metrics struct {
	mu             sync.Mutex
	httpRequests   map[httpReqKey]uint64
	httpLatencies  map[httpLatencyKey]*histogramData
	discoveryScans map[scanKey]uint64
	appErrors      map[errKey]uint64
}

// NewMetrics constructs an isolated Metrics collector.
func NewMetrics() *Metrics {
	return &Metrics{
		httpRequests:   make(map[httpReqKey]uint64),
		httpLatencies:  make(map[httpLatencyKey]*histogramData),
		discoveryScans: make(map[scanKey]uint64),
		appErrors:      make(map[errKey]uint64),
	}
}

// RecordHTTPRequest records a completed HTTP request count and latency observation.
func (m *Metrics) RecordHTTPRequest(method, routePattern string, status int, duration time.Duration) {
	if m == nil {
		return
	}
	if routePattern == "" {
		routePattern = "unmatched"
	}
	statusStr := strconv.Itoa(status)
	secs := duration.Seconds()

	m.mu.Lock()
	defer m.mu.Unlock()

	m.httpRequests[httpReqKey{method: method, path: routePattern, status: statusStr}]++

	lk := httpLatencyKey{method: method, path: routePattern}
	hd, ok := m.httpLatencies[lk]
	if !ok {
		hd = &histogramData{buckets: make([]uint64, len(defaultLatencyBuckets))}
		m.httpLatencies[lk] = hd
	}
	for i, bound := range defaultLatencyBuckets {
		if secs <= bound {
			hd.buckets[i]++
		}
	}
	hd.sum += secs
	hd.count++
}

// RecordDiscoveryScan records a discovery scan trigger ("company" or "all") and its outcome ("queued" or "error").
func (m *Metrics) RecordDiscoveryScan(scope, result string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.discoveryScans[scanKey{scope: scope, result: result}]++
}

// RecordError records an API error response by static error code and HTTP status.
func (m *Metrics) RecordError(code string, status int) {
	if m == nil {
		return
	}
	if code == "" {
		code = "UNKNOWN"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.appErrors[errKey{code: code, status: strconv.Itoa(status)}]++
}

// Middleware instruments every HTTP request with request counts and latency histograms.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		ctx := context.WithValue(r.Context(), metricsCtxKey{}, m)
		next.ServeHTTP(ww, r.WithContext(ctx))

		routePattern := "unmatched"
		if rctx := chi.RouteContext(r.Context()); rctx != nil {
			if pattern := rctx.RoutePattern(); pattern != "" {
				routePattern = pattern
			}
		}
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		m.RecordHTTPRequest(r.Method, routePattern, status, time.Since(start))
	})
}

// Handler serves metrics in Prometheus text exposition format (v0.0.4).
func (m *Metrics) Handler(w http.ResponseWriter, _ *http.Request) {
	var b strings.Builder

	m.mu.Lock()
	// Snapshot and sort keys deterministically while holding the lock.
	reqKeys := make([]httpReqKey, 0, len(m.httpRequests))
	for k := range m.httpRequests {
		reqKeys = append(reqKeys, k)
	}
	sort.Slice(reqKeys, func(i, j int) bool {
		if reqKeys[i].method != reqKeys[j].method {
			return reqKeys[i].method < reqKeys[j].method
		}
		if reqKeys[i].path != reqKeys[j].path {
			return reqKeys[i].path < reqKeys[j].path
		}
		return reqKeys[i].status < reqKeys[j].status
	})

	latKeys := make([]httpLatencyKey, 0, len(m.httpLatencies))
	for k := range m.httpLatencies {
		latKeys = append(latKeys, k)
	}
	sort.Slice(latKeys, func(i, j int) bool {
		if latKeys[i].method != latKeys[j].method {
			return latKeys[i].method < latKeys[j].method
		}
		return latKeys[i].path < latKeys[j].path
	})

	scanKeys := make([]scanKey, 0, len(m.discoveryScans))
	for k := range m.discoveryScans {
		scanKeys = append(scanKeys, k)
	}
	sort.Slice(scanKeys, func(i, j int) bool {
		if scanKeys[i].scope != scanKeys[j].scope {
			return scanKeys[i].scope < scanKeys[j].scope
		}
		return scanKeys[i].result < scanKeys[j].result
	})

	errKeys := make([]errKey, 0, len(m.appErrors))
	for k := range m.appErrors {
		errKeys = append(errKeys, k)
	}
	sort.Slice(errKeys, func(i, j int) bool {
		if errKeys[i].code != errKeys[j].code {
			return errKeys[i].code < errKeys[j].code
		}
		return errKeys[i].status < errKeys[j].status
	})

	b.WriteString("# HELP internpilot_http_requests_total Total number of HTTP requests processed.\n")
	b.WriteString("# TYPE internpilot_http_requests_total counter\n")
	for _, k := range reqKeys {
		fmt.Fprintf(&b, "internpilot_http_requests_total{method=%q,path=%q,status=%q} %d\n",
			promLabel(k.method), promLabel(k.path), promLabel(k.status), m.httpRequests[k])
	}

	b.WriteString("# HELP internpilot_http_request_duration_seconds HTTP request latency in seconds.\n")
	b.WriteString("# TYPE internpilot_http_request_duration_seconds histogram\n")
	for _, k := range latKeys {
		hd := m.httpLatencies[k]
		mLabel := promLabel(k.method)
		pLabel := promLabel(k.path)
		for i, bound := range defaultLatencyBuckets {
			fmt.Fprintf(&b, "internpilot_http_request_duration_seconds_bucket{method=%q,path=%q,le=%q} %d\n",
				mLabel, pLabel, strconv.FormatFloat(bound, 'g', -1, 64), hd.buckets[i])
		}
		fmt.Fprintf(&b, "internpilot_http_request_duration_seconds_bucket{method=%q,path=%q,le=\"+Inf\"} %d\n",
			mLabel, pLabel, hd.count)
		fmt.Fprintf(&b, "internpilot_http_request_duration_seconds_sum{method=%q,path=%q} %g\n",
			mLabel, pLabel, hd.sum)
		fmt.Fprintf(&b, "internpilot_http_request_duration_seconds_count{method=%q,path=%q} %d\n",
			mLabel, pLabel, hd.count)
	}

	b.WriteString("# HELP internpilot_discovery_scans_total Total number of discovery scan requests triggered.\n")
	b.WriteString("# TYPE internpilot_discovery_scans_total counter\n")
	for _, k := range scanKeys {
		fmt.Fprintf(&b, "internpilot_discovery_scans_total{scope=%q,result=%q} %d\n",
			promLabel(k.scope), promLabel(k.result), m.discoveryScans[k])
	}

	b.WriteString("# HELP internpilot_application_errors_total Total number of HTTP API error responses.\n")
	b.WriteString("# TYPE internpilot_application_errors_total counter\n")
	for _, k := range errKeys {
		fmt.Fprintf(&b, "internpilot_application_errors_total{code=%q,status=%q} %d\n",
			promLabel(k.code), promLabel(k.status), m.appErrors[k])
	}
	m.mu.Unlock()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

func promLabel(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return s
}
