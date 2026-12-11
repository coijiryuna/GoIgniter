package system

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// Throttler provides per-user rate limiting.
type Throttler struct {
	mu       sync.RWMutex
	buckets  map[string]*tokenBucket
	rate     int           // tokens per interval
	interval time.Duration // refill interval
	burst    int           // max tokens
}

// tokenBucket implements token bucket algorithm.
type tokenBucket struct {
	tokens     int
	lastRefill time.Time
	mu         sync.Mutex
}

// NewThrottler creates a new throttler.
func NewThrottler(rate int, interval time.Duration, burst int) *Throttler {
	if rate <= 0 {
		rate = 10
	}
	if interval <= 0 {
		interval = time.Minute
	}
	if burst <= 0 {
		burst = rate
	}
	return &Throttler{
		buckets:  make(map[string]*tokenBucket),
		rate:     rate,
		interval: interval,
		burst:    burst,
	}
}

// Allow checks if a request is allowed for the given key (user ID, IP, etc.).
func (t *Throttler) Allow(key string) bool {
	t.mu.Lock()
	bucket, ok := t.buckets[key]
	if !ok {
		bucket = &tokenBucket{
			tokens:     t.burst,
			lastRefill: time.Now(),
		}
		t.buckets[key] = bucket
	}
	t.mu.Unlock()

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	// Refill tokens
	now := time.Now()
	elapsed := now.Sub(bucket.lastRefill)
	tokensToAdd := int(elapsed / t.interval) * t.rate
	if tokensToAdd > 0 {
		bucket.tokens += tokensToAdd
		if bucket.tokens > t.burst {
			bucket.tokens = t.burst
		}
		bucket.lastRefill = now
	}

	if bucket.tokens > 0 {
		bucket.tokens--
		return true
	}
	return false
}

// Remaining returns remaining tokens for a key.
func (t *Throttler) Remaining(key string) int {
	t.mu.RLock()
	bucket, ok := t.buckets[key]
	t.mu.RUnlock()

	if !ok {
		return t.burst
	}

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	// Refill
	now := time.Now()
	elapsed := now.Sub(bucket.lastRefill)
	tokensToAdd := int(elapsed / t.interval) * t.rate
	if tokensToAdd > 0 {
		bucket.tokens += tokensToAdd
		if bucket.tokens > t.burst {
			bucket.tokens = t.burst
		}
	}

	return bucket.tokens
}

// Reset resets the bucket for a key.
func (t *Throttler) Reset(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.buckets, key)
}

// ResetAll resets all buckets.
func (t *Throttler) ResetAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buckets = make(map[string]*tokenBucket)
}

// Cleanup removes expired buckets.
func (t *Throttler) Cleanup(maxAge time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now()
	for key, bucket := range t.buckets {
		bucket.mu.Lock()
		if now.Sub(bucket.lastRefill) > maxAge {
			delete(t.buckets, key)
		}
		bucket.mu.Unlock()
	}
}

// DefaultThrottler is the global throttler.
var DefaultThrottler = NewThrottler(10, time.Minute, 10)

// Throttle is a convenience function.
func Throttle(key string) bool {
	return DefaultThrottler.Allow(key)
}

// ThrottleRemaining is a convenience function.
func ThrottleRemaining(key string) int {
	return DefaultThrottler.Remaining(key)
}

// ThrottleReset is a convenience function.
func ThrottleReset(key string) {
	DefaultThrottler.Reset(key)
}

// ThrottleMiddleware returns HTTP middleware for throttling.
func ThrottleMiddleware(throttler *Throttler, keyFunc func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := keyFunc(r)
			if !throttler.Allow(key) {
				w.Header().Set("Retry-After", fmt.Sprintf("%d", int(throttler.interval.Seconds())))
				http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}