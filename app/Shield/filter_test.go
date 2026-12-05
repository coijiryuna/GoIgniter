package shield

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"goigniter/system"
)

func TestPermissionFilterFailsClosedForTokenWithoutScope(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	requestContext := &system.RequestContext{Writer: httptest.NewRecorder(), Request: request}
	setPrincipal(requestContext, Principal{
		UserID:             7,
		TokenAuthenticated: true,
	})
	filter := PermissionFilter{Service: &Service{}, Permission: "users.edit"}
	if filter.Before(requestContext) {
		t.Fatal("a token with no scopes must not pass a permission filter")
	}
	if requestContext.Writer.(*httptest.ResponseRecorder).Code != http.StatusForbidden {
		t.Fatalf("scope rejection should return 403, got %d", requestContext.Writer.(*httptest.ResponseRecorder).Code)
	}
}
