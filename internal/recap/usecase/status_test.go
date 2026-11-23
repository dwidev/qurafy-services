package usecase_test

import (
	"context"
	"testing"

	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

type statusCase struct {
	name            string
	personalSeconds int
	personalPages   int
	groupSeconds    int
	groupPages      int
	wantStatus      string
	wantCompleted   bool
	wantActive      bool
}

// TestWeeklyRecap_ReportsOnlyFullMinutes locks the reporting floor: a scope that
// does not reach a full minute is not reported at all. It produces no activity,
// no duration and no schedule entry — the day is classified as if that reading
// never happened.
func TestWeeklyRecap_ReportsOnlyFullMinutes(t *testing.T) {
	tests := []statusCase{
		{
			name:         "group 25 seconds -> dropped",
			groupSeconds: 25, groupPages: 16,
			wantStatus: "missed",
		},
		{
			name:            "personal 25 seconds -> dropped",
			personalSeconds: 25,
			wantStatus:      "missed",
		},
		{
			name:            "personal 600s + group 25s -> group dropped, personal counts",
			personalSeconds: 600, groupSeconds: 25, groupPages: 16,
			wantStatus: "completed", wantCompleted: true, wantActive: true,
		},
		{
			name:            "personal 59 seconds -> dropped",
			personalSeconds: 59,
			wantStatus:      "missed",
		},
		{
			name:         "group 59 seconds -> dropped",
			groupSeconds: 59, groupPages: 4,
			wantStatus: "missed",
		},
		{
			name:          "pages without a timer -> dropped",
			personalPages: 16,
			wantStatus:    "missed",
		},
		{
			name:            "personal exactly 60 seconds -> completed",
			personalSeconds: 60,
			wantStatus:      "completed", wantCompleted: true, wantActive: true,
		},
		{
			name:         "group exactly 60 seconds -> completed",
			groupSeconds: 60, groupPages: 2,
			wantStatus: "completed", wantCompleted: true, wantActive: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertDayStatus(t, tc)
		})
	}
}

// TestWeeklyRecap_StatusIsDecidedPerScope locks how a day is classified when both
// scopes clear the floor: a scope without activity imposes nothing, so reading
// only alone (or only in a group) can still complete the day.
func TestWeeklyRecap_StatusIsDecidedPerScope(t *testing.T) {
	tests := []statusCase{
		{
			name:            "personal only -> completed",
			personalSeconds: 600,
			wantStatus:      "completed", wantCompleted: true, wantActive: true,
		},
		{
			name:         "group only -> completed",
			groupSeconds: 600, groupPages: 4,
			wantStatus: "completed", wantCompleted: true, wantActive: true,
		},
		{
			name:            "both scopes -> completed",
			personalSeconds: 600,
			groupSeconds:    300, groupPages: 2,
			wantStatus: "completed", wantCompleted: true, wantActive: true,
		},
		{
			name:       "no reading at all -> missed",
			wantStatus: "missed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertDayStatus(t, tc)
		})
	}
}

func assertDayStatus(t *testing.T, tc statusCase) {
	t.Helper()

	monday, _ := timeutil.ParseDate("2020-01-06")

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
}

// TestWeeklyRecap_BelowFloorIsHidden proves the dropped reading disappears from
// every surface, not just from the status: the day total, the week total, the
// page counts, and the empty-state flag all behave as if it never happened.
func TestWeeklyRecap_BelowFloorIsHidden(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")

	recap, err := newRecapService(&recapStatsRepo{stats: []recapentity.DailyStat{
		{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 25, PagesRead: 16},
	}}).GetWeeklyRecap(context.Background(), "user-short", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if recap.TotalReading.Seconds != 0 {
		t.Errorf("totalReading = %ds, want 0s", recap.TotalReading.Seconds)
	}

	if recap.TotalGroupReading.Seconds != 0 {
		t.Errorf("totalGroupReading = %ds, want 0s", recap.TotalGroupReading.Seconds)
	}

	if recap.TotalPagesRead != 0 || recap.TotalGroupPages != 0 {
		t.Errorf("pages = %d/%d, want 0/0", recap.TotalPagesRead, recap.TotalGroupPages)
	}

	if recap.ActiveDays != 0 {
		t.Errorf("activeDays = %d, want 0", recap.ActiveDays)
	}

	day := recap.DailyBreakdown[0]
	if len(day.Schedules) != 0 {
		t.Errorf("day schedules = %d, want none for a dropped scope", len(day.Schedules))
	}

	if day.Status != "missed" {
		t.Errorf("status = %q, want missed", day.Status)
	}

	if !recap.IsEmpty {
		t.Errorf("isEmpty = false, want true: no reportable reading")
	}
}

// TestWeeklyRecap_TodayBelowFloorStaysToday keeps the date-relative statuses
// intact: a day still in progress reads "today", never "missed", even when its
// only reading was filtered out.
func TestWeeklyRecap_TodayBelowFloorStaysToday(t *testing.T) {
	today := timeutil.Today()
	monday, _ := timeutil.ThisWeekRange(today)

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

	if recap.ActiveDays != 0 {
		t.Errorf("activeDays = %d, want 0", recap.ActiveDays)
	}
}
