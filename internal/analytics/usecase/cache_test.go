package usecase_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"qurafy-services/internal/analytics/usecase"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// TestAnalyticsCacheKey_MatchesInvalidationPattern mengunci kontrak antara
// penulis cache (GetAnalytics) dan pola invalidasi (GlobalCachePattern).
// Kalau keduanya menyimpang, invalidasi diam-diam berhenti bekerja dan tab
// menyajikan data basi sampai TTL habis.
func TestAnalyticsCacheKey_MatchesInvalidationPattern(t *testing.T) {
	const userID = "user-cache-key"

	cache := newMockRedis()
	svc := usecase.New(&mockAnalyticsRepo{}, cache).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	if _, err := svc.GetAnalytics(context.Background(), userID, usecase.AnalyticsParams{Period: "week"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(cache.data) == 0 {
		t.Fatal("GetAnalytics did not write any cache key")
	}

	prefix := strings.TrimSuffix(usecase.GlobalCachePattern(userID), "*")
	for key := range cache.data {
		if !strings.HasPrefix(key, prefix) {
			t.Fatalf("cache key %q is not matched by invalidation pattern %q", key, prefix+"*")
		}
	}
}

// TestAnalyticsCache_InvalidationRemovesAllPeriods memastikan satu invalidasi
// membuang cache semua period sekaligus, bukan hanya tab yang kebetulan cocok.
func TestAnalyticsCache_InvalidationRemovesAllPeriods(t *testing.T) {
	const userID = "user-invalidate"

	cache := newMockRedis()
	svc := usecase.New(&mockAnalyticsRepo{}, cache).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	for _, p := range []string{"week", "month", "year", "all"} {
		if _, err := svc.GetAnalytics(context.Background(), userID, usecase.AnalyticsParams{Period: p}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if len(cache.data) != 4 {
		t.Fatalf("expected 4 cached periods, got %d: %v", len(cache.data), keysOf(cache.data))
	}

	// Simulate the invalidator: delete every key matching the shared pattern.
	prefix := strings.TrimSuffix(usecase.GlobalCachePattern(userID), "*")
	removed := 0
	for key := range cache.data {
		if strings.HasPrefix(key, prefix) {
			delete(cache.data, key)
			removed++
		}
	}
	if removed != 4 {
		t.Fatalf("invalidation pattern %q removed %d keys, want all 4", prefix+"*", removed)
	}
}

// TestAnalyticsCache_PeriodsDoNotShareEntries memastikan payload antar tab tidak
// pernah tercampur: tiap period punya key sendiri.
func TestAnalyticsCache_PeriodsDoNotShareEntries(t *testing.T) {
	const userID = "user-periods"

	cache := newMockRedis()
	svc := usecase.New(&mockAnalyticsRepo{}, cache).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	for _, p := range []string{"week", "month"} {
		if _, err := svc.GetAnalytics(context.Background(), userID, usecase.AnalyticsParams{Period: p}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	keyWeek := fmt.Sprintf("%s:%s:%s:%d:%d:0:35:5:week",
		usecase.AnalyticsCachePrefix(), userID, timeutil.Today().Format(timeutil.DateFormat),
		int(timeutil.Today().Month()), timeutil.Today().Year())
	keyMonth := strings.Replace(keyWeek, ":week", ":month", 1)

	if _, ok := cache.data[keyWeek]; !ok {
		t.Fatalf("missing week cache entry %q; have %v", keyWeek, keysOf(cache.data))
	}
	if _, ok := cache.data[keyMonth]; !ok {
		t.Fatalf("missing month cache entry %q; have %v", keyMonth, keysOf(cache.data))
	}
}

// TestAnalyticsCache_UnknownPeriodSharesAllEntry memastikan period kosong/tak
// dikenal memakai entri "all" yang sama, bukan membuat key baru per typo.
func TestAnalyticsCache_UnknownPeriodSharesAllEntry(t *testing.T) {
	const userID = "user-typo"

	cache := newMockRedis()
	svc := usecase.New(&mockAnalyticsRepo{}, cache).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	for _, p := range []string{"all", "", "fortnight"} {
		if _, err := svc.GetAnalytics(context.Background(), userID, usecase.AnalyticsParams{Period: p}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if len(cache.data) != 1 {
		t.Fatalf("all/empty/unknown periods must share one cache entry, got %d: %v", len(cache.data), keysOf(cache.data))
	}
	for key := range cache.data {
		if !strings.HasSuffix(key, ":all") {
			t.Fatalf("cache key %q should end with :all", key)
		}
	}
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
