package system

import (
	"context"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisSecurityStoreIntegration(t *testing.T) {
	addr := os.Getenv("GOIGNITER_REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set GOIGNITER_REDIS_TEST_ADDR to run Redis integration tests")
	}

	client := redis.NewClient(&redis.Options{Addr: addr})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		t.Fatalf("connect to Redis integration service: %v", err)
	}
	secondClient := redis.NewClient(&redis.Options{Addr: addr})
	if err := secondClient.Ping(ctx).Err(); err != nil {
		_ = secondClient.Close()
		_ = client.Close()
		t.Fatalf("connect to Redis integration service from second client: %v", err)
	}

	prefix := "goigniter:test:security:" + strconv.FormatInt(time.Now().UnixNano(), 10) + ":"
	firstStore := &RedisSecurityStore{client: client, prefix: prefix}
	secondStore := &RedisSecurityStore{client: secondClient, prefix: prefix}
	email := "user@example.test"
	rateKey := "192.0.2.10"
	defer func() {
		_ = client.Del(context.Background(),
			firstStore.redisKey("login:failures", normalizeLogin(email)),
			firstStore.redisKey("login:block", normalizeLogin(email)),
			firstStore.redisKey("rate:login", rateKey),
		).Err()
		_ = secondClient.Close()
		_ = client.Close()
	}()

	if err := firstStore.RecordLoginFailure(email, 2, time.Minute); err != nil {
		t.Fatal(err)
	}
	blocked, _, err := secondStore.CheckLoginBlocked(" USER@example.test ")
	if err != nil || blocked {
		t.Fatalf("account should not be blocked after one failure: %v, %v", blocked, err)
	}
	if err := firstStore.RecordLoginFailure(email, 2, time.Minute); err != nil {
		t.Fatal(err)
	}
	blocked, retryAfter, err := secondStore.CheckLoginBlocked(email)
	if err != nil || !blocked || retryAfter <= 0 {
		t.Fatalf("cooldown should be shared between stores: %v, %v, %v", blocked, retryAfter, err)
	}
	if err := secondStore.ResetLoginFailures(email); err != nil {
		t.Fatal(err)
	}
	blocked, _, err = firstStore.CheckLoginBlocked(email)
	if err != nil || blocked {
		t.Fatalf("reset should clear cooldown across stores: %v, %v", blocked, err)
	}

	const attempts = 12
	const limit = 3
	counts := make(chan int, attempts)
	errors := make(chan error, attempts)
	var workers sync.WaitGroup
	for i := 0; i < attempts; i++ {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			store := firstStore
			if i%2 == 1 {
				store = secondStore
			}
			count, _, err := store.IncrementRateLimit("login", rateKey, time.Minute)
			if err != nil {
				errors <- err
				return
			}
			counts <- count
		}(i)
	}
	workers.Wait()
	close(counts)
	close(errors)
	for err := range errors {
		t.Fatal(err)
	}

	allowed := 0
	for count := range counts {
		if count <= limit {
			allowed++
		}
	}
	if allowed != limit {
		t.Fatalf("expected exactly %d requests within the shared limit, got %d", limit, allowed)
	}
}
