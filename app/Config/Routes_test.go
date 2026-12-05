package config

import (
	"goigniter/system"
	"net/http"
	"net/http/httptest"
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
