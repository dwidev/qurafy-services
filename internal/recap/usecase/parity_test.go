package usecase_test

import (
	"context"
	"testing"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/internal/recap/usecase"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// recapStatsRepo is the minimal recap repository for parity tests: daily stats,
// plus optional schedules so tests can assert on the per-day session list.
type recapStatsRepo struct {
	stats []recapentity.DailyStat
	// schedules, when set, is returned as the week's schedules — this is where
	// the per-day sessions live.
	schedules []recapentity.RecapSchedule
}

func (r *recapStatsRepo) FindDailyStatsRange(context.Context, string, time.Time, time.Time) ([]recapentity.DailyStat, error) {
	return r.stats, nil
}

func (r *recapStatsRepo) FindPauseRanges(context.Context, string) (recapentity.PauseRanges, error) {
	return recapentity.PauseRanges{}, nil
}

func (r *recapStatsRepo) FindSchedulesForRecap(context.Context, string, time.Time, time.Time) ([]recapentity.RecapSchedule, error) {
	return r.schedules, nil
}

func newRecapService(repo *recapStatsRepo) *usecase.Service {
	return usecase.New(repo).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(repo)
}

// TestWeeklyRecap_KeepsPersonalAndGroupOnSameDay is the regression test for the
// inconsistency between the weekly recap and the analytics week tab.
//
// The analytics store returns ONE ROW PER (date, scope). A day where the user
// read alone AND in a group therefore yields two rows sharing a date. Previously
// recap keyed rows by date in a map, so the group row overwrote the personal one
// and that day silently lost half its duration — while analytics reported both.
//
// Recap now splits the scopes exactly like analytics computeWeeklyOverview, so
// the two endpoints agree: 300s personal + 300s group = 600s total.
func TestWeeklyRecap_KeepsPersonalAndGroupOnSameDay(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-09-07") // a Monday

	repo := &recapStatsRepo{stats: []recapentity.DailyStat{
		// Same day, two scopes: 5 minutes alone + 5 minutes in a group.
		{Date: monday, Scope: "personal", DurationSeconds: 300, PagesRead: 2, IsTargetMet: true},
		{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 300, PagesRead: 3},
	}}

	recap, err := newRecapService(repo).GetWeeklyRecap(context.Background(), "user-dup", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Total must include BOTH scopes — this is the number analytics reports.
	if got, want := recap.TotalReading.Seconds, 600; got != want {
		t.Errorf("totalReading = %ds, want %ds (personal 300 + group 300)", got, want)
	}
	if got, want := recap.TotalPersonalReading.Seconds, 300; got != want {
		t.Errorf("totalPersonalReading = %ds, want %ds", got, want)
	}
	if got, want := recap.TotalGroupReading.Seconds, 300; got != want {
		t.Errorf("totalGroupReading = %ds, want %ds", got, want)
	}
	if got, want := recap.TotalPagesRead, 5; got != want {
		t.Errorf("totalPagesRead = %d, want %d (2 personal + 3 group)", got, want)
	}
	if got, want := recap.TotalPersonalPages, 2; got != want {
		t.Errorf("totalPersonalPages = %d, want %d", got, want)
	}
	if got, want := recap.TotalGroupPages, 3; got != want {
		t.Errorf("totalGroupPages = %d, want %d", got, want)
	}

	day := recap.DailyBreakdown[0]
	if got, want := scheduleSeconds(day, recapentity.RecapSessionScopePersonal), 300; got != want {
		t.Errorf("day personal duration = %ds, want %ds", got, want)
	}
	if got, want := scheduleSeconds(day, recapentity.RecapSessionScopeGroup), 300; got != want {
		t.Errorf("day group duration = %ds, want %ds", got, want)
	}
	if got, want := schedulePages(day, recapentity.RecapSessionScopePersonal), 2; got != want {
		t.Errorf("day personal pagesRead = %d, want %d", got, want)
	}
	if got, want := schedulePages(day, recapentity.RecapSessionScopeGroup), 3; got != want {
		t.Errorf("day group pagesRead = %d, want %d", got, want)
	}

	// The scoped totals must re-add to the combined total exactly. This holds
	// only because everything is accumulated from raw seconds.
	if sum := recap.TotalPersonalReading.Seconds + recap.TotalGroupReading.Seconds; sum != recap.TotalReading.Seconds {
		t.Errorf("personal+group = %ds, want %ds (combined)", sum, recap.TotalReading.Seconds)
	}
}

// TestWeeklyRecap_DayOnlyInGroupIsNotMissed pins how a group-only day is
// classified: group reading still counts as activity for the day status, but a
// group-only day cannot satisfy the personal daily target.
func TestWeeklyRecap_DayOnlyInGroupIsNotMissed(t *testing.T) {
	pastMonday, _ := timeutil.ParseDate("2020-01-06")
	tuesday := pastMonday.AddDate(0, 0, 1)

	repo := &recapStatsRepo{stats: []recapentity.DailyStat{
		// Monday: group only.
		{Date: pastMonday, Scope: recapentity.ScopeGroup, DurationSeconds: 600, PagesRead: 4},
	}}

	recap, err := newRecapService(repo).GetWeeklyRecap(context.Background(), "user-group-only", pastMonday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	monday := recap.DailyBreakdown[0]
	if got := scheduleSeconds(monday, recapentity.RecapSessionScopePersonal); got != 0 {
		t.Errorf("personal duration = %ds, want 0", got)
	}
	if got := scheduleSeconds(monday, recapentity.RecapSessionScopeGroup); got != 600 {
		t.Errorf("group duration = %ds, want 600", got)
	}
	if monday.Status == "missed" {
		t.Errorf("status = missed, want an active status: group reading still counts as activity")
	}
	if monday.IsTargetMet {
		t.Errorf("isTargetMet = true, want false: target is personal discipline")
	}

	// A day with no rows at all stays missed, proving the fix did not make the
	// whole week look active.
	if got := recap.DailyBreakdown[1].Date; got != tuesday.Format(timeutil.DateFormat) {
		t.Fatalf("unexpected day layout: %s", got)
	}
	if recap.DailyBreakdown[1].Status != "missed" {
		t.Errorf("empty day status = %s, want missed", recap.DailyBreakdown[1].Status)
	}
}

// TestWeeklyRecap_SingleScopeMatchesAnalytics is the control case: with exactly
// one row per day the two endpoints agree. That proves the divergence comes
// from duplicate-date handling, not from rounding or windowing.
func TestWeeklyRecap_SingleScopeMatchesAnalytics(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-09-07")

	var stats []recapentity.DailyStat
	wantSeconds := 0
	for i := range 7 {
		secs := 100 + i*37 // uneven values so a rounding mismatch would surface
		wantSeconds += secs
		stats = append(stats, recapentity.DailyStat{
			Date:            monday.AddDate(0, 0, i),
			DurationSeconds: secs,
			PagesRead:       1,
		})
	}

	recap, err := newRecapService(&recapStatsRepo{stats: stats}).
		GetWeeklyRecap(context.Background(), "user-single", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if recap.TotalReading.Seconds != wantSeconds {
		t.Errorf("total = %ds, want %ds", recap.TotalReading.Seconds, wantSeconds)
	}

	// Same rounding contract as analytics: seconds is the source of truth and
	// minutes/hours are derived from it.
	if want := analyticsentity.NewDuration(wantSeconds); recap.TotalReading != want {
		t.Errorf("total = %+v, want %+v derived from seconds", recap.TotalReading, want)
	}

	// Verify every day reports its seconds through the schedule entry, in the
	// same Duration shape analytics emits.
	for i, day := range recap.DailyBreakdown {
		secs := 100 + i*37
		got := scheduleSeconds(day, recapentity.RecapSessionScopePersonal)
		if got != secs {
			t.Errorf("day %d duration = %ds, want %ds", i, got, secs)
			continue
		}

		if day.Schedules[0].Duration != analyticsentity.NewDuration(secs) {
			t.Errorf("day %d duration block = %+v, want %+v", i, day.Schedules[0].Duration, analyticsentity.NewDuration(secs))
		}
	}
}

// TestWeeklyRecap_ScopeTotalsReaddToCombined locks the arithmetic contract that
// makes recap comparable to the analytics week tab.
//
// Analytics computes its week total as sum(personal) + sum(group) over raw
// seconds, then rounds once. Recap must do the same, so that:
//
//  1. sum(days personal+group seconds) == totalReading.seconds, and
//  2. totalPersonalReading + totalGroupReading == totalReading (as objects,
//     not just as seconds).
//
// A recap that summed already-rounded minutes would violate both.
func TestWeeklyRecap_ScopeTotalsReaddToCombined(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-09-07")

	// Deliberately odd values that round differently per day, so any
	// per-day-rounding implementation diverges. Every non-zero value is at least
	// a full minute, because the recap no longer reports sub-minute reading.
	personal := []int{61, 131, 67, 605, 0, 0, 89}
	group := []int{73, 0, 107, 601, 0, 65, 0}

	var stats []recapentity.DailyStat
	wantPersonal, wantGroup := 0, 0
	for i := range 7 {
		day := monday.AddDate(0, 0, i)
		if personal[i] > 0 {
			stats = append(stats, recapentity.DailyStat{
				Date: day, Scope: "personal", DurationSeconds: personal[i], PagesRead: 1,
			})
			wantPersonal += personal[i]
		}
		if group[i] > 0 {
			stats = append(stats, recapentity.DailyStat{
				Date: day, Scope: recapentity.ScopeGroup, DurationSeconds: group[i], PagesRead: 1,
			})
			wantGroup += group[i]
		}
	}

	recap, err := newRecapService(&recapStatsRepo{stats: stats}).
		GetWeeklyRecap(context.Background(), "user-readd", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if recap.TotalPersonalReading.Seconds != wantPersonal {
		t.Errorf("totalPersonalReading = %ds, want %ds", recap.TotalPersonalReading.Seconds, wantPersonal)
	}
	if recap.TotalGroupReading.Seconds != wantGroup {
		t.Errorf("totalGroupReading = %ds, want %ds", recap.TotalGroupReading.Seconds, wantGroup)
	}
	if got, want := recap.TotalReading.Seconds, wantPersonal+wantGroup; got != want {
		t.Errorf("totalReading = %ds, want %ds", got, want)
	}

	// Invariant 1: the seconds carried by every schedule must add up to the week
	// total exactly, with nothing counted twice.
	sumDays := 0
	for _, day := range recap.DailyBreakdown {
		for _, entry := range day.Schedules {
			sumDays += entry.Duration.Seconds
		}
	}
	if sumDays != recap.TotalReading.Seconds {
		t.Errorf("sum of schedule seconds = %d, want %d (totalReading)", sumDays, recap.TotalReading.Seconds)
	}

	// Invariant 2: the scoped Duration objects must re-add to the combined one.
	if want := analyticsentity.NewDuration(wantPersonal + wantGroup); recap.TotalReading != want {
		t.Errorf("totalReading = %+v, want %+v", recap.TotalReading, want)
	}
}
