package usecase_test

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/usecase"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// TestGetAnalytics_PeriodScopesAggregate proves each period reads its own range
// and drives speedInsight from the period aggregate, while the legacy (empty)
// period never touches the aggregate query.
func TestGetAnalytics_PeriodScopesAggregate(t *testing.T) {
	today := timeutil.Today()

	thisMonday, _ := timeutil.WeekRangeOffset(today, 0)
	// The current week runs Monday up to today (matches ThisWeekRange), not the
	// full Monday-Sunday.
	thisWeekEnd := today
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, -1)
	yearStart := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	yearEnd := time.Date(today.Year(), time.December, 31, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		name      string
		period    string
		wantStart time.Time
		wantEnd   time.Time
		wantCalls int
	}{
		{"week", "week", thisMonday, thisWeekEnd, 1},
		{"month", "month", monthStart, monthEnd, 1},
		{"year", "year", yearStart, yearEnd, 1},
		{"all", "all", time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC), time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC), 1},
		{"legacy-empty", "", time.Time{}, time.Time{}, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Summary totals are large all-time numbers; the scoped aggregate is
			// small and deliberately different, so we can tell which source fed
			// speedInsight.
			repo := &mockAnalyticsRepo{
				summary:      entity.Summary{TotalPagesRead: 10000, TotalReading: entity.NewDuration(360000)},
				aggregateSet: true,
				periodAggregate: entity.TimeDistributionAggregate{
					TotalSeconds: 600,
					TotalPages:   10,
					Distribution: entity.TimeDistribution{Subuh: 600},
				},
			}
			svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

			res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: tc.period})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if repo.aggregateCalls != tc.wantCalls {
				t.Fatalf("aggregate calls = %d, want %d", repo.aggregateCalls, tc.wantCalls)
			}

			if tc.wantCalls == 0 {
				// Legacy path: the aggregate query is never consulted.
				if res.SpeedInsight.TimeDistribution.Subuh != 0 {
					t.Fatalf("legacy period should not read the aggregate, got subuh %d", res.SpeedInsight.TimeDistribution.Subuh)
				}
				return
			}

			if !repo.lastAggregateStart.Equal(tc.wantStart) || !repo.lastAggregateEnd.Equal(tc.wantEnd) {
				t.Fatalf("aggregate range = [%s, %s], want [%s, %s]",
					repo.lastAggregateStart.Format("2006-01-02"), repo.lastAggregateEnd.Format("2006-01-02"),
					tc.wantStart.Format("2006-01-02"), tc.wantEnd.Format("2006-01-02"))
			}

			// Scoped aggregate: 600s all in subuh => 100% subuh, prime = subuh.
			if res.SpeedInsight.TimeDistribution.Subuh != 100 {
				t.Fatalf("subuh pct = %d, want 100", res.SpeedInsight.TimeDistribution.Subuh)
			}
			if res.SpeedInsight.PrimeTimeWindow != timeutil.PrayerWindowLabel("subuh") {
				t.Fatalf("prime window = %q, want subuh label", res.SpeedInsight.PrimeTimeWindow)
			}
			// averageMinutesPerPage from scoped 600s/10 pages = 1.0
			if res.SpeedInsight.AverageMinutesPerPage != 1.0 {
				t.Fatalf("avg minutes per page = %v, want 1.0 (scoped aggregate)", res.SpeedInsight.AverageMinutesPerPage)
			}
		})
	}
}

// TestGetAnalytics_UnknownPeriodFallsBackToLegacy proves a bad period value
// degrades to the legacy payload instead of failing the request.
func TestGetAnalytics_UnknownPeriodFallsBackToLegacy(t *testing.T) {
	repo := &mockAnalyticsRepo{}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	if _, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "fortnight"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.aggregateCalls != 0 {
		t.Fatalf("unknown period must not query the aggregate, got %d calls", repo.aggregateCalls)
	}
}
