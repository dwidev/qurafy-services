package usecase_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/internal/recap/usecase"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// countingRecapRepo counts repository calls so a regression that introduces a
// per-day query (N+1) fails the test instead of quietly degrading latency.
type countingRecapRepo struct {
	stats      []recapentity.DailyStat
	dailyCalls atomic.Int32
	schCalls   atomic.Int32
	pauseCalls atomic.Int32
}

func (r *countingRecapRepo) FindDailyStatsRange(context.Context, string, time.Time, time.Time) ([]recapentity.DailyStat, error) {
	r.dailyCalls.Add(1)
	return r.stats, nil
}

func (r *countingRecapRepo) FindPauseRanges(context.Context, string) (recapentity.PauseRanges, error) {
	r.pauseCalls.Add(1)
	return nil, nil
}

func (r *countingRecapRepo) FindSchedulesForRecap(context.Context, string, time.Time, time.Time) ([]recapentity.RecapSchedule, error) {
	r.schCalls.Add(1)
	return nil, nil
}

// TestWeeklyRecap_UsesConstantNumberOfQueries guards the performance contract of
// the weekly recap: building a week must cost a fixed number of repository
// calls, independent of how many days carry data.
//
// The scope split (personal vs group) is done in memory over one range query, so
// adding group rows does NOT add a query. If someone later "fixes" something by
// querying per day or per scope, this test fails.
func TestWeeklyRecap_UsesConstantNumberOfQueries(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")

	build := func(t *testing.T, stats []recapentity.DailyStat) (daily, schedules, pauses int32) {
		t.Helper()

		repo := &countingRecapRepo{stats: stats}
		if _, err := usecase.New(repo).WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).GetWeeklyRecap(context.Background(), "user-q", monday.Format(timeutil.DateFormat)); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		return repo.dailyCalls.Load(), repo.schCalls.Load(), repo.pauseCalls.Load()
	}

	// Case A: one day, one scope.
	dailyA, schA, pauseA := build(t, []recapentity.DailyStat{
		{Date: monday, Scope: "personal", DurationSeconds: 600},
	})

	// Case B: seven days, BOTH scopes on every day (14 rows).
	var dense []recapentity.DailyStat
	for i := range 7 {
		day := monday.AddDate(0, 0, i)
		dense = append(dense,
			recapentity.DailyStat{Date: day, Scope: "personal", DurationSeconds: 600},
			recapentity.DailyStat{Date: day, Scope: recapentity.ScopeGroup, DurationSeconds: 300},
		)
	}
	dailyB, schB, pauseB := build(t, dense)

	if dailyA != dailyB || schA != schB || pauseA != pauseB {
		t.Fatalf("query count grew with data: sparse=(daily %d, schedules %d, pauses %d) dense=(daily %d, schedules %d, pauses %d)",
			dailyA, schA, pauseA, dailyB, schB, pauseB)
	}

	// Exactly one range query per source — no per-day, no per-scope fan-out.
	if dailyA > 1 {
		t.Errorf("daily stats queries = %d, want at most 1 range query", dailyA)
	}
	if schA > 1 {
		t.Errorf("schedule queries = %d, want at most 1 range query", schA)
	}
	if pauseA > 1 {
		t.Errorf("pause queries = %d, want at most 1 query", pauseA)
	}
}
