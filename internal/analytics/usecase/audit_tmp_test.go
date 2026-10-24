package usecase_test

import (
	"context"
	"encoding/json"
	"sort"
	"testing"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/usecase"
	"qurafy-services/pkg/entitlement"
)

func flat(prefix string, v any, out map[string]struct{}) {
	b, _ := json.Marshal(v)
	var m any
	json.Unmarshal(b, &m)
	walk(prefix, m, out)
}

func walk(prefix string, v any, out map[string]struct{}) {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			out[key] = struct{}{}
			walk(key, val, out)
		}
	case []any:
		for _, val := range t {
			walk(prefix, val, out)
		}
	}
}

func TestAudit_FieldsPerPeriod(t *testing.T) {
	day := "2026-10-21"
	repo := &mockAnalyticsRepo{
		dailyStats:     []entity.DailyStat{{Date: day, Scope: "personal", Duration: entity.NewDuration(600), PagesRead: 4}},
		recentSessions: []entity.RecentSession{{ID: "s1"}},
		completedPlans: []entity.CompletedPlan{{ID: "p1"}},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	for _, p := range []string{"week", "month", "year", "all"} {
		res, err := svc.GetAnalytics(context.Background(), "u", usecase.AnalyticsParams{Period: p})
		if err != nil {
			t.Fatal(err)
		}
		set := map[string]struct{}{}
		flat("", res, set)
		keys := make([]string, 0, len(set))
		for k := range set {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Logf("=== PERIOD %s (%d keys) ===", p, len(keys))
		for _, k := range keys {
			t.Logf("  %s", k)
		}
	}
}
