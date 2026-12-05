package testkit

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"
)

// HTTPClient invokes a handler in-process and retains cookies between requests.
type HTTPClient struct {
	handler http.Handler
	mu      sync.Mutex
	cookies map[string]*http.Cookie
}

func NewHTTPClient(handler http.Handler) *HTTPClient {
	return &HTTPClient{
		handler: handler,
		cookies: make(map[string]*http.Cookie),
	}
}

// Request issues an in-process request to a relative URL and returns its recorder.
func (c *HTTPClient) Request(method, target string, body io.Reader, headers http.Header) (*httptest.ResponseRecorder, error) {
	if c == nil || c.handler == nil {
		return nil, errors.New("HTTP test client requires a handler")
	}
	parsed, err := url.ParseRequestURI(target)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return nil, errors.New("HTTP test target must be an absolute-path reference")
	}
	request, err := http.NewRequest(method, "http://goigniter.test"+target, body)
	if err != nil {
		return nil, err
	}
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	request.RemoteAddr = "192.0.2.1:12345"

	c.mu.Lock()
	defer c.mu.Unlock()
	for _, cookie := range c.cookies {
		request.AddCookie(cookie)
	}

	response := httptest.NewRecorder()
	c.handler.ServeHTTP(response, request)
	result := response.Result()
	for _, cookie := range result.Cookies() {
		if cookie.MaxAge < 0 || (!cookie.Expires.IsZero() && cookie.Expires.Before(time.Now())) {
			delete(c.cookies, cookie.Name)
			continue
		}
		c.cookies[cookie.Name] = cookie
	}
	_ = result.Body.Close()
	return response, nil
}

func (c *HTTPClient) ClearCookies() {
	if c == nil {
		return
	}
	c.mu.Lock()
	clear(c.cookies)
	c.mu.Unlock()
}
