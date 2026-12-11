package system

import (
	"net/http"
)

// RequestSizeLimiter limits the size of request bodies.
type RequestSizeLimiter struct {
	maxBytes int64
}

// NewRequestSizeLimiter creates a new request size limiter.
func NewRequestSizeLimiter(maxBytes int64) *RequestSizeLimiter {
	if maxBytes <= 0 {
		maxBytes = 1 << 20 // 1 MiB default
	}
	return &RequestSizeLimiter{maxBytes: maxBytes}
}

// Middleware returns HTTP middleware that limits request body size.
func (l *RequestSizeLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, l.maxBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// DefaultRequestSizeLimiter is the global instance.
var DefaultRequestSizeLimiter = NewRequestSizeLimiter(1 << 20)

// LimitRequestSize is a convenience function.
func LimitRequestSize(maxBytes int64) func(http.Handler) http.Handler {
	limiter := NewRequestSizeLimiter(maxBytes)
	return limiter.Middleware
}