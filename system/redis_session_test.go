package system

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestRedisSessionStoreIntegration(t *testing.T) {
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

	prefix := "goigniter:test:" + strconv.FormatInt(time.Now().UnixNano(), 10) + ":"
	store := &RedisSessionStore{client: client, prefix: prefix}
	defer func() {
		_ = client.Del(context.Background(), prefix+"persistent", prefix+"short-lived").Err()
		_ = store.Close()
	}()

	if err := store.Create("persistent", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := store.SetValue("persistent", "user_id", "42"); err != nil {
		t.Fatal(err)
	}

	secondStore := &RedisSessionStore{client: client, prefix: prefix}
	value, found, err := secondStore.GetValue("persistent", "user_id")
	if err != nil || !found || value != "42" {
		t.Fatalf("expected session value shared by another store, got %q, %v, %v", value, found, err)
	}

	if err := store.Create("short-lived", time.Now().Add(150*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := store.SetValue("short-lived", "key", "still alive"); err != nil {
		t.Fatalf("live session with sub-second TTL should remain writable: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if err := store.SetValue("short-lived", "key", "expired"); err == nil {
		t.Fatal("expired session should not be recreated")
	}

	if err := store.Delete("persistent"); err != nil {
		t.Fatal(err)
	}
	exists, err := store.Exists("persistent")
	if err != nil || exists {
		t.Fatalf("deleted session should not exist, got %v, %v", exists, err)
	}
}
