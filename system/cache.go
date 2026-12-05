package system

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// CacheBackend stores serialized cache values with a finite lifetime.
type CacheBackend interface {
	Set(key string, value []byte, ttl time.Duration) error
	Get(key string) ([]byte, bool, error)
	Delete(key string) error
	Close() error
}

// SimpleCache provides JSON serialization over a selectable cache backend.
type SimpleCache struct {
	backend CacheBackend
}

type memoryCacheItem struct {
	value     []byte
	expiresAt time.Time
}

// MemoryCacheBackend stores cache values in-process.
type MemoryCacheBackend struct {
	mu    sync.Mutex
	store map[string]memoryCacheItem
}

func NewMemoryCacheBackend() *MemoryCacheBackend {
	return &MemoryCacheBackend{store: make(map[string]memoryCacheItem)}
}

func (m *MemoryCacheBackend) Set(key string, value []byte, ttl time.Duration) error {
	if key == "" {
		return errors.New("cache key is required")
	}
	if ttl <= 0 {
		return errors.New("cache TTL must be positive")
	}
	m.mu.Lock()
	m.store[key] = memoryCacheItem{
		value:     append([]byte(nil), value...),
		expiresAt: time.Now().Add(cacheTTL(ttl)),
	}
	m.mu.Unlock()
	return nil
}

func (m *MemoryCacheBackend) Get(key string) ([]byte, bool, error) {
	if key == "" {
		return nil, false, errors.New("cache key is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	item, found := m.store[key]
	if !found {
		return nil, false, nil
	}
	if !item.expiresAt.After(time.Now()) {
		delete(m.store, key)
		return nil, false, nil
	}
	return append([]byte(nil), item.value...), true, nil
}

func (m *MemoryCacheBackend) Delete(key string) error {
	if key == "" {
		return errors.New("cache key is required")
	}
	m.mu.Lock()
	delete(m.store, key)
	m.mu.Unlock()
	return nil
}

func (m *MemoryCacheBackend) Close() error { return nil }

func NewCache() *SimpleCache {
	return &SimpleCache{backend: NewMemoryCacheBackend()}
}

func NewCacheWithBackend(backend CacheBackend) (*SimpleCache, error) {
	if backend == nil {
		return nil, errors.New("cache backend is required")
	}
	return &SimpleCache{backend: backend}, nil
}

// NewCacheFromEnv selects Memory or Redis using process environment settings.
//
// Deprecated: load application configuration outside system and use
// NewCacheWithBackend or NewCache.
func NewCacheFromEnv() (*SimpleCache, error) {
	driver := GetEnv("cache.driver", "Memory")
	switch normalizeCacheDriver(driver) {
	case "memory":
		return NewCache(), nil
	case "redis":
		backend, err := NewRedisCacheBackendFromEnv()
		if err != nil {
			return nil, err
		}
		return NewCacheWithBackend(backend)
	default:
		return nil, fmt.Errorf("unsupported cache.driver %q (supported: Memory, Redis)", driver)
	}
}

func normalizeCacheDriver(driver string) string {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "", "memory":
		return "memory"
	case "redis":
		return "redis"
	default:
		return ""
	}
}

func (c *SimpleCache) Set(key string, value any, ttl time.Duration) error {
	if c == nil || c.backend == nil {
		return errors.New("cache backend is unavailable")
	}
	if ttl <= 0 {
		return errors.New("cache TTL must be positive")
	}
	serialized, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("serialize cache value: %w", err)
	}
	return c.backend.Set(key, serialized, cacheTTL(ttl))
}

func cacheTTL(ttl time.Duration) time.Duration {
	if ttl > 0 && ttl < time.Millisecond {
		return time.Millisecond
	}
	return ttl
}

// Get returns a JSON-decoded value, found flag, and any backend/decoding error.
func (c *SimpleCache) Get(key string) (any, bool, error) {
	serialized, found, err := c.get(key)
	if err != nil || !found {
		return nil, found, err
	}
	var value any
	if err := json.Unmarshal(serialized, &value); err != nil {
		return nil, false, fmt.Errorf("deserialize cache value: %w", err)
	}
	return value, true, nil
}

// GetInto decodes a cached JSON value into destination to preserve its Go type.
func (c *SimpleCache) GetInto(key string, destination any) (bool, error) {
	serialized, found, err := c.get(key)
	if err != nil || !found {
		return found, err
	}
	if err := json.Unmarshal(serialized, destination); err != nil {
		return false, fmt.Errorf("deserialize cache value: %w", err)
	}
	return true, nil
}

func (c *SimpleCache) get(key string) ([]byte, bool, error) {
	if c == nil || c.backend == nil {
		return nil, false, errors.New("cache backend is unavailable")
	}
	return c.backend.Get(key)
}

func (c *SimpleCache) Delete(key string) error {
	if c == nil || c.backend == nil {
		return errors.New("cache backend is unavailable")
	}
	return c.backend.Delete(key)
}

func (c *SimpleCache) Close() error {
	if c == nil || c.backend == nil {
		return nil
	}
	return c.backend.Close()
}
