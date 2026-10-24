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

// TestGetAnalytics_MonthPeriodDiffersPerMonth proves that period=month with a
// different month (or year) scopes the aggregate to that calendar month, so
// January and February never share a range.
func TestGetAnalytics_MonthPeriodDiffersPerMonth(t *testing.T) {
	cases := []struct {
		name      string
		month     int
		year      int
		wantStart time.Time
		wantEnd   time.Time
	}{
		{"jan-2026", 1, 2026, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)},
		{"feb-2026", 2, 2026, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)},
		// Non-leap vs leap February: the range length must follow the calendar.
		{"feb-2024-leap", 2, 2024, time.Date(2024, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC)},
		{"feb-2025", 2, 2025, time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 2, 28, 0, 0, 0, 0, time.UTC)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockAnalyticsRepo{aggregateSet: true}
			svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

			if _, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{
				Period: "month", Month: tc.month, Year: tc.year,
			}); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !repo.lastAggregateStart.Equal(tc.wantStart) || !repo.lastAggregateEnd.Equal(tc.wantEnd) {
				t.Fatalf("aggregate range = [%s, %s], want [%s, %s]",
					repo.lastAggregateStart.Format("2006-01-02"), repo.lastAggregateEnd.Format("2006-01-02"),
					tc.wantStart.Format("2006-01-02"), tc.wantEnd.Format("2006-01-02"))
			}
		})
	}
}

// TestGetAnalytics_YearPeriodDiffersPerYear proves period=year scopes to the
// requested calendar year, not the current one.
func TestGetAnalytics_YearPeriodDiffersPerYear(t *testing.T) {
	for _, year := range []int{2024, 2025} {
		repo := &mockAnalyticsRepo{aggregateSet: true}
		svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

		if _, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{
			Period: "year", Year: year,
		}); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		wantStart := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
		wantEnd := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
		if !repo.lastAggregateStart.Equal(wantStart) || !repo.lastAggregateEnd.Equal(wantEnd) {
			t.Fatalf("year %d range = [%s, %s], want [%s, %s]", year,
				repo.lastAggregateStart.Format("2006-01-02"), repo.lastAggregateEnd.Format("2006-01-02"),
				wantStart.Format("2006-01-02"), wantEnd.Format("2006-01-02"))
		}
	}
}

// TestGetAnalytics_WeekOffsetPeriodUsesThatWeek proves period=week follows
// weekOffset: the aggregate is scoped to the requested past week, not the
// current one.
func TestGetAnalytics_WeekOffsetPeriodUsesThatWeek(t *testing.T) {
	today := timeutil.Today()
	lastMonday, lastSunday := timeutil.WeekRangeOffset(today, 1)

	repo := &mockAnalyticsRepo{aggregateSet: true}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	if _, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{
		Period: "week", WeekOffset: 1,
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.lastAggregateStart.Equal(lastMonday) || !repo.lastAggregateEnd.Equal(lastSunday) {
		t.Fatalf("aggregate range = [%s, %s], want last week [%s, %s]",
			repo.lastAggregateStart.Format("2006-01-02"), repo.lastAggregateEnd.Format("2006-01-02"),
			lastMonday.Format("2006-01-02"), lastSunday.Format("2006-01-02"))
	}
}

// TestGetAnalytics_EmptyPeriodReturnsZeroDistribution proves an empty range
// (e.g. a past week with no reading) yields an all-zero distribution, not
// values leaked from another period.
func TestGetAnalytics_EmptyPeriodReturnsZeroDistribution(t *testing.T) {
	// Legacy dist is large and non-zero; the scoped aggregate is empty. If the
	// period path leaked the legacy values, this test would catch it.
	repo := &mockAnalyticsRepo{
		distSeconds:  entity.TimeDistribution{Subuh: 9999},
		aggregateSet: true,
		periodAggregate: entity.TimeDistributionAggregate{
			TotalSeconds: 0, TotalPages: 0,
			Distribution: entity.TimeDistribution{},
		},
		summary: entity.Summary{TotalPagesRead: 100, TotalReading: entity.NewDuration(60000)},
	}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "week", WeekOffset: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.SpeedInsight.TimeDistribution != (entity.TimeDistribution{}) {
		t.Fatalf("empty period must have zero distribution, got %+v", res.SpeedInsight.TimeDistribution)
	}
	if res.SpeedInsight.AverageMinutesPerPage != 0 {
		t.Fatalf("empty period avg = %v, want 0", res.SpeedInsight.AverageMinutesPerPage)
	}
	if res.SpeedInsight.PrimeTimeWindow != "" {
		t.Fatalf("empty period prime window = %q, want empty", res.SpeedInsight.PrimeTimeWindow)
	}
}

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
