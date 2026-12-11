package config

import (
	"context"
	"fmt"
	"strings"
	"time"

	"goigniter/system"
)

type ResponseCacheConfig struct {
	Enabled  bool
	TTL      time.Duration
	Store    string
	Redis    RedisConfig
}

func loadResponseCacheConfig(sessionRedis RedisConfig) (ResponseCacheConfig, error) {
	enabled, err := envBool("response_cache.enabled", false)
	if err != nil {
		return ResponseCacheConfig{}, err
	}

	if !enabled {
		return ResponseCacheConfig{Enabled: false}, nil
	}

	ttlSeconds, err := envInt("response_cache.ttl_seconds", 300)
	if err != nil {
		return ResponseCacheConfig{}, err
	}

	driver := strings.ToLower(strings.TrimSpace(envValue("response_cache.driver", "memory")))
	if driver != "memory" && driver != "redis" {
		return ResponseCacheConfig{}, fmt.Errorf("configuration response_cache.driver must be Memory or Redis")
	}

	database, err := envNonNegativeInt("response_cache.redis_db", sessionRedis.Database, "session.redis_db")
	if err != nil {
		return ResponseCacheConfig{}, err
	}

	return ResponseCacheConfig{
		Enabled: true,
		TTL:     time.Duration(ttlSeconds) * time.Second,
		Store:   driver,
		Redis: RedisConfig{
			Address:  envValue("response_cache.redis_addr", sessionRedis.Address),
			Password: envValue("response_cache.redis_password", sessionRedis.Password),
			Database: database,
			Prefix:   envValue("response_cache.redis_prefix", "goigniter:response_cache:"),
		},
	}, nil
}

func (c ResponseCacheConfig) NewStore() (system.CacheStore, error) {
	if !c.Enabled {
		return nil, nil
	}

	switch c.Store {
	case "memory", "":
		return system.NewMemoryCacheStore(), nil
	case "redis":
		backend, err := system.NewRedisCacheBackendWithOptions(c.Redis.SystemOptions(), c.Redis.Prefix)
		if err != nil {
			return nil, err
		}
		return &redisCacheStoreAdapter{backend: backend}, nil
	default:
		return nil, fmt.Errorf("unsupported response cache driver %q", c.Store)
	}
}

type redisCacheStoreAdapter struct {
	backend *system.RedisCacheBackend
}

func (a *redisCacheStoreAdapter) Get(key string) ([]byte, bool) {
	value, found, _ := a.backend.Get(key)
	return value, found
}

func (a *redisCacheStoreAdapter) Set(key string, value []byte, ttl time.Duration) {
	_ = a.backend.Set(key, value, ttl)
}

func (a *redisCacheStoreAdapter) Delete(key string) {
	_ = a.backend.Delete(key)
}

func (a *redisCacheStoreAdapter) Clear() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	iter := a.backend.Client().Scan(ctx, 0, a.backend.Prefix()+"*", 100).Iterator()
	for iter.Next(ctx) {
		_ = a.backend.Client().Del(ctx, iter.Val()).Err()
	}
}