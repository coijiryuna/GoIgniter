package config

import (
	"goigniter/system"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProfileRoutesRequireAuthentication(t *testing.T) {
	router := system.NewRouter()
	router.RegisterFilter("auth", system.AuthFilter{})
	Routes(router)

	for _, route := range []struct {
		method string
		path   string
	}{
		{method: http.MethodGet, path: "/profile"},
		{method: http.MethodPost, path: "/profile/avatar"},
		{method: http.MethodGet, path: "/profile/avatar"},
	} {
		request := httptest.NewRequest(route.method, route.path, nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Errorf("%s %s should require authentication; got %d", route.method, route.path, response.Code)
		}
	}
}

func TestDocumentationRouteServesProjectGuide(t *testing.T) {
	router := system.NewRouter()
	Routes(router)

	request := httptest.NewRequest(http.MethodGet, "/docs", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("documentation route returned status %d", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "text/html; charset=utf-8" {
		t.Fatalf("documentation content type = %q", contentType)
	}
	if !strings.Contains(response.Body.String(), "Panduan framework GoIgniter") {
		t.Fatal("documentation response does not contain the project guide")
	}
}
