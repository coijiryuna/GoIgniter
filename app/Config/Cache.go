package config

import (
	"fmt"
	"strings"

	"goigniter/system"
)

type CacheConfig struct {
	Driver string
	Redis  RedisConfig
}

func loadCacheConfig(sessionRedis RedisConfig) (CacheConfig, error) {
	driver := strings.ToLower(strings.TrimSpace(envValue("cache.driver", "memory")))
	if driver != "memory" && driver != "redis" {
		return CacheConfig{}, fmt.Errorf("configuration cache.driver must be Memory or Redis")
	}
	database, err := envNonNegativeInt("cache.redis_db", sessionRedis.Database, "session.redis_db")
	if err != nil {
		return CacheConfig{}, err
	}
	return CacheConfig{
		Driver: driver,
		Redis: RedisConfig{
			Address:  envValue("cache.redis_addr", sessionRedis.Address),
			Password: envValue("cache.redis_password", sessionRedis.Password),
			Database: database,
			Prefix:   envValue("cache.redis_prefix", "goigniter:cache:"),
		},
	}, nil
}

func (config CacheConfig) New() (*system.SimpleCache, error) {
	switch config.Driver {
	case "", "memory":
		return system.NewCache(), nil
	case "redis":
		backend, err := system.NewRedisCacheBackendWithOptions(config.Redis.SystemOptions(), config.Redis.Prefix)
		if err != nil {
			return nil, err
		}
		return system.NewCacheWithBackend(backend)
	default:
		return nil, fmt.Errorf("unsupported cache driver %q", config.Driver)
	}
}
