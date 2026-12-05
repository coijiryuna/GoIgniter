package system

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRequestLoggingMiddlewareSetsServerRequestIDAndLogsResponseMetrics(t *testing.T) {
	var logOutput strings.Builder
	logger := slog.New(slog.NewJSONHandler(&logOutput, nil))
	request := httptest.NewRequest(http.MethodPost, "/widgets?secret=value", strings.NewReader("input"))
	request.Header.Set("X-Request-ID", "client-controlled")
	response := httptest.NewRecorder()

	handler := RequestLoggingMiddleware(logger, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := RequestIDFromRequest(request)
		if requestID == "" || requestID == "client-controlled" {
			t.Errorf("expected a server-generated request ID, got %q", requestID)
		}
		writer.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(writer, "created")
	}))
	handler.ServeHTTP(response, request)

	requestID := response.Header().Get("X-Request-ID")
	if requestID == "" || requestID == "client-controlled" {
		t.Fatalf("expected server-generated response request ID, got %q", requestID)
	}
	if response.Code != http.StatusCreated || response.Body.String() != "created" {
		t.Fatalf("unexpected response: status=%d body=%q", response.Code, response.Body.String())
	}

	var entry map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(logOutput.String())), &entry); err != nil {
		t.Fatalf("decode structured request log: %v", err)
	}
	if entry["msg"] != "http request" ||
		entry["request_id"] != requestID ||
		entry["method"] != http.MethodPost ||
		entry["path"] != "/widgets" ||
		entry["status_code"] != float64(http.StatusCreated) ||
		entry["bytes_written"] != float64(len("created")) {
		t.Fatalf("request log is missing expected fields: %#v", entry)
	}
	if _, ok := entry["duration_ms"].(float64); !ok {
		t.Fatalf("request duration missing from log: %#v", entry)
	}
	if strings.Contains(logOutput.String(), "secret=value") {
		t.Fatal("request log must not include query parameters")
	}
}

func TestRequestLoggingMiddlewareForwardsFlush(t *testing.T) {
	response := httptest.NewRecorder()
	handler := RequestLoggingMiddleware(nil, http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		flusher, ok := writer.(http.Flusher)
		if !ok {
			t.Error("response writer should preserve flushing support")
			return
		}
		flusher.Flush()
	}))
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if !response.Flushed {
		t.Fatal("expected response to be flushed")
	}
}

func TestAppRunContextGracefullyWaitsForActiveRequest(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp()
	app.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseRequest) }) }
	app.Router.Get("/slow", func(controller *BaseController) {
		close(requestStarted)
		<-releaseRequest
		_, _ = io.WriteString(controller.Writer, "done")
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		release()
	})
	serverDone := make(chan error, 1)
	go func() {
		serverDone <- app.serve(ctx, listener)
	}()

	responseDone := make(chan error, 1)
	go func() {
		response, err := http.Get("http://" + listener.Addr().String() + "/slow")
		if err != nil {
			responseDone <- err
			return
		}
		defer response.Body.Close()
		_, err = io.Copy(io.Discard, response.Body)
		responseDone <- err
	}()

	select {
	case <-requestStarted:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("request did not reach handler")
	}
	cancel()

	select {
	case err := <-serverDone:
		t.Fatalf("server exited before active request completed: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	release()
	select {
	case err := <-responseDone:
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("request did not finish")
	}
	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatalf("graceful shutdown failed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not stop after the request completed")
	}
}
