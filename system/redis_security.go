package system

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type SharedRateLimitStore interface {
	IncrementRateLimit(namespace, key string, window time.Duration) (int, time.Duration, error)
}

type SharedLoginAttemptStore interface {
	CheckLoginBlocked(email string) (bool, time.Duration, error)
	RecordLoginFailure(email string, maxFailures int, cooldown time.Duration) error
	ResetLoginFailures(email string) error
}

// RedisSecurityStore shares rate-limit counters and login cooldowns across instances.
type RedisSecurityStore struct {
	client *redis.Client
	prefix string
}

// NewRedisSecurityStoreFromEnv creates a store using process environment.
//
// Deprecated: use NewRedisSecurityStore with explicit options.
func NewRedisSecurityStoreFromEnv() (*RedisSecurityStore, error) {
	dbNumber, err := strconv.Atoi(GetEnv("session.redis_db", "0"))
	if err != nil || dbNumber < 0 {
		return nil, fmt.Errorf("invalid session.redis_db")
	}

	return NewRedisSecurityStore(RedisConnectionOptions{
		Address:  strings.TrimSpace(GetEnv("session.redis_addr", "127.0.0.1:6379")),
		Password: GetEnv("session.redis_password", ""),
		Database: dbNumber,
	}, GetEnv("security.redis_prefix", "goigniter:security:"))
}

func NewRedisSecurityStore(options RedisConnectionOptions, prefix string) (*RedisSecurityStore, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	options.Address = strings.TrimSpace(options.Address)
	if prefix == "" {
		prefix = "goigniter:security:"
	}
	client := redis.NewClient(&redis.Options{
		Addr:     options.Address,
		Password: options.Password,
		DB:       options.Database,
	})
	store := &RedisSecurityStore{
		client: client,
		prefix: prefix,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect to Redis security store: %w", err)
	}
	return store, nil
}

func (s *RedisSecurityStore) redisKey(namespace, value string) string {
	sum := sha256.Sum256([]byte(value))
	return s.prefix + namespace + ":" + hex.EncodeToString(sum[:])
}

func durationMilliseconds(duration time.Duration) int64 {
	milliseconds := duration.Milliseconds()
	if milliseconds < 1 {
		return 1
	}
	return milliseconds
}

func (s *RedisSecurityStore) IncrementRateLimit(namespace, key string, window time.Duration) (int, time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	windowMilliseconds := durationMilliseconds(window)
	result, err := s.client.Eval(ctx, `
		local count = redis.call("INCR", KEYS[1])
		if count == 1 then
			redis.call("PEXPIRE", KEYS[1], ARGV[1])
		end
		return {count, redis.call("PTTL", KEYS[1])}
	`, []string{s.redisKey("rate:"+namespace, key)}, windowMilliseconds).Slice()
	if err != nil {
		return 0, 0, err
	}
	if len(result) != 2 {
		return 0, 0, errors.New("invalid Redis rate-limit response")
	}
	count, countOK := result[0].(int64)
	ttl, ttlOK := result[1].(int64)
	if !countOK || !ttlOK || ttl < 0 {
		return 0, 0, errors.New("invalid Redis rate-limit response")
	}
	return int(count), time.Duration(ttl) * time.Millisecond, nil
}

func (s *RedisSecurityStore) CheckLoginBlocked(email string) (bool, time.Duration, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	ttl, err := s.client.PTTL(ctx, s.redisKey("login:block", normalizeLogin(email))).Result()
	if err != nil {
		return false, 0, err
	}
	if ttl <= 0 {
		return false, 0, nil
	}
	return true, ttl, nil
}

func (s *RedisSecurityStore) RecordLoginFailure(email string, maxFailures int, cooldown time.Duration) error {
	if strings.TrimSpace(email) == "" {
		return nil
	}
	if maxFailures < 1 {
		maxFailures = 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	account := normalizeLogin(email)
	failureKey := s.redisKey("login:failures", account)
	blockKey := s.redisKey("login:block", account)
	_, err := s.client.Eval(ctx, `
		if redis.call("EXISTS", KEYS[2]) == 1 then
			return 0
		end
		local failures = redis.call("INCR", KEYS[1])
		if failures == 1 then
			redis.call("PEXPIRE", KEYS[1], ARGV[2])
		end
		if failures >= tonumber(ARGV[1]) then
			redis.call("SET", KEYS[2], "1", "PX", ARGV[2])
			redis.call("DEL", KEYS[1])
		end
		return failures
	`, []string{failureKey, blockKey}, maxFailures, durationMilliseconds(cooldown)).Result()
	return err
}

func (s *RedisSecurityStore) ResetLoginFailures(email string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	account := normalizeLogin(email)
	return s.client.Del(ctx,
		s.redisKey("login:failures", account),
		s.redisKey("login:block", account),
	).Err()
}

func (s *RedisSecurityStore) Close() error {
	return s.client.Close()
}

func normalizeLogin(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
