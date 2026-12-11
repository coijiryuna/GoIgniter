package system

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// EndpointRateLimiter provides per-endpoint rate limiting.
type EndpointRateLimiter struct {
	mu        sync.RWMutex
	limiters  map[string]*Throttler
	defaults  ThrottlerConfig
}

// ThrottlerConfig configures a throttler.
type ThrottlerConfig struct {
	Rate     int
	Interval time.Duration
	Burst    int
}

// NewEndpointRateLimiter creates a new endpoint rate limiter.
func NewEndpointRateLimiter(defaultRate int, defaultInterval time.Duration, defaultBurst int) *EndpointRateLimiter {
	return &EndpointRateLimiter{
		limiters: make(map[string]*Throttler),
		defaults: ThrottlerConfig{
			Rate:     defaultRate,
			Interval: defaultInterval,
			Burst:    defaultBurst,
		},
	}
}

// Configure sets a custom throttler for a specific endpoint.
func (e *EndpointRateLimiter) Configure(endpoint string, rate int, interval time.Duration, burst int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.limiters[endpoint] = NewThrottler(rate, interval, burst)
}

// Allow checks if a request is allowed for the given endpoint and key.
func (e *EndpointRateLimiter) Allow(endpoint, key string) bool {
	e.mu.RLock()
	throttler, ok := e.limiters[endpoint]
	e.mu.RUnlock()

	if !ok {
		throttler = NewThrottler(e.defaults.Rate, e.defaults.Interval, e.defaults.Burst)
		e.mu.Lock()
		e.limiters[endpoint] = throttler
		e.mu.Unlock()
	}

	return throttler.Allow(key + ":" + endpoint)
}

// Middleware returns HTTP middleware for endpoint rate limiting.
func (e *EndpointRateLimiter) Middleware(keyFunc func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFunc(r)
			endpoint := r.Method + " " + r.URL.Path
			if !e.Allow(endpoint, key) {
				w.Header().Set("Retry-After", "60")
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// DefaultEndpointRateLimiter is the global instance.
var DefaultEndpointRateLimiter = NewEndpointRateLimiter(10, time.Minute, 10)

// EndpointThrottle is a convenience function.
func EndpointThrottle(endpoint, key string) bool {
	return DefaultEndpointRateLimiter.Allow(endpoint, key)
}

// Encryption at Rest helper
type EncryptedField struct {
	service *EncryptionService
}

// NewEncryptedField creates a new encrypted field helper.
func NewEncryptedField(key string) (*EncryptedField, error) {
	svc, err := NewEncryptionService(key)
	if err != nil {
		return nil, err
	}
	return &EncryptedField{service: svc}, nil
}

// Encrypt encrypts a value.
func (e *EncryptedField) Encrypt(value string) (string, error) {
	return e.service.Encrypt(value)
}

// Decrypt decrypts a value.
func (e *EncryptedField) Decrypt(value string) (string, error) {
	return e.service.Decrypt(value)
}

// Request/Response Streaming helpers
func StreamResponse(w http.ResponseWriter, r *http.Request, data func(w io.Writer) error) error {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		return fmt.Errorf("streaming not supported")
	}

	if err := data(w); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

// SSE (Server-Sent Events) helper
type SSEWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

// NewSSEWriter creates a new SSE writer.
func NewSSEWriter(w http.ResponseWriter) (*SSEWriter, error) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, fmt.Errorf("streaming not supported")
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	return &SSEWriter{w: w, flusher: flusher}, nil
}

// Send sends an SSE event.
func (s *SSEWriter) Send(event, data string) error {
	if event != "" {
		fmt.Fprintf(s.w, "event: %s\n", event)
	}
	fmt.Fprintf(s.w, "data: %s\n\n", data)
	s.flusher.Flush()
	return nil
}

// SendJSON sends an SSE event with JSON data.
func (s *SSEWriter) SendJSON(event string, data any) error {
	jsonData, err := jsonMarshal(data)
	if err != nil {
		return err
	}
	return s.Send(event, string(jsonData))
}

func jsonMarshal(v any) ([]byte, error) {
	return json.Marshal(v)
}