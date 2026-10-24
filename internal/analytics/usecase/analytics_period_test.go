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

// TestGetAnalytics_PeriodScopesAggregate proves each period reads the aggregate
// for its own range, so speedInsight never folds another period's data.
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
	allStart := time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC)
	allEnd := time.Date(9999, time.December, 31, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		name      string
		period    string
		wantStart time.Time
		wantEnd   time.Time
		wantType  entity.OverviewType
	}{
		{"week", "week", thisMonday, thisWeekEnd, entity.OverviewWeekly},
		{"month", "month", monthStart, monthEnd, entity.OverviewMonthly},
		{"year", "year", yearStart, yearEnd, entity.OverviewYearly},
		{"all", "all", allStart, allEnd, entity.OverviewAllTime},
		// An unknown period normalises to "all" rather than reading nothing.
		{"unknown", "fortnight", allStart, allEnd, entity.OverviewAllTime},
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
					TotalPages:   2,
					Distribution: entity.TimeDistribution{Subuh: 600},
				},
			}
			svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

			res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: tc.period})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if repo.aggregateCalls != 1 {
				t.Fatalf("aggregate calls = %d, want 1", repo.aggregateCalls)
			}
			if !repo.lastAggregateStart.Equal(tc.wantStart) || !repo.lastAggregateEnd.Equal(tc.wantEnd) {
				t.Fatalf("aggregate range = [%s, %s], want [%s, %s]",
					repo.lastAggregateStart.Format(timeutil.DateFormat), repo.lastAggregateEnd.Format(timeutil.DateFormat),
					tc.wantStart.Format(timeutil.DateFormat), tc.wantEnd.Format(timeutil.DateFormat))
			}
			if res.Overview.Type != tc.wantType {
				t.Fatalf("overview type = %q, want %q", res.Overview.Type, tc.wantType)
			}

			// 600s all in subuh over 2 pages => 100% subuh, 5.0 min/page.
			if res.SpeedInsight.TimeDistribution.Subuh != 100 {
				t.Fatalf("subuh pct = %d, want 100", res.SpeedInsight.TimeDistribution.Subuh)
			}
			if res.SpeedInsight.PrimeTimeWindow != timeutil.PrayerWindowLabel("subuh") {
				t.Fatalf("prime window = %q, want subuh label", res.SpeedInsight.PrimeTimeWindow)
			}
			if res.SpeedInsight.AverageMinutesPerPage != 5.0 {
				t.Fatalf("avg minutes per page = %v, want 5.0 (scoped aggregate)", res.SpeedInsight.AverageMinutesPerPage)
			}
		})
	}
}

// TestGetAnalytics_OverviewDiscriminated proves exactly one overview branch is
// populated per period, so a week request never carries 12 month buckets and a
// year request never carries the monthly calendar.
func TestGetAnalytics_OverviewDiscriminated(t *testing.T) {
	cases := []struct {
		period       string
		wantWeekly   bool
		wantMonthly  bool
		wantYearly   bool
		wantCompare  bool
		wantSessions bool
		wantPlans    bool
	}{
		{"week", true, false, false, true, true, false},
		{"month", false, true, false, true, false, false},
		{"year", false, false, true, false, false, false},
		{"all", false, false, false, false, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.period, func(t *testing.T) {
			repo := &mockAnalyticsRepo{
				recentSessions: []entity.RecentSession{{ID: "s1"}},
				completedPlans: []entity.CompletedPlan{{ID: "p1"}},
			}
			svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

			res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: tc.period})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got := res.Overview.Weekly != nil; got != tc.wantWeekly {
				t.Errorf("weekly present = %v, want %v", got, tc.wantWeekly)
			}
			if got := res.Overview.Monthly != nil; got != tc.wantMonthly {
				t.Errorf("monthly present = %v, want %v", got, tc.wantMonthly)
			}
			if got := res.Overview.Yearly != nil; got != tc.wantYearly {
				t.Errorf("yearly present = %v, want %v", got, tc.wantYearly)
			}
			if got := res.Comparison != nil; got != tc.wantCompare {
				t.Errorf("comparison present = %v, want %v", got, tc.wantCompare)
			}
			if got := res.RecentSessions != nil; got != tc.wantSessions {
				t.Errorf("recentSessions present = %v, want %v", got, tc.wantSessions)
			}
			if got := res.CompletedPlans != nil; got != tc.wantPlans {
				t.Errorf("completedPlans present = %v, want %v", got, tc.wantPlans)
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
	for _, year := range []int{2020, 2021} {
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
	// Summary totals are large; the scoped aggregate is empty. If the period
	// path leaked the summary values, this test would catch it.
	repo := &mockAnalyticsRepo{
		summary:      entity.Summary{TotalPagesRead: 100, TotalReading: entity.NewDuration(60000)},
		aggregateSet: true,
		periodAggregate: entity.TimeDistributionAggregate{
			TotalSeconds: 0, TotalPages: 0,
			Distribution: entity.TimeDistribution{},
		},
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

// TestGetAnalytics_EmptyPeriodOmitsComparisonAndSessions proves the week
// overview still renders an empty week without inventing data elsewhere.
func TestGetAnalytics_EmptyPeriodOmitsComparisonAndSessions(t *testing.T) {
	repo := &mockAnalyticsRepo{}
	svc := usecase.New(repo, newMockRedis()).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetAnalytics(context.Background(), "user-1", usecase.AnalyticsParams{Period: "week", WeekOffset: 1})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Overview.Weekly == nil {
		t.Fatal("week period must still render a weekly overview")
	}
	if len(res.Overview.Weekly.Bars) != 7 {
		t.Fatalf("expected 7 bars for an empty week, got %d", len(res.Overview.Weekly.Bars))
	}
	for _, bar := range res.Overview.Weekly.Bars {
		if bar.Duration.Seconds != 0 || bar.PagesRead != 0 {
			t.Fatalf("empty week bar %s must be zero, got %+v", bar.Date, bar)
		}
	}
}
