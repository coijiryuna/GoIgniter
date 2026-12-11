package system

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMemoryCacheStore_Basic(t *testing.T) {
	store := NewMemoryCacheStore()

	// Test Set and Get
	store.Set("key1", []byte("value1"), time.Hour)
	val, ok := store.Get("key1")
	if !ok {
		t.Error("Expected to get value")
	}
	if string(val) != "value1" {
		t.Errorf("Expected value1, got %s", string(val))
	}

	// Test missing key
	_, ok = store.Get("missing")
	if ok {
		t.Error("Expected missing key to return false")
	}

	// Test Delete
	store.Delete("key1")
	_, ok = store.Get("key1")
	if ok {
		t.Error("Expected deleted key to return false")
	}

	// Test Clear
	store.Set("key2", []byte("value2"), time.Hour)
	store.Clear()
	_, ok = store.Get("key2")
	if ok {
		t.Error("Expected cleared store to return false")
	}
}

func TestMemoryCacheStore_Expiration(t *testing.T) {
	store := NewMemoryCacheStore()

	store.Set("key1", []byte("value1"), 10*time.Millisecond)
	val, ok := store.Get("key1")
	if !ok {
		t.Error("Expected to get value before expiration")
	}
	if string(val) != "value1" {
		t.Errorf("Expected value1, got %s", string(val))
	}

	time.Sleep(20 * time.Millisecond)

	_, ok = store.Get("key1")
	if ok {
		t.Error("Expected expired key to return false")
	}
}

func TestResponseCache_Middleware(t *testing.T) {
	store := NewMemoryCacheStore()
	cache := NewResponseCache(store, time.Hour)

	handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Hello World"))
	}))

	// First request - MISS
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != "Hello World" {
		t.Errorf("Expected Hello World, got %s", rec.Body.String())
	}
	if rec.Header().Get("X-Cache") != "MISS" {
		t.Errorf("Expected X-Cache: MISS, got %s", rec.Header().Get("X-Cache"))
	}
	if rec.Header().Get("ETag") == "" {
		t.Error("Expected ETag header")
	}
	if rec.Header().Get("Cache-Control") == "" {
		t.Error("Expected Cache-Control header")
	}

	// Second request - HIT
	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Errorf("Expected 200, got %d", rec2.Code)
	}
	if rec2.Body.String() != "Hello World" {
		t.Errorf("Expected Hello World, got %s", rec2.Body.String())
	}
	if rec2.Header().Get("X-Cache") != "HIT" {
		t.Errorf("Expected X-Cache: HIT, got %s", rec2.Header().Get("X-Cache"))
	}
}

func TestResponseCache_ETagValidation(t *testing.T) {
	store := NewMemoryCacheStore()
	cache := NewResponseCache(store, time.Hour)

	handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Hello World"))
	}))

	// First request to populate cache
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("Expected ETag on first response")
	}

	// Second request with If-None-Match
	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusNotModified {
		t.Errorf("Expected 304 Not Modified, got %d", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Error("Expected empty body for 304")
	}
}

func TestResponseCache_IfModifiedSince(t *testing.T) {
	store := NewMemoryCacheStore()
	cache := NewResponseCache(store, time.Hour)

	handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Hello World"))
	}))

	// First request to populate cache
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	lastMod := rec.Header().Get("Last-Modified")
	if lastMod == "" {
		t.Fatal("Expected Last-Modified on first response")
	}

	// Second request with If-Modified-Since
	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req2.Header.Set("If-Modified-Since", lastMod)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusNotModified {
		t.Errorf("Expected 304 Not Modified, got %d", rec2.Code)
	}
}

func TestResponseCache_NonCacheableMethods(t *testing.T) {
	store := NewMemoryCacheStore()
	cache := NewResponseCache(store, time.Hour)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("OK"))
		}))

		req := httptest.NewRequest(method, "/test", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)

		if rec.Header().Get("X-Cache") != "" {
			t.Errorf("Method %s should not be cached, got X-Cache: %s", method, rec.Header().Get("X-Cache"))
		}
	}
}

func TestResponseCache_HeadRequest(t *testing.T) {
	store := NewMemoryCacheStore()
	cache := NewResponseCache(store, time.Hour)

	handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Hello World"))
	}))

	// First request - HEAD
	req := httptest.NewRequest(http.MethodHead, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("Expected 200, got %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Error("HEAD should have empty body")
	}

	// Second request - HEAD (should be HIT)
	req2 := httptest.NewRequest(http.MethodHead, "/test", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Header().Get("X-Cache") != "HIT" {
		t.Errorf("Expected X-Cache: HIT for HEAD, got %s", rec2.Header().Get("X-Cache"))
	}
}

func TestResponseCache_DifferentQueryParams(t *testing.T) {
	store := NewMemoryCacheStore()
	cache := NewResponseCache(store, time.Hour)

	handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(r.URL.Query().Get("v")))
	}))

	// Request with v=1
	req1 := httptest.NewRequest(http.MethodGet, "/test?v=1", nil)
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)

	// Request with v=2 (should be MISS, different cache key)
	req2 := httptest.NewRequest(http.MethodGet, "/test?v=2", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec1.Header().Get("X-Cache") != "MISS" {
		t.Error("First request should be MISS")
	}
	if rec2.Header().Get("X-Cache") != "MISS" {
		t.Error("Second request with different query should be MISS")
	}
	if rec1.Body.String() != "1" || rec2.Body.String() != "2" {
		t.Errorf("Expected different bodies: got %s and %s", rec1.Body.String(), rec2.Body.String())
	}
}

func TestCacheControlBuilder(t *testing.T) {
	// Test public max-age
	cc := NewCacheControl().Public().MaxAge(3600).Build()
	if !strings.Contains(cc, "public") || !strings.Contains(cc, "max-age=3600") {
		t.Errorf("Expected public, max-age=3600, got %s", cc)
	}

	// Test no-store, no-cache, must-revalidate
	cc = NewCacheControl().NoStore().NoCache().MustRevalidate().Build()
	if !strings.Contains(cc, "no-store") || !strings.Contains(cc, "no-cache") || !strings.Contains(cc, "must-revalidate") {
		t.Errorf("Expected no-store, no-cache, must-revalidate, got %s", cc)
	}

	// Test private with s-maxage
	cc = NewCacheControl().Private().MaxAge(60).SMaxAge(300).Build()
	if !strings.Contains(cc, "private") || !strings.Contains(cc, "max-age=60") || !strings.Contains(cc, "s-maxage=300") {
		t.Errorf("Expected private, max-age=60, s-maxage=300, got %s", cc)
	}

	// Test stale directives
	cc = NewCacheControl().Public().MaxAge(60).StaleWhileRevalidate(30).StaleIfError(60).Build()
	if !strings.Contains(cc, "stale-while-revalidate=30") || !strings.Contains(cc, "stale-if-error=60") {
		t.Errorf("Expected stale directives, got %s", cc)
	}
}

func TestCacheControlHelpers(t *testing.T) {
	rec := httptest.NewRecorder()

	NoCache(rec)
	cc := rec.Header().Get("Cache-Control")
	if !strings.Contains(cc, "no-store") || !strings.Contains(cc, "no-cache") || !strings.Contains(cc, "must-revalidate") {
		t.Errorf("NoCache should set no-store, no-cache, must-revalidate, got %s", cc)
	}

	rec = httptest.NewRecorder()
	CacheFor(rec, 3600)
	cc = rec.Header().Get("Cache-Control")
	if !strings.Contains(cc, "public") || !strings.Contains(cc, "max-age=3600") {
		t.Errorf("CacheFor should set public, max-age=3600, got %s", cc)
	}

	rec = httptest.NewRecorder()
	PrivateCacheFor(rec, 1800)
	cc = rec.Header().Get("Cache-Control")
	if !strings.Contains(cc, "private") || !strings.Contains(cc, "max-age=1800") {
		t.Errorf("PrivateCacheFor should set private, max-age=1800, got %s", cc)
	}
}

func TestResponseCache_CustomETagFunc(t *testing.T) {
	store := NewMemoryCacheStore()
	cache := NewResponseCache(store, time.Hour)

	customETag := `custom-etag-"123"`
	cache.SetETagFunc(func(r *http.Request) string {
		return customETag
	})

	handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Hello"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Header().Get("ETag") != customETag {
		t.Errorf("Expected custom ETag %s, got %s", customETag, rec.Header().Get("ETag"))
	}
}

func TestResponseCache_ConcurrentAccess(t *testing.T) {
	store := NewMemoryCacheStore()
	cache := NewResponseCache(store, time.Hour)

	handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	}))

	done := make(chan struct{})
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				req := httptest.NewRequest(http.MethodGet, "/test", nil)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
			}
			done <- struct{}{}
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}
}