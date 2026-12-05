package system

import (
	"testing"
	"time"
)

type cachedRecord struct {
	Name  string
	Count int
}

func TestMemoryCacheRoundTripExpirationAndDelete(t *testing.T) {
	cache := NewCache()
	defer cache.Close()

	if err := cache.Set("record", cachedRecord{Name: "GoIgniter", Count: 3}, time.Minute); err != nil {
		t.Fatal(err)
	}
	var record cachedRecord
	found, err := cache.GetInto("record", &record)
	if err != nil || !found || record.Name != "GoIgniter" || record.Count != 3 {
		t.Fatalf("unexpected typed cache result: %+v, %v, %v", record, found, err)
	}
	value, found, err := cache.Get("record")
	decoded, ok := value.(map[string]any)
	if err != nil || !found || !ok || decoded["Name"] != "GoIgniter" || decoded["Count"] != float64(3) {
		t.Fatalf("unexpected JSON cache result: %#v, %v, %v", value, found, err)
	}

	if err := cache.Set("expires", "soon", 10*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, found, err := cache.Get("expires"); err != nil || found {
		t.Fatalf("expired cache item should be missing: %v, %v", found, err)
	}
	if err := cache.Delete("record"); err != nil {
		t.Fatal(err)
	}
	if _, found, err := cache.Get("record"); err != nil || found {
		t.Fatalf("deleted cache item should be missing: %v, %v", found, err)
	}
}

func TestCacheRejectsInvalidTTLAndUnsupportedValues(t *testing.T) {
	cache := NewCache()
	defer cache.Close()
	if err := cache.Set("invalid-ttl", "value", 0); err == nil {
		t.Fatal("zero TTL should be rejected")
	}
	if err := cache.Set("unsupported", make(chan int), time.Minute); err == nil {
		t.Fatal("non-JSON value should return a serialization error")
	}
}

func TestNewCacheFromEnvValidatesDriver(t *testing.T) {
	t.Setenv("cache.driver", "mEmOrY")
	cache, err := NewCacheFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	_ = cache.Close()

	t.Setenv("cache.driver", "unknown")
	if _, err := NewCacheFromEnv(); err == nil {
		t.Fatal("unsupported cache driver should return an error")
	}
}
