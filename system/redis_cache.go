package system

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisCacheBackend persists cache values in Redis.
type RedisCacheBackend struct {
	client *redis.Client
	prefix string
}

func (r *RedisCacheBackend) Client() *redis.Client {
	return r.client
}

func (r *RedisCacheBackend) Prefix() string {
	return r.prefix
}

func NewRedisCacheBackend(options *redis.Options, prefix string) (*RedisCacheBackend, error) {
	if options == nil || strings.TrimSpace(options.Addr) == "" {
		return nil, errors.New("Redis cache address is required")
	}
	if prefix == "" {
		prefix = "goigniter:cache:"
	}
	client := redis.NewClient(options)
	backend := &RedisCacheBackend{client: client, prefix: prefix}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect to Redis cache: %w", err)
	}
	return backend, nil
}

// NewRedisCacheBackendFromEnv creates a backend using process environment.
//
// Deprecated: use NewRedisCacheBackendWithOptions.
func NewRedisCacheBackendFromEnv() (*RedisCacheBackend, error) {
	dbValue := strings.TrimSpace(GetEnv("cache.redis_db", ""))
	if dbValue == "" {
		dbValue = GetEnv("session.redis_db", "0")
	}
	dbNumber, err := strconv.Atoi(dbValue)
	if err != nil || dbNumber < 0 {
		return nil, fmt.Errorf("invalid cache.redis_db")
	}

	addr := strings.TrimSpace(GetEnv("cache.redis_addr", ""))
	if addr == "" {
		addr = strings.TrimSpace(GetEnv("session.redis_addr", "127.0.0.1:6379"))
	}
	password := GetEnv("cache.redis_password", "")
	if password == "" {
		password = GetEnv("session.redis_password", "")
	}
	return NewRedisCacheBackendWithOptions(RedisConnectionOptions{
		Address:  addr,
		Password: password,
		Database: dbNumber,
	}, GetEnv("cache.redis_prefix", "goigniter:cache:"))
}

func NewRedisCacheBackendWithOptions(options RedisConnectionOptions, prefix string) (*RedisCacheBackend, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	options.Address = strings.TrimSpace(options.Address)
	return NewRedisCacheBackend(&redis.Options{
		Addr:     options.Address,
		Password: options.Password,
		DB:       options.Database,
	}, prefix)
}

func (r *RedisCacheBackend) key(key string) string {
	return r.prefix + key
}

func (r *RedisCacheBackend) Set(key string, value []byte, ttl time.Duration) error {
	if key == "" {
		return errors.New("cache key is required")
	}
	if ttl <= 0 {
		return errors.New("cache TTL must be positive")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.client.Set(ctx, r.key(key), value, cacheTTL(ttl)).Err()
}

func (r *RedisCacheBackend) Get(key string) ([]byte, bool, error) {
	if key == "" {
		return nil, false, errors.New("cache key is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	value, err := r.client.Get(ctx, r.key(key)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return value, true, nil
}

func (r *RedisCacheBackend) Delete(key string) error {
	if key == "" {
		return errors.New("cache key is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return r.client.Del(ctx, r.key(key)).Err()
}

func (r *RedisCacheBackend) Close() error {
	return r.client.Close()
}
