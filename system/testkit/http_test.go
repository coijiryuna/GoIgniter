package testkit

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHTTPClientPreservesCookiesBetweenRequests(t *testing.T) {
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/set" {
			http.SetCookie(writer, &http.Cookie{Name: "session", Value: "opaque", Path: "/"})
			writer.WriteHeader(http.StatusNoContent)
			return
		}
		cookie, err := request.Cookie("session")
		if err != nil {
			http.Error(writer, "missing cookie", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(writer, cookie.Value)
	})
	client := NewHTTPClient(handler)
	first, err := client.Request(http.MethodGet, "/set", nil, nil)
	if err != nil || first.Code != http.StatusNoContent {
		t.Fatalf("cookie setup failed: status=%d error=%v", first.Code, err)
	}
	second, err := client.Request(http.MethodGet, "/read", nil, nil)
	if err != nil || second.Code != http.StatusOK || second.Body.String() != "opaque" {
		t.Fatalf("cookie was not retained: status=%d body=%q error=%v", second.Code, second.Body.String(), err)
	}
	client.ClearCookies()
	third, err := client.Request(http.MethodGet, "/read", nil, nil)
	if err != nil || third.Code != http.StatusBadRequest {
		t.Fatalf("ClearCookies did not clear the session: status=%d error=%v", third.Code, err)
	}
}

func TestHTTPClientRejectsExternalTargets(t *testing.T) {
	client := NewHTTPClient(http.NotFoundHandler())
	for _, target := range []string{
		"https://example.test/",
		"//example.test/path",
		"relative/path",
	} {
		if _, err := client.Request(http.MethodGet, target, nil, nil); err == nil {
			t.Errorf("target %q should be rejected", target)
		}
	}
	if _, err := client.Request(http.MethodGet, "/?q=1", nil, http.Header{
		"x-example": []string{"value"},
	}); err != nil {
		t.Fatalf("valid local request should succeed: %v", err)
	}
}

func TestHTTPClientRequiresHandler(t *testing.T) {
	if _, err := (*HTTPClient)(nil).Request(http.MethodGet, "/", nil, nil); err == nil || !strings.Contains(err.Error(), "handler") {
		t.Fatalf("nil client should return a clear error, got %v", err)
	}
}

func TestResponseRecorderIsReturned(t *testing.T) {
	client := NewHTTPClient(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusCreated)
	}))
	response, err := client.Request(http.MethodPost, "/", nil, nil)
	if err != nil || response.Code != http.StatusCreated {
		t.Fatalf("unexpected test response: response=%v error=%v", response, err)
	}
}
