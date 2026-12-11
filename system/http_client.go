package system

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HTTPClient wraps net/http with retry and timeout support.
type HTTPClient struct {
	client    *http.Client
	baseURL   string
	headers   map[string]string
	retries   int
	retryWait time.Duration
}

// HTTPClientOption configures an HTTP client.
type HTTPClientOption func(*HTTPClient)

// NewHTTPClient creates a new HTTP client.
func NewHTTPClient(options ...HTTPClientOption) *HTTPClient {
	c := &HTTPClient{
		client:    &http.Client{Timeout: 30 * time.Second},
		headers:   make(map[string]string),
		retries:   3,
		retryWait: 1 * time.Second,
	}
	for _, opt := range options {
		opt(c)
	}
	return c
}

// WithBaseURL sets the base URL for all requests.
func WithBaseURL(baseURL string) HTTPClientOption {
	return func(c *HTTPClient) {
		c.baseURL = baseURL
	}
}

// WithTimeout sets the request timeout.
func WithTimeout(timeout time.Duration) HTTPClientOption {
	return func(c *HTTPClient) {
		c.client.Timeout = timeout
	}
}

// WithRetries sets the number of retry attempts.
func WithRetries(retries int) HTTPClientOption {
	return func(c *HTTPClient) {
		c.retries = retries
	}
}

// WithRetryWait sets the wait time between retries.
func WithRetryWait(wait time.Duration) HTTPClientOption {
	return func(c *HTTPClient) {
		c.retryWait = wait
	}
}

// WithHeader sets a default header for all requests.
func WithHeader(key, value string) HTTPClientOption {
	return func(c *HTTPClient) {
		c.headers[key] = value
	}
}

// WithHTTPClient sets a custom http.Client.
func WithHTTPClient(client *http.Client) HTTPClientOption {
	return func(c *HTTPClient) {
		c.client = client
	}
}

// Request represents an HTTP request.
type Request struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    io.Reader
	Query   map[string]string
}

// Response represents an HTTP response.
type Response struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
	Request    *http.Request
}

// Do executes an HTTP request.
func (c *HTTPClient) Do(req Request) (*Response, error) {
	// Build URL
	fullURL := req.URL
	if c.baseURL != "" {
		u, err := url.Parse(c.baseURL)
		if err != nil {
			return nil, err
		}
		path, err := url.Parse(req.URL)
		if err != nil {
			return nil, err
		}
		fullURL = u.ResolveReference(path).String()
	}

	// Add query params
	if len(req.Query) > 0 {
		parsedURL, err := url.Parse(fullURL)
		if err != nil {
			return nil, err
		}
		q := parsedURL.Query()
		for k, v := range req.Query {
			q.Set(k, v)
		}
		parsedURL.RawQuery = q.Encode()
		fullURL = parsedURL.String()
	}

	// Create HTTP request
	httpReq, err := http.NewRequest(req.Method, fullURL, req.Body)
	if err != nil {
		return nil, err
	}

	// Set headers
	for k, v := range c.headers {
		httpReq.Header.Set(k, v)
	}
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}

	// Execute with retries
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			time.Sleep(c.retryWait)
		}

		resp, err := c.client.Do(httpReq)
		if err != nil {
			lastErr = err
			continue
		}

		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}

		// Retry on 5xx
		if resp.StatusCode >= 500 && attempt < c.retries {
			lastErr = fmt.Errorf("server error: %d", resp.StatusCode)
			continue
		}

		return &Response{
			StatusCode: resp.StatusCode,
			Headers:    resp.Header,
			Body:       body,
			Request:    httpReq,
		}, nil
	}

	return nil, lastErr
}

// Get executes a GET request.
func (c *HTTPClient) Get(url string, headers ...map[string]string) (*Response, error) {
	h := make(map[string]string)
	if len(headers) > 0 {
		for k, v := range headers[0] {
			h[k] = v
		}
	}
	return c.Do(Request{Method: http.MethodGet, URL: url, Headers: h})
}

// Post executes a POST request.
func (c *HTTPClient) Post(url string, body io.Reader, headers ...map[string]string) (*Response, error) {
	h := make(map[string]string)
	if len(headers) > 0 {
		for k, v := range headers[0] {
			h[k] = v
		}
	}
	return c.Do(Request{Method: http.MethodPost, URL: url, Headers: h, Body: body})
}

// Put executes a PUT request.
func (c *HTTPClient) Put(url string, body io.Reader, headers ...map[string]string) (*Response, error) {
	h := make(map[string]string)
	if len(headers) > 0 {
		for k, v := range headers[0] {
			h[k] = v
		}
	}
	return c.Do(Request{Method: http.MethodPut, URL: url, Headers: h, Body: body})
}

// Delete executes a DELETE request.
func (c *HTTPClient) Delete(url string, headers ...map[string]string) (*Response, error) {
	h := make(map[string]string)
	if len(headers) > 0 {
		for k, v := range headers[0] {
			h[k] = v
		}
	}
	return c.Do(Request{Method: http.MethodDelete, URL: url, Headers: h})
}

// PostJSON executes a POST request with JSON body.
func (c *HTTPClient) PostJSON(url string, data any, headers ...map[string]string) (*Response, error) {
	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	h := map[string]string{"Content-Type": "application/json"}
	if len(headers) > 0 {
		for k, v := range headers[0] {
			h[k] = v
		}
	}
	return c.Do(Request{
		Method:  http.MethodPost,
		URL:     url,
		Headers: h,
		Body:    strings.NewReader(string(body)),
	})
}

// GetJSON executes a GET request and decodes JSON response.
func (c *HTTPClient) GetJSON(url string, target any, headers ...map[string]string) error {
	resp, err := c.Get(url, headers...)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(resp.Body))
	}
	return json.Unmarshal(resp.Body, target)
}

// Context support
func (c *HTTPClient) DoContext(ctx context.Context, req Request) (*Response, error) {
	return c.Do(req)
}

// DefaultHTTPClient is the global HTTP client.
var DefaultHTTPClient = NewHTTPClient()

// Get is a convenience function for the default client.
func HTTPGet(url string, headers ...map[string]string) (*Response, error) {
	return DefaultHTTPClient.Get(url, headers...)
}

// Post is a convenience function for the default client.
func HTTPPost(url string, body io.Reader, headers ...map[string]string) (*Response, error) {
	return DefaultHTTPClient.Post(url, body, headers...)
}

// PostJSON is a convenience function for the default client.
func HTTPPostJSON(url string, data any, headers ...map[string]string) (*Response, error) {
	return DefaultHTTPClient.PostJSON(url, data, headers...)
}

// GetJSON is a convenience function for the default client.
func HTTPGetJSON(url string, target any, headers ...map[string]string) error {
	return DefaultHTTPClient.GetJSON(url, target, headers...)
}