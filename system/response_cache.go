package system

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ResponseCache provides HTTP response caching with ETag and Cache-Control support.
type ResponseCache struct {
	mu       sync.RWMutex
	store    CacheStore
	ttl      time.Duration
	etagFunc func(*http.Request) string
}

// CacheStore interface for response cache backends.
type CacheStore interface {
	Get(key string) ([]byte, bool)
	Set(key string, value []byte, ttl time.Duration)
	Delete(key string)
	Clear()
}

// MemoryCacheStore is an in-memory cache store for responses.
type MemoryCacheStore struct {
	mu    sync.RWMutex
	data  map[string]cacheEntry
}

type cacheEntry struct {
	value     []byte
	expiresAt time.Time
}

// NewMemoryCacheStore creates a new in-memory cache store.
func NewMemoryCacheStore() *MemoryCacheStore {
	return &MemoryCacheStore{
		data: make(map[string]cacheEntry),
	}
}

func (s *MemoryCacheStore) Get(key string) ([]byte, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, ok := s.data[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return entry.value, true
}

func (s *MemoryCacheStore) Set(key string, value []byte, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = cacheEntry{
		value:     value,
		expiresAt: time.Now().Add(ttl),
	}
}

func (s *MemoryCacheStore) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
}

func (s *MemoryCacheStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = make(map[string]cacheEntry)
}

// NewResponseCache creates a new response cache.
func NewResponseCache(store CacheStore, ttl time.Duration) *ResponseCache {
	return &ResponseCache{
		store: store,
		ttl:   ttl,
		etagFunc: func(r *http.Request) string {
			return generateETag(r.Method, r.URL.Path, r.Header.Get("Accept"))
		},
	}
}

// SetETagFunc sets a custom ETag generation function.
func (c *ResponseCache) SetETagFunc(fn func(*http.Request) string) {
	c.etagFunc = fn
}

// Middleware returns an HTTP middleware that handles response caching.
func (c *ResponseCache) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only cache GET and HEAD requests
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}

		// Generate cache key
		key := c.cacheKey(r)

		// Check for cached response
		if cached, ok := c.store.Get(key); ok {
			// Parse cached response
			cachedResp, err := parseCachedResponse(cached)
			if err == nil {
				// Check ETag for conditional requests
				if etag := r.Header.Get("If-None-Match"); etag != "" && etag == cachedResp.ETag {
					w.WriteHeader(http.StatusNotModified)
					return
				}

				// Check If-Modified-Since
				if ims := r.Header.Get("If-Modified-Since"); ims != "" {
					if t, err := http.ParseTime(ims); err == nil && !cachedResp.LastModified.After(t) {
						w.WriteHeader(http.StatusNotModified)
						return
					}
				}

				// Serve cached response
				for k, v := range cachedResp.Headers {
					w.Header()[k] = v
				}
				w.Header().Set("X-Cache", "HIT")
				w.WriteHeader(cachedResp.StatusCode)
				if r.Method == http.MethodGet {
					w.Write(cachedResp.Body)
				}
				return
			}
		}

		// Capture response
		rec := newResponseRecorder(w, r.Method)
		next.ServeHTTP(rec, r)

		// Cache successful responses
		if rec.statusCode >= 200 && rec.statusCode < 300 {
			etag := c.etagFunc(r)
			// Add ETag to headers before cloning
			rec.Header().Set("ETag", etag)
			rec.Header().Set("Last-Modified", time.Now().Format(http.TimeFormat))
			
			cachedResp := cachedResponse{
				StatusCode:  rec.statusCode,
				Headers:     cloneHeaders(rec.Header()),
				Body:        rec.BodyBytes(),
				ETag:        etag,
				LastModified: time.Now(),
			}

			data, err := serializeCachedResponse(cachedResp)
			if err == nil {
				c.store.Set(key, data, c.ttl)
			}
		}

		// Add cache headers (ETag and Last-Modified already set above)
		w.Header().Set("X-Cache", "MISS")
		if c.ttl > 0 {
			w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", int(c.ttl.Seconds())))
		}
	})
}

// cacheKey generates a cache key from the request.
func (c *ResponseCache) cacheKey(r *http.Request) string {
	// Include method, path, query, and relevant headers
	keyParts := []string{
		r.Method,
		r.URL.Path,
		r.URL.RawQuery,
		r.Header.Get("Accept"),
		r.Header.Get("Accept-Language"),
	}
	return "response:" + hashString(strings.Join(keyParts, "|"))
}

// generateETag generates an ETag for a request.
func generateETag(method, path, accept string) string {
	data := method + "|" + path + "|" + accept
	hash := sha256.Sum256([]byte(data))
	return `"` + hex.EncodeToString(hash[:16]) + `"`
}

func hashString(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:16])
}

// cachedResponse represents a cached HTTP response.
type cachedResponse struct {
	StatusCode   int
	Headers      http.Header
	Body         []byte
	ETag         string
	LastModified time.Time
}

func serializeCachedResponse(resp cachedResponse) ([]byte, error) {
	// Simple serialization: statusCode\nheaders\nbody
	var buf strings.Builder
	buf.WriteString(fmt.Sprintf("%d\n", resp.StatusCode))

	for k, v := range resp.Headers {
		buf.WriteString(k);buf.WriteString(": ");buf.WriteString(strings.Join(v, ","));buf.WriteString("\n")
	}
	buf.WriteString("\n")
	buf.Write(resp.Body)
	return []byte(buf.String()), nil
}

func parseCachedResponse(data []byte) (*cachedResponse, error) {
	resp := &cachedResponse{
		Headers: make(http.Header),
	}

	str := string(data)
	parts := strings.SplitN(str, "\n\n", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("invalid cached response format")
	}

	headersPart := parts[0]
	body := []byte(parts[1])
	resp.Body = body

	lines := strings.Split(headersPart, "\n")
	if len(lines) == 0 {
		return nil, fmt.Errorf("no status line")
	}

	// Parse status code
	fmt.Sscanf(lines[0], "%d", &resp.StatusCode)

	// Parse headers
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		colon := strings.Index(line, ": ")
		if colon > 0 {
			key := line[:colon]
			value := line[colon+2:]
			resp.Headers[key] = strings.Split(value, ",")
		}
	}

	// Extract ETag and Last-Modified
	if etag := resp.Headers.Get("ETag"); etag != "" {
		resp.ETag = etag
	}
	if lm := resp.Headers.Get("Last-Modified"); lm != "" {
		if t, err := http.ParseTime(lm); err == nil {
			resp.LastModified = t
		}
	}

	return resp, nil
}

func cloneHeaders(h http.Header) http.Header {
	clone := make(http.Header)
	for k, v := range h {
		clone[k] = append([]string(nil), v...)
	}
	return clone
}

// responseRecorder captures HTTP response for caching.
type responseRecorder struct {
	http.ResponseWriter
	statusCode  int
	body        *strings.Builder
	wroteHeader bool
	method      string
}

func newResponseRecorder(w http.ResponseWriter, method string) *responseRecorder {
	return &responseRecorder{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
		body:           &strings.Builder{},
		method:         method,
	}
}

func (r *responseRecorder) WriteHeader(statusCode int) {
	if !r.wroteHeader {
		r.statusCode = statusCode
		r.wroteHeader = true
		r.ResponseWriter.WriteHeader(statusCode)
	}
}

func (r *responseRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	// Don't write body for HEAD requests
	if r.method == http.MethodHead {
		return len(data), nil
	}
	r.ResponseWriter.Write(data)
	return r.body.Write(data)
}

func (r *responseRecorder) BodyBytes() []byte {
	return []byte(r.body.String())
}

// CacheControlBuilder helps build Cache-Control headers.
type CacheControlBuilder struct {
	directives []string
}

// NewCacheControl creates a new Cache-Control builder.
func NewCacheControl() *CacheControlBuilder {
	return &CacheControlBuilder{}
}

// Public marks the response as cacheable by any cache.
func (b *CacheControlBuilder) Public() *CacheControlBuilder {
	b.directives = append(b.directives, "public")
	return b
}

// Private marks the response as cacheable only by the browser.
func (b *CacheControlBuilder) Private() *CacheControlBuilder {
	b.directives = append(b.directives, "private")
	return b
}

// NoCache indicates the response must be validated with origin server.
func (b *CacheControlBuilder) NoCache() *CacheControlBuilder {
	b.directives = append(b.directives, "no-cache")
	return b
}

// NoStore indicates the response must not be stored.
func (b *CacheControlBuilder) NoStore() *CacheControlBuilder {
	b.directives = append(b.directives, "no-store")
	return b
}

// MaxAge sets the max-age directive in seconds.
func (b *CacheControlBuilder) MaxAge(seconds int) *CacheControlBuilder {
	b.directives = append(b.directives, fmt.Sprintf("max-age=%d", seconds))
	return b
}

// SMaxAge sets the s-maxage directive for shared caches.
func (b *CacheControlBuilder) SMaxAge(seconds int) *CacheControlBuilder {
	b.directives = append(b.directives, fmt.Sprintf("s-maxage=%d", seconds))
	return b
}

// MustRevalidate indicates caches must revalidate stale responses.
func (b *CacheControlBuilder) MustRevalidate() *CacheControlBuilder {
	b.directives = append(b.directives, "must-revalidate")
	return b
}

// ProxyRevalidate indicates shared caches must revalidate.
func (b *CacheControlBuilder) ProxyRevalidate() *CacheControlBuilder {
	b.directives = append(b.directives, "proxy-revalidate")
	return b
}

// Immutable indicates the response body will not change.
func (b *CacheControlBuilder) Immutable() *CacheControlBuilder {
	b.directives = append(b.directives, "immutable")
	return b
}

// StaleWhileRevalidate sets stale-while-revalidate in seconds.
func (b *CacheControlBuilder) StaleWhileRevalidate(seconds int) *CacheControlBuilder {
	b.directives = append(b.directives, fmt.Sprintf("stale-while-revalidate=%d", seconds))
	return b
}

// StaleIfError sets stale-if-error in seconds.
func (b *CacheControlBuilder) StaleIfError(seconds int) *CacheControlBuilder {
	b.directives = append(b.directives, fmt.Sprintf("stale-if-error=%d", seconds))
	return b
}

// Build returns the Cache-Control header value.
func (b *CacheControlBuilder) Build() string {
	return strings.Join(b.directives, ", ")
}

// SetCacheControl sets the Cache-Control header on a response.
func SetCacheControl(w http.ResponseWriter, builder *CacheControlBuilder) {
	w.Header().Set("Cache-Control", builder.Build())
}

// NoCache is a shortcut for no-store, no-cache, must-revalidate.
func NoCache(w http.ResponseWriter) {
	SetCacheControl(w, NewCacheControl().NoStore().NoCache().MustRevalidate())
}

// CacheFor sets public caching with max-age.
func CacheFor(w http.ResponseWriter, seconds int) {
	SetCacheControl(w, NewCacheControl().Public().MaxAge(seconds))
}

// PrivateCacheFor sets private caching with max-age.
func PrivateCacheFor(w http.ResponseWriter, seconds int) {
	SetCacheControl(w, NewCacheControl().Private().MaxAge(seconds))
}