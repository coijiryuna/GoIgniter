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

// RedisSessionStore persists sessions across application instances.
type RedisSessionStore struct {
	client *redis.Client
	prefix string
}

// NewRedisSessionStoreFromEnv creates a store using process environment.
//
// Deprecated: use NewRedisSessionStore with explicit options.
func NewRedisSessionStoreFromEnv() (*RedisSessionStore, error) {
	dbNumber, err := strconv.Atoi(GetEnv("session.redis_db", "0"))
	if err != nil || dbNumber < 0 {
		return nil, fmt.Errorf("invalid session.redis_db")
	}

	return NewRedisSessionStore(RedisConnectionOptions{
		Address:  strings.TrimSpace(GetEnv("session.redis_addr", "127.0.0.1:6379")),
		Password: GetEnv("session.redis_password", ""),
		Database: dbNumber,
	}, GetEnv("session.redis_prefix", "goigniter:session:"))
}

func NewRedisSessionStore(options RedisConnectionOptions, prefix string) (*RedisSessionStore, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	options.Address = strings.TrimSpace(options.Address)
	if prefix == "" {
		prefix = "goigniter:session:"
	}
	client := redis.NewClient(&redis.Options{
		Addr:     options.Address,
		Password: options.Password,
		DB:       options.Database,
	})
	store := &RedisSessionStore{
		client: client,
		prefix: prefix,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect to Redis session store: %w", err)
	}
	return store, nil
}

func (s *RedisSessionStore) key(id string) string {
	return s.prefix + id
}

func (s *RedisSessionStore) Exists(id string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	count, err := s.client.Exists(ctx, s.key(id)).Result()
	return count > 0, err
}

func (s *RedisSessionStore) Create(id string, expiresAt time.Time) error {
	ttl := time.Until(expiresAt)
	if ttl <= 0 {
		return errors.New("session expiry must be in the future")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HSet(ctx, s.key(id), "_created_at", time.Now().UTC().Format(time.RFC3339Nano))
		pipe.PExpire(ctx, s.key(id), ttl)
		return nil
	})
	return err
}

func (s *RedisSessionStore) GetValue(id, key string) (string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	value, err := s.client.HGet(ctx, s.key(id), key).Result()
	if errors.Is(err, redis.Nil) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func (s *RedisSessionStore) SetValue(id, key, value string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := s.client.Eval(ctx, `
		local ttl = redis.call("PTTL", KEYS[1])
		if ttl <= 0 then
			return 0
		end
		redis.call("HSET", KEYS[1], ARGV[1], ARGV[2])
		return 1
	`, []string{s.key(id)}, key, value).Int()
	if err != nil {
		return err
	}
	if result != 1 {
		return fmt.Errorf("session expired")
	}
	return nil
}

func (s *RedisSessionStore) Delete(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.client.Del(ctx, s.key(id)).Err()
}

func (s *RedisSessionStore) CleanupExpired() error {
	return nil
}

func (s *RedisSessionStore) Close() error {
	return s.client.Close()
}
