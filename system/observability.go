package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

const (
	HealthPath    = "/healthz"
	ReadinessPath = "/readyz"
	MetricsPath   = "/metrics"

	metricMethodCount = 10
	metricStatusCount = 600
)

var metricMethods = [metricMethodCount]string{
	http.MethodGet,
	http.MethodHead,
	http.MethodPost,
	http.MethodPut,
	http.MethodPatch,
	http.MethodDelete,
	http.MethodConnect,
	http.MethodOptions,
	http.MethodTrace,
	"OTHER",
}

// HTTPMetrics stores bounded-cardinality request counters and duration totals.
type HTTPMetrics struct {
	requests  [metricMethodCount][metricStatusCount]atomic.Uint64
	durations [metricMethodCount][metricStatusCount]atomic.Uint64
	bytes     [metricMethodCount]atomic.Uint64
}

func NewHTTPMetrics() *HTTPMetrics {
	return &HTTPMetrics{}
}

func (m *HTTPMetrics) record(method string, status int, bytes int64, duration time.Duration) {
	methodIndex := metricMethodIndex(method)
	if status < 100 || status >= metricStatusCount {
		status = http.StatusInternalServerError
	}
	m.requests[methodIndex][status].Add(1)
	m.durations[methodIndex][status].Add(uint64(max(duration.Nanoseconds(), 0)))
	if bytes > 0 {
		m.bytes[methodIndex].Add(uint64(bytes))
	}
}

func (m *HTTPMetrics) Handler() http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		var output strings.Builder
		output.WriteString("# HELP goigniter_http_requests_total Total HTTP requests.\n")
		output.WriteString("# TYPE goigniter_http_requests_total counter\n")
		for methodIndex, method := range metricMethods {
			for status := 100; status < metricStatusCount; status++ {
				count := m.requests[methodIndex][status].Load()
				if count == 0 {
					continue
				}
				fmt.Fprintf(&output, "goigniter_http_requests_total{method=%q,status=%q} %d\n", method, fmt.Sprint(status), count)
			}
		}
		output.WriteString("# HELP goigniter_http_response_bytes_total Total response bytes written.\n")
		output.WriteString("# TYPE goigniter_http_response_bytes_total counter\n")
		for methodIndex, method := range metricMethods {
			fmt.Fprintf(&output, "goigniter_http_response_bytes_total{method=%q} %d\n", method, m.bytes[methodIndex].Load())
		}
		output.WriteString("# HELP goigniter_http_request_duration_seconds_sum Total request duration in seconds.\n")
		output.WriteString("# TYPE goigniter_http_request_duration_seconds_sum counter\n")
		for methodIndex, method := range metricMethods {
			for status := 100; status < metricStatusCount; status++ {
				duration := m.durations[methodIndex][status].Load()
				if duration == 0 {
					continue
				}
				fmt.Fprintf(&output, "goigniter_http_request_duration_seconds_sum{method=%q,status=%q} %g\n",
					method, fmt.Sprint(status), float64(duration)/float64(time.Second))
			}
		}
		_, _ = writer.Write([]byte(output.String()))
	})
}

func metricMethodIndex(method string) int {
	for index, knownMethod := range metricMethods[:metricMethodCount-1] {
		if method == knownMethod {
			return index
		}
	}
	return metricMethodCount - 1
}

// ReadinessCheck reports whether a dependency is ready to serve requests.
type ReadinessCheck func(context.Context) error

type namedReadinessCheck struct {
	name string
	run  ReadinessCheck
}

func (app *App) AddReadinessCheck(name string, check ReadinessCheck) error {
	name = strings.TrimSpace(name)
	if name == "" || check == nil {
		return errors.New("readiness check name and function are required")
	}
	app.readinessMu.Lock()
	defer app.readinessMu.Unlock()
	for _, registered := range app.readinessChecks {
		if registered.name == name {
			return fmt.Errorf("readiness check %q is already registered", name)
		}
	}
	app.readinessChecks = append(app.readinessChecks, namedReadinessCheck{name: name, run: check})
	return nil
}

func healthHandler(writer http.ResponseWriter, request *http.Request) {
	if !allowHealthMethod(writer, request) {
		return
	}
	writeHealthStatus(writer, http.StatusOK, "ok")
}

func (app *App) readinessHandler(writer http.ResponseWriter, request *http.Request) {
	if !allowHealthMethod(writer, request) {
		return
	}
	app.readinessMu.RLock()
	checks := append([]namedReadinessCheck(nil), app.readinessChecks...)
	app.readinessMu.RUnlock()

	timeout := app.ReadinessCheckTimeout
	if timeout <= 0 {
		timeout = DefaultServerOptions().ReadinessCheckTimeout
	}
	ctx, cancel := context.WithTimeout(request.Context(), timeout)
	defer cancel()
	for _, check := range checks {
		if err := check.run(ctx); err != nil {
			slog.Warn("readiness check failed", "check", check.name, "error", err)
			writeHealthStatus(writer, http.StatusServiceUnavailable, "not_ready")
			return
		}
	}
	writeHealthStatus(writer, http.StatusOK, "ready")
}

func allowHealthMethod(writer http.ResponseWriter, request *http.Request) bool {
	if request.Method == http.MethodGet || request.Method == http.MethodHead {
		return true
	}
	writer.Header().Set("Allow", "GET, HEAD")
	http.Error(writer, "Method Not Allowed", http.StatusMethodNotAllowed)
	return false
}

func writeHealthStatus(writer http.ResponseWriter, status int, value string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(map[string]string{"status": value})
}
