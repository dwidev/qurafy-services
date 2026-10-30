package usecase_test

import (
	"context"
	"testing"

	analyticsentity "qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/recap/entity"
	"qurafy-services/internal/recap/usecase"
	"qurafy-services/pkg/entitlement"
)

// TestWeeklyRecap_TotalSecondsEqualsSumOfDays is the guard against silent data
// loss in the duration rework. Whatever rounding minutes/hours use for display,
// the seconds carried by the total must equal the sum of the seconds carried by
// every day, and both must equal the raw store values.
//
// The sample deliberately uses durations that round awkwardly (6s, 29s, 90s,
// 179s, 3601s) because those are exactly the rows where the old
// "minimum 1 minute" rule inflated the daily numbers.
func TestWeeklyRecap_TotalSecondsEqualsSumOfDays(t *testing.T) {
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 6},
		{Date: parseDate("2020-01-07"), DurationSeconds: 29},
		{Date: parseDate("2020-01-08"), DurationSeconds: 90},
		{Date: parseDate("2020-01-09"), DurationSeconds: 179},
		{Date: parseDate("2020-01-10"), DurationSeconds: 3601},
	}

	expectedSeconds := 0
	for _, stat := range stats {
		expectedSeconds += stat.DurationSeconds
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.TotalReading.Seconds != expectedSeconds {
		t.Fatalf("total seconds = %d, want %d", res.TotalReading.Seconds, expectedSeconds)
	}

	sumOfDailySeconds := 0
	for _, day := range res.DailyBreakdown {
		sumOfDailySeconds += day.Duration.Seconds
	}
	if sumOfDailySeconds != res.TotalReading.Seconds {
		t.Fatalf("sum of daily seconds = %d, total = %d", sumOfDailySeconds, res.TotalReading.Seconds)
	}
}

// TestWeeklyRecap_ShortSessionsDoNotInflateMinutes pins the specific regression
// the duration rework fixed: five days of a few seconds each used to be reported
// as several full minutes.
func TestWeeklyRecap_ShortSessionsDoNotInflateMinutes(t *testing.T) {
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 6},
		{Date: parseDate("2020-01-07"), DurationSeconds: 6},
		{Date: parseDate("2020-01-08"), DurationSeconds: 6},
	}
	// 18 seconds total: the old rule reported 1 minute per day (3 total).
	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.TotalReading.Seconds != 18 {
		t.Errorf("total seconds = %d, want 18", res.TotalReading.Seconds)
	}
	if res.TotalReading.Minutes != 0 {
		t.Errorf("total minutes = %d, want 0 (18s is not a minute)", res.TotalReading.Minutes)
	}

	for _, day := range res.DailyBreakdown {
		if day.Duration.Seconds > 0 && day.Duration.Minutes != 0 {
			t.Errorf("day %s: %ds reported as %d minutes", day.Date, day.Duration.Seconds, day.Duration.Minutes)
		}
	}
}

// TestWeeklyRecap_SessionDurationBlock checks that per-session durations are
// emitted in the same seconds/minutes/hours shape as day and week totals, and
// that an untimed session omits the block instead of sending zeros.
func TestWeeklyRecap_SessionDurationBlock(t *testing.T) {
	svc := usecase.New(&mockStatsReader{stats: []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 1200, PagesRead: 10, IsTargetMet: true},
	}}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: []entity.RecapSchedule{
			{
				Date: parseDate("2020-01-06"),
				Sessions: []entity.RecapSession{
					{Duration: durationPtr(300)},
					{Duration: nil},
				},
			},
		}})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	monday := res.DailyBreakdown[0]
	// Sessions now live inside each schedule, so read them from there.
	if len(monday.Schedules) != 1 {
		t.Fatalf("expected 1 schedule, got %d", len(monday.Schedules))
	}

	sessions := monday.Schedules[0].Sessions
	if len(sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(sessions))
	}

	timed := sessions[0]
	if timed.Duration == nil {
		t.Fatalf("timed session lost its duration block")
	}
	if timed.Duration.Seconds != 300 || timed.Duration.Minutes != 5 || timed.Duration.Hours != 0.1 {
		t.Errorf("session duration = %+v, want 300s/5m/0.1h", *timed.Duration)
	}

	if sessions[1].Duration != nil {
		t.Errorf("untimed session should omit duration, got %+v", *sessions[1].Duration)
	}
}

// durationPtr builds the wire Duration the adapter would emit for raw seconds.
func durationPtr(seconds int) *analyticsentity.Duration {
	duration := analyticsentity.NewDuration(seconds)

	return &duration
}
