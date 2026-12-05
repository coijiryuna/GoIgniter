package system

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHealthAndReadinessEndpoints(t *testing.T) {
	app := NewApp()
	app.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := app.handler()

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, HealthPath, nil))
	if health.Code != http.StatusOK || health.Body.String() != "{\"status\":\"ok\"}\n" {
		t.Fatalf("unexpected liveness response: status=%d body=%q", health.Code, health.Body.String())
	}

	ready := httptest.NewRecorder()
	handler.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, ReadinessPath, nil))
	if ready.Code != http.StatusOK || ready.Body.String() != "{\"status\":\"ready\"}\n" {
		t.Fatalf("unexpected readiness response: status=%d body=%q", ready.Code, ready.Body.String())
	}

	if err := app.AddReadinessCheck("database", func(context.Context) error {
		return errors.New("private database detail")
	}); err != nil {
		t.Fatal(err)
	}
	failed := httptest.NewRecorder()
	handler.ServeHTTP(failed, httptest.NewRequest(http.MethodGet, ReadinessPath, nil))
	if failed.Code != http.StatusServiceUnavailable || strings.Contains(failed.Body.String(), "private") {
		t.Fatalf("readiness failure should be generic 503: status=%d body=%q", failed.Code, failed.Body.String())
	}

	methodNotAllowed := httptest.NewRecorder()
	handler.ServeHTTP(methodNotAllowed, httptest.NewRequest(http.MethodPost, HealthPath, nil))
	if methodNotAllowed.Code != http.StatusMethodNotAllowed || methodNotAllowed.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("unexpected health method response: status=%d headers=%v", methodNotAllowed.Code, methodNotAllowed.Header())
	}
}

func TestNewAppWithOptionsInjectsServerConfiguration(t *testing.T) {
	options := DefaultServerOptions()
	options.ReadTimeout = 7 * time.Second
	options.ShutdownTimeout = 3 * time.Second
	options.MetricsEnabled = true
	app, err := NewAppWithOptions(options)
	if err != nil {
		t.Fatal(err)
	}
	if app.Server.ReadTimeout != options.ReadTimeout ||
		app.ShutdownTimeout != options.ShutdownTimeout ||
		app.Metrics == nil {
		t.Fatalf("server options were not injected: app=%+v", app)
	}

	options.ReadTimeout = 0
	if _, err := NewAppWithOptions(options); err == nil {
		t.Fatal("invalid server timeout should be rejected")
	}
}

func TestReadinessCheckRegistrationValidatesInputs(t *testing.T) {
	app := NewApp()
	check := func(context.Context) error { return nil }
	if err := app.AddReadinessCheck("database", check); err != nil {
		t.Fatal(err)
	}
	if err := app.AddReadinessCheck(" database ", check); err == nil {
		t.Fatal("duplicate readiness checks should be rejected")
	}
	if err := app.AddReadinessCheck("", check); err == nil {
		t.Fatal("empty readiness check names should be rejected")
	}
	if err := app.AddReadinessCheck("cache", nil); err == nil {
		t.Fatal("nil readiness checks should be rejected")
	}
}

func TestMetricsEndpointIsOptionalAndReportsBoundedMetrics(t *testing.T) {
	app := NewApp()
	app.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	disabled := httptest.NewRecorder()
	app.handler().ServeHTTP(disabled, httptest.NewRequest(http.MethodGet, MetricsPath, nil))
	if disabled.Code != http.StatusNotFound {
		t.Fatalf("metrics should be disabled by default, got status %d", disabled.Code)
	}

	app.EnableMetrics()
	handler := app.handler()
	notFound := httptest.NewRecorder()
	handler.ServeHTTP(notFound, httptest.NewRequest(http.MethodGet, "/missing", nil))

	metrics := httptest.NewRecorder()
	handler.ServeHTTP(metrics, httptest.NewRequest(http.MethodGet, MetricsPath, nil))
	output := metrics.Body.String()
	if metrics.Code != http.StatusOK ||
		!strings.Contains(metrics.Header().Get("Content-Type"), "text/plain") ||
		!strings.Contains(output, `goigniter_http_requests_total{method="GET",status="404"} 1`) ||
		!strings.Contains(output, `goigniter_http_request_duration_seconds_sum{method="GET",status="404"}`) {
		t.Fatalf("metrics response is missing expected request metrics: status=%d body=%q", metrics.Code, output)
	}
	if strings.Contains(output, "/missing") {
		t.Fatal("metrics must not label requests with paths")
	}

	app.Metrics.record("UNBOUNDED-CLIENT-METHOD", http.StatusOK, 1, time.Millisecond)
	bounded := httptest.NewRecorder()
	app.Metrics.Handler().ServeHTTP(bounded, httptest.NewRequest(http.MethodGet, MetricsPath, nil))
	if !strings.Contains(bounded.Body.String(), `goigniter_http_requests_total{method="OTHER",status="200"} 1`) {
		t.Fatal("unknown methods should be grouped under OTHER")
	}
}
