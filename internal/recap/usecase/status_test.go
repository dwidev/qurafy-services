package usecase_test

import (
	"context"
	"testing"

	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

// TestWeeklyRecap_StatusIsDecidedPerScope locks how a day is classified when it
// carries one or both scopes. This is the rule agreed with the client:
//
//   - a scope with NO activity imposes nothing, so a user who reads only alone
//     (or only in a group) can still reach "completed";
//   - a scope WITH activity must meet the threshold, so a day that mixed both
//     needs both to qualify;
//   - the threshold follows the display rule: 30 seconds is the first value that
//     renders as 1 minute, so 25 seconds is never "completed".
func TestWeeklyRecap_StatusIsDecidedPerScope(t *testing.T) {
	// A fixed past Monday keeps "today"/"upcoming" out of the picture.
	monday, _ := timeutil.ParseDate("2020-01-06")

	tests := []struct {
		name            string
		personalSeconds int
		personalPages   int
		groupSeconds    int
		groupPages      int
		wantStatus      string
		wantCompleted   bool
		wantActive      bool
	}{
		{
			name:            "personal only, above threshold -> completed",
			personalSeconds: 600,
			wantStatus:      "completed",
			wantCompleted:   true,
			wantActive:      true,
		},
		{
			name:         "group only, above threshold -> completed",
			groupSeconds: 600, groupPages: 4,
			wantStatus:    "completed",
			wantCompleted: true,
			wantActive:    true,
		},
		{
			name:            "both scopes above threshold -> completed",
			personalSeconds: 600,
			groupSeconds:    300, groupPages: 2,
			wantStatus:    "completed",
			wantCompleted: true,
			wantActive:    true,
		},
		{
			// The reported case: 25 seconds of group reading. It has activity, so
			// it is not "missed", but it renders 0 minutes and must not be
			// "completed" either.
			name:         "group only, 25 seconds -> incomplete",
			groupSeconds: 25, groupPages: 16,
			wantStatus:    "incomplete",
			wantCompleted: false,
			wantActive:    true,
		},
		{
			name:            "personal only, 25 seconds -> incomplete",
			personalSeconds: 25,
			wantStatus:      "incomplete",
			wantCompleted:   false,
			wantActive:      true,
		},
		{
			name:            "both present, group falls short -> incomplete",
			personalSeconds: 600,
			groupSeconds:    25, groupPages: 16,
			wantStatus:    "incomplete",
			wantCompleted: false,
			wantActive:    true,
		},
		{
			name:            "both present, personal falls short -> incomplete",
			personalSeconds: 29,
			groupSeconds:    600, groupPages: 4,
			wantStatus:    "incomplete",
			wantCompleted: false,
			wantActive:    true,
		},
		{
			// Exactly at the display boundary: 30s renders as 1 minute, so it counts.
			name:          "group only, exactly 30 seconds -> completed",
			groupSeconds:  30,
			wantStatus:    "completed",
			wantCompleted: true,
			wantActive:    true,
		},
		{
			name:          "no reading at all -> missed",
			wantStatus:    "missed",
			wantCompleted: false,
			wantActive:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stats []recapentity.DailyStat
			if tc.personalSeconds > 0 || tc.personalPages > 0 {
				stats = append(stats, recapentity.DailyStat{
					Date: monday, Scope: "personal",
					DurationSeconds: tc.personalSeconds, PagesRead: tc.personalPages,
				})
			}
			if tc.groupSeconds > 0 || tc.groupPages > 0 {
				stats = append(stats, recapentity.DailyStat{
					Date: monday, Scope: recapentity.ScopeGroup,
					DurationSeconds: tc.groupSeconds, PagesRead: tc.groupPages,
				})
			}

			recap, err := newRecapService(&recapStatsRepo{stats: stats}).
				GetWeeklyRecap(context.Background(), "user-scope", monday.Format(timeutil.DateFormat))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			day := recap.DailyBreakdown[0]
			if day.Status != tc.wantStatus {
				t.Errorf("status = %q, want %q", day.Status, tc.wantStatus)
			}

			if got := recap.CompletedDays; (got == 1) != tc.wantCompleted {
				t.Errorf("completedDays = %d, want completed=%v", got, tc.wantCompleted)
			}
			if got := recap.ActiveDays; (got == 1) != tc.wantActive {
				t.Errorf("activeDays = %d, want active=%v", got, tc.wantActive)
			}

			// Reading below the threshold must still be reported truthfully.
			if day.Duration.Seconds != tc.personalSeconds {
				t.Errorf("day duration = %ds, want %ds", day.Duration.Seconds, tc.personalSeconds)
			}
			if day.GroupDuration.Seconds != tc.groupSeconds {
				t.Errorf("day groupDuration = %ds, want %ds", day.GroupDuration.Seconds, tc.groupSeconds)
			}
		})
	}
}

// TestWeeklyRecap_ShortReadingKeepsTotals proves the status change does not
// discard data: a 25-second session is still counted in the week totals and in
// activeDays, it simply does not make the day "completed".
func TestWeeklyRecap_ShortReadingKeepsTotals(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")

	recap, err := newRecapService(&recapStatsRepo{stats: []recapentity.DailyStat{
		{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 25, PagesRead: 16},
	}}).GetWeeklyRecap(context.Background(), "user-short", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if recap.TotalReading.Seconds != 25 {
		t.Errorf("totalReading = %ds, want 25s (short reading must not be dropped)", recap.TotalReading.Seconds)
	}
	if recap.TotalGroupReading.Seconds != 25 {
		t.Errorf("totalGroupReading = %ds, want 25s", recap.TotalGroupReading.Seconds)
	}
	if recap.ActiveDays != 1 {
		t.Errorf("activeDays = %d, want 1", recap.ActiveDays)
	}
	if recap.CompletedDays != 0 {
		t.Errorf("completedDays = %d, want 0", recap.CompletedDays)
	}
	if recap.IsEmpty {
		t.Errorf("isEmpty = true, want false: the user did read")
	}
	if got := recap.DailyBreakdown[0].Status; got != "incomplete" {
		t.Errorf("status = %q, want incomplete", got)
	}
}

// TestWeeklyRecap_TodayShortReadingStaysToday keeps the date-relative statuses
// intact: a short reading today reads "today", not "incomplete", because the day
// is still in progress.
func TestWeeklyRecap_TodayShortReadingStaysToday(t *testing.T) {
	today := timeutil.Today()
	monday, _ := timeutil.ThisWeekRange(today)

	// Put the short reading on today itself.
	recap, err := newRecapService(&recapStatsRepo{stats: []recapentity.DailyStat{
		{Date: timeutil.DateOnly(today), Scope: "personal", DurationSeconds: 10},
	}}).GetWeeklyRecap(context.Background(), "user-today", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	offset := int(timeutil.DateOnly(today).Sub(monday).Hours() / 24)
	day := recap.DailyBreakdown[offset]
	if day.Date != today.Format(timeutil.DateFormat) {
		t.Fatalf("looked at %s, want %s", day.Date, today.Format(timeutil.DateFormat))
	}
	if day.Status != "today" {
		t.Errorf("status = %q, want today", day.Status)
	}
	if recap.ActiveDays != 1 {
		t.Errorf("activeDays = %d, want 1", recap.ActiveDays)
	}
	if recap.CompletedDays != 0 {
		t.Errorf("completedDays = %d, want 0", recap.CompletedDays)
	}
}
