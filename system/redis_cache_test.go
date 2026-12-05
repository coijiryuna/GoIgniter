package system

import (
	"os"
	"strconv"
	"testing"
	"time"
)

func TestRedisCacheBackendIntegration(t *testing.T) {
	addr := os.Getenv("GOIGNITER_REDIS_TEST_ADDR")
	if addr == "" {
		t.Skip("set GOIGNITER_REDIS_TEST_ADDR to run Redis integration tests")
	}

	prefix := "goigniter:test:cache:" + strconv.FormatInt(time.Now().UnixNano(), 10) + ":"
	t.Setenv("cache.driver", "Redis")
	t.Setenv("cache.redis_addr", addr)
	t.Setenv("cache.redis_password", "")
	t.Setenv("cache.redis_db", "0")
	t.Setenv("cache.redis_prefix", prefix)
	t.Setenv("session.redis_password", "")

	firstCache, err := NewCacheFromEnv()
	if err != nil {
		t.Fatalf("connect first Redis cache: %v", err)
	}
	secondCache, err := NewCacheFromEnv()
	if err != nil {
		_ = firstCache.Close()
		t.Fatalf("connect second Redis cache: %v", err)
	}
	defer func() {
		_ = firstCache.Delete("shared")
		_ = firstCache.Delete("expires")
		_ = firstCache.Close()
		_ = secondCache.Close()
	}()

	if err := firstCache.Set("shared", cachedRecord{Name: "Redis", Count: 9}, time.Minute); err != nil {
		t.Fatal(err)
	}
	var record cachedRecord
	found, err := secondCache.GetInto("shared", &record)
	if err != nil || !found || record.Name != "Redis" || record.Count != 9 {
		t.Fatalf("second cache instance did not read the shared value: %+v, %v, %v", record, found, err)
	}

	if err := firstCache.Set("expires", "short-lived", 80*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(120 * time.Millisecond)
	if _, found, err := secondCache.Get("expires"); err != nil || found {
		t.Fatalf("Redis TTL should expire the item: %v, %v", found, err)
	}
}
