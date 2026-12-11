package system

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type debugToolbarTestFilter struct{}

func (debugToolbarTestFilter) Before(*RequestContext) bool { return true }
func (debugToolbarTestFilter) After(*RequestContext)       {}

func TestDebugToolbarIncludesRequestDiagnosticsInDevelopment(t *testing.T) {
	resetFeatureSQLDriver()
	db := openFeatureTestDB(t, "postgres")
	app := NewApp()
	app.Debug = true
	app.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	app.Router.RegisterFilter("test-filter", debugToolbarTestFilter{})
	app.Router.Get("/users/:id", func(base *BaseController) {
		if _, err := db.WithContext(base.Request.Context()).Table("users").Get(); err != nil {
			t.Errorf("query failed: %v", err)
		}
		base.Writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(base.Writer, "<html><body>ok</body></html>")
	}, "test-filter")

	response := httptest.NewRecorder()
	app.handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/users/7", nil))

	body := response.Body.String()
	for _, expected := range []string{
		"<html><body>ok",
		`id="goigniter-debug-toolbar"`,
		"GET /users/:id",
		"test-filter",
		"Database queries",
		"Query 1",
		"Process heap",
		"Duration",
		`href="/public/debug-toolbar.css"`,
		`src="/public/debug-toolbar.js"`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("development response missing %q: %s", expected, body)
		}
	}
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status: %d", response.Code)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("debug response should not be cached: %q", response.Header().Get("Cache-Control"))
	}
}

func TestDebugToolbarDoesNotModifyIneligibleResponses(t *testing.T) {
	tests := []struct {
		name       string
		debug      bool
		path       string
		content    string
		status     int
		wantStatus int
	}{
		{name: "production", path: "/page", content: "text/html", wantStatus: http.StatusOK},
		{name: "non-html", debug: true, path: "/page", content: "application/json", wantStatus: http.StatusOK},
		{name: "not-found", debug: true, path: "/missing", content: "text/html", wantStatus: http.StatusNotFound},
		{name: "non-ok", debug: true, path: "/created", content: "text/html", status: http.StatusCreated, wantStatus: http.StatusCreated},
		{name: "large-response", debug: true, path: "/large", content: "text/html", wantStatus: http.StatusOK},
		{name: "streaming", debug: true, path: "/stream", content: "text/html", wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := NewApp()
			app.Debug = test.debug
			app.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
			app.Router.Get("/page", func(base *BaseController) {
				base.Writer.Header().Set("Content-Type", test.content)
				_, _ = io.WriteString(base.Writer, "<html><body>page</body></html>")
			})
			app.Router.Get("/created", func(base *BaseController) {
				base.Writer.Header().Set("Content-Type", test.content)
				base.Writer.WriteHeader(test.status)
				_, _ = io.WriteString(base.Writer, "<html><body>page</body></html>")
			})
			app.Router.Get("/large", func(base *BaseController) {
				base.Writer.Header().Set("Content-Type", test.content)
				_, _ = io.WriteString(base.Writer, "<html><body>"+strings.Repeat("x", debugToolbarMaxResponseBytes)+"</body></html>")
			})
			app.Router.Get("/stream", func(base *BaseController) {
				base.Writer.Header().Set("Content-Type", test.content)
				_, _ = io.WriteString(base.Writer, "<html><body>stream")
				if flusher, ok := base.Writer.(http.Flusher); ok {
					flusher.Flush()
				}
				_, _ = io.WriteString(base.Writer, "</body></html>")
			})

			response := httptest.NewRecorder()
			app.handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))

			if response.Code != test.wantStatus {
				t.Fatalf("unexpected status: got %d want %d", response.Code, test.wantStatus)
			}
			if strings.Contains(response.Body.String(), `id="goigniter-debug-toolbar"`) {
				t.Fatalf("ineligible response was modified: %s", response.Body.String()[:min(response.Body.Len(), 200)])
			}
		})
	}
}
