package config

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"goigniter/system"
)

type testFilter struct{}

func (testFilter) Before(*system.RequestContext) bool { return true }
func (testFilter) After(*system.RequestContext)       {}

func TestFiltersConfigRequiresAliasesForGlobalGroups(t *testing.T) {
	router := system.NewRouter()
	filters := FiltersConfig{
		Aliases:      map[string]system.Filter{},
		GlobalBefore: []string{"missing"},
	}
	if err := filters.Register(router); err == nil {
		t.Fatal("global filters without aliases should be rejected")
	}
}

func TestFiltersConfigRegistersAliasesAndGlobalCORS(t *testing.T) {
	router := system.NewRouter()
	appConfig := Config{}
	appConfig.Security.CORSOrigins = "https://app.example.test"
	appConfig.Security.ContentSecurityPolicy = "default-src 'self'; img-src 'none'"
	appConfig.Security.LoginRateLimit = 5
	appConfig.Security.RegisterRateLimit = 3
	appConfig.Security.AvatarRateLimit = 10
	appConfig.Security.RateLimitWindow = time.Minute

	filters := DefaultFilters(appConfig, nil)
	filters.Aliases["test"] = testFilter{}
	if err := filters.Register(router); err != nil {
		t.Fatal(err)
	}

	router.Get("/", func(*system.BaseController) {}, "test")

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://app.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Header().Get("Access-Control-Allow-Origin") != "https://app.example.test" {
		t.Fatalf("global CORS filter was not applied: headers=%v", response.Header())
	}
	if response.Header().Get("Content-Security-Policy") != appConfig.Security.ContentSecurityPolicy {
		t.Fatalf("configured CSP was not applied: headers=%v", response.Header())
	}
}

func TestShieldManagementRoutesRequireAuthentication(t *testing.T) {
	appConfig := Config{}
	router := system.NewRouter()
	if err := DefaultFilters(appConfig, nil).Register(router); err != nil {
		t.Fatal(err)
	}
	RegisterRoutes(router, appConfig)

	request := httptest.NewRequest(http.MethodGet, "/auth/groups", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("group management must require authentication, got status %d", response.Code)
	}
}
