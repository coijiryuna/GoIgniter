package system

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouterSupportsPatchAndHead(t *testing.T) {
	router := NewRouter()
	router.Patch("/items/:id", func(controller *BaseController) {
		_, _ = io.WriteString(controller.Writer, "patched "+controller.Param("id"))
	})
	router.Get("/items/:id", func(controller *BaseController) {
		_, _ = io.WriteString(controller.Writer, "item "+controller.Param("id"))
	})
	router.AddRoute(" get ", "/normalized", func(controller *BaseController) {
		_, _ = io.WriteString(controller.Writer, "normalized")
	})

	patchResponse := httptest.NewRecorder()
	router.ServeHTTP(patchResponse, httptest.NewRequest(http.MethodPatch, "/items/42", nil))
	if patchResponse.Code != http.StatusOK || patchResponse.Body.String() != "patched 42" {
		t.Fatalf("unexpected PATCH response: status=%d body=%q", patchResponse.Code, patchResponse.Body.String())
	}

	headResponse := httptest.NewRecorder()
	router.ServeHTTP(headResponse, httptest.NewRequest(http.MethodHead, "/items/42", nil))
	if headResponse.Code != http.StatusOK || headResponse.Body.Len() != 0 {
		t.Fatalf("HEAD should reuse GET status without a body: status=%d body=%q", headResponse.Code, headResponse.Body.String())
	}

	normalizedResponse := httptest.NewRecorder()
	router.ServeHTTP(normalizedResponse, httptest.NewRequest(http.MethodGet, "/normalized", nil))
	if normalizedResponse.Code != http.StatusOK || normalizedResponse.Body.String() != "normalized" {
		t.Fatalf("AddRoute should normalize method names: status=%d body=%q", normalizedResponse.Code, normalizedResponse.Body.String())
	}
}

type orderedTestFilter struct {
	name  string
	calls *[]string
}

func (f orderedTestFilter) Before(*RequestContext) bool {
	*f.calls = append(*f.calls, f.name+":before")
	return true
}

func (f orderedTestFilter) After(*RequestContext) {
	*f.calls = append(*f.calls, f.name+":after")
}

func TestRouterSupportsSeparateGlobalBeforeAndAfterFilters(t *testing.T) {
	router := NewRouter()
	var calls []string
	router.RegisterFilter("before", orderedTestFilter{name: "before", calls: &calls})
	router.RegisterFilter("after", orderedTestFilter{name: "after", calls: &calls})
	router.RegisterGlobalBeforeFilter("before")
	router.RegisterGlobalAfterFilter("after")
	router.Get("/", func(*BaseController) {
		calls = append(calls, "handler")
	})

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	want := []string{"before:before", "handler", "after:after"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Fatalf("unexpected global filter phases: got %v, want %v", calls, want)
	}
}

func TestRouterReturnsOptionsAndMethodNotAllowed(t *testing.T) {
	router := NewRouter()
	router.Get("/items", func(*BaseController) {})
	router.Post("/items", func(*BaseController) {})

	options := httptest.NewRecorder()
	router.ServeHTTP(options, httptest.NewRequest(http.MethodOptions, "/items", nil))
	if options.Code != http.StatusNoContent || options.Header().Get("Allow") != "GET, HEAD, OPTIONS, POST" {
		t.Fatalf("unexpected OPTIONS response: status=%d allow=%q", options.Code, options.Header().Get("Allow"))
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/items", nil))
	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET, HEAD, OPTIONS, POST" {
		t.Fatalf("unexpected 405 response: status=%d allow=%q", response.Code, response.Header().Get("Allow"))
	}

	notFound := httptest.NewRecorder()
	router.ServeHTTP(notFound, httptest.NewRequest(http.MethodDelete, "/missing", nil))
	if notFound.Code != http.StatusNotFound {
		t.Fatalf("unknown paths should return 404, got %d", notFound.Code)
	}
}

func TestNamedRoutesGenerateEscapedURLsWithoutMutatingParams(t *testing.T) {
	router := NewRouter()
	if err := router.AddNamedRoute("users.show", http.MethodGet, "/users/:id", func(controller *BaseController) {
		_, _ = io.WriteString(controller.Writer, controller.Param("id"))
	}); err != nil {
		t.Fatal(err)
	}

	params := map[string]string{"id": "user 42"}
	path, err := router.URLFor("users.show", params)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/users/user%2042" || params["id"] != "user 42" {
		t.Fatalf("unexpected URL or mutated params: path=%q params=%v", path, params)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != http.StatusOK || response.Body.String() != "user 42" {
		t.Fatalf("generated URL did not resolve: status=%d body=%q", response.Code, response.Body.String())
	}
}

func TestNamedRouteValidationAndGroups(t *testing.T) {
	router := NewRouter()
	handler := func(*BaseController) {}
	if err := router.AddNamedRoute("users.show", http.MethodGet, "/users/:id", handler); err != nil {
		t.Fatal(err)
	}
	if err := router.AddNamedRoute("users.show", http.MethodGet, "/other", handler); err == nil {
		t.Fatal("duplicate route names should be rejected")
	}
	if err := router.AddNamedRoute("bad.param", http.MethodGet, "/users/:invalid-name", handler); err == nil {
		t.Fatal("invalid route parameter names should be rejected")
	}
	if err := router.AddNamedRoute("duplicate.param", http.MethodGet, "/users/:id/orders/:id", handler); err == nil {
		t.Fatal("duplicate route parameter names should be rejected")
	}
	if _, err := router.URLFor("users.show", map[string]string{"id": "a/b"}); err == nil {
		t.Fatal("route parameters must not cross path segments")
	}
	if _, err := router.URLFor("users.show", map[string]string{"id": "42", "extra": "value"}); err == nil {
		t.Fatal("unexpected URL parameters should be rejected")
	}
	if _, err := router.URLFor("missing", nil); err == nil {
		t.Fatal("unknown route names should be rejected")
	}

	if err := router.Group("/admin", func(group *Router) {
		if err := group.AddNamedRoute("admin.users", http.MethodGet, "/users/:id", handler); err != nil {
			t.Fatal(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if path, err := router.URLFor("admin.users", map[string]string{"id": "9"}); err != nil || path != "/admin/users/9" {
		t.Fatalf("unexpected grouped URL: path=%q error=%v", path, err)
	}
	if err := router.Group("/other", func(group *Router) {
		if err := group.AddNamedRoute("users.show", http.MethodGet, "/users/:id", handler); err != nil {
			t.Fatal(err)
		}
	}); err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("group should propagate duplicate names, got %v", err)
	}
}
