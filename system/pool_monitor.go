package system

import (
	"database/sql"
	"sync"
	"time"
)

// PoolMonitor monitors database connection pool usage.
type PoolMonitor struct {
	db     *sql.DB
	mu     sync.RWMutex
	stats  PoolStats
}

// PoolStats contains pool statistics.
type PoolStats struct {
	OpenConnections   int
	InUse             int
	Idle              int
	WaitCount         int64
	WaitDuration      time.Duration
	MaxIdleClosed     int64
	MaxLifetimeClosed int64
	MaxOpenConnections int
	Timestamp         time.Time
}

// NewPoolMonitor creates a new pool monitor.
func NewPoolMonitor(db *sql.DB) *PoolMonitor {
	return &PoolMonitor{db: db}
}

// Stats returns current pool statistics.
func (m *PoolMonitor) Stats() PoolStats {
	stats := m.db.Stats()
	return PoolStats{
		OpenConnections:    stats.OpenConnections,
		InUse:              stats.InUse,
		Idle:               stats.Idle,
		WaitCount:          stats.WaitCount,
		WaitDuration:       stats.WaitDuration,
		MaxIdleClosed:      stats.MaxIdleClosed,
		MaxLifetimeClosed:  stats.MaxLifetimeClosed,
		MaxOpenConnections: stats.MaxOpenConnections,
		Timestamp:          time.Now(),
	}
}

// IsHealthy checks if the pool is healthy.
func (m *PoolMonitor) IsHealthy() bool {
	stats := m.Stats()
	if stats.MaxOpenConnections > 0 && stats.OpenConnections >= stats.MaxOpenConnections {
		return false
	}
	if stats.WaitCount > 100 {
		return false
	}
	return true
}

// Utilization returns pool utilization percentage.
func (m *PoolMonitor) Utilization() float64 {
	stats := m.Stats()
	if stats.MaxOpenConnections <= 0 {
		return 0
	}
	return float64(stats.OpenConnections) / float64(stats.MaxOpenConnections) * 100
}

// Monitor starts periodic monitoring.
func (m *PoolMonitor) Monitor(interval time.Duration, callback func(PoolStats)) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			stats := m.Stats()
			if callback != nil {
				callback(stats)
			}
		}
	}()
}

// Database Query Cache
type QueryCache struct {
	cache *SimpleCache
	ttl   time.Duration
}

// NewQueryCache creates a new query cache.
func NewQueryCache(cache *SimpleCache, ttl time.Duration) *QueryCache {
	return &QueryCache{cache: cache, ttl: ttl}
}

// Get gets a cached query result.
func (q *QueryCache) Get(key string) ([]map[string]any, bool) {
	var result []map[string]any
	found, err := q.cache.GetInto(key, &result)
	if err != nil || !found {
		return nil, false
	}
	return result, true
}

// Set caches a query result.
func (q *QueryCache) Set(key string, result []map[string]any) error {
	return q.cache.Set(key, result, q.ttl)
}

// Invalidate removes a cached query result.
func (q *QueryCache) Invalidate(key string) {
	q.cache.Delete(key)
}

// InvalidateAll clears all cached query results.
func (q *QueryCache) InvalidateAll() {
	// SimpleCache doesn't have Clear, so this is a no-op
	// In production, you would iterate and delete keys
}