package middleware

import (
	"context"
	"testing"
	"time"
)

func TestMemoryLimiter_BoundedAndEvictsExpired(t *testing.T) {
	limiter := newMemoryLimiterWithMaxBuckets(3)
	for i := 0; i < 20; i++ {
		if _, err := limiter.Incr(context.Background(), "key-"+string(rune('a'+i)), time.Hour); err != nil {
			t.Fatalf("Incr: %v", err)
		}
		if len(limiter.buckets) > 3 {
			t.Fatalf("buckets = %d, want <= 3", len(limiter.buckets))
		}
	}

	short := newMemoryLimiterWithMaxBuckets(3)
	for _, key := range []string{"a", "b", "c"} {
		if _, err := short.Incr(context.Background(), key, time.Millisecond); err != nil {
			t.Fatalf("Incr: %v", err)
		}
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := short.Incr(context.Background(), "fresh", time.Hour); err != nil {
		t.Fatalf("Incr fresh: %v", err)
	}
	if len(short.buckets) != 1 {
		t.Errorf("expired buckets not evicted: %d left", len(short.buckets))
	}
}
