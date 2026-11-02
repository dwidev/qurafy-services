package usecase_test

import (
	"context"
	"testing"

	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

func TestWeeklyRecap_GroupOnlyDayWithoutPlanScheduleStillHasSchedules(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-10-26")
	friday := monday.AddDate(0, 0, 4)

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: friday, Scope: recapentity.ScopeGroup, DurationSeconds: 61, PagesRead: 3},
		},
		schedules: []recapentity.RecapSchedule{},
	}).GetWeeklyRecap(context.Background(), "user-group-noplan", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	day := recap.DailyBreakdown[4]
	if day.Date != friday.Format(timeutil.DateFormat) {
		t.Fatalf("looked at %s, want %s", day.Date, friday.Format(timeutil.DateFormat))
	}

	if len(day.Schedules) == 0 {
		t.Fatalf("schedules is empty on a day with 61s of group reading and no plan schedule")
	}

	group := day.Schedules[0]
	if group.Scope != recapentity.RecapSessionScopeGroup {
		t.Errorf("scope = %q, want group", group.Scope)
	}

	if group.Duration.Seconds != 61 {
		t.Errorf("entry duration = %ds, want 61s", group.Duration.Seconds)
	}

	if group.PagesRead != 3 {
		t.Errorf("entry pagesRead = %d, want 3", group.PagesRead)
	}

	for _, entry := range day.Schedules {
		if entry.Scope == recapentity.RecapSessionScopePersonal {
			t.Errorf("a group-only day must not invent a personal entry, got %+v", entry)
		}
	}
}

func scheduleSeconds(day recapentity.DailyRecap, scope string) int {
	seconds := 0

	for _, entry := range day.Schedules {
		if entry.Scope == scope {
			seconds += entry.Duration.Seconds
		}
	}

	return seconds
}

func schedulePages(day recapentity.DailyRecap, scope string) int {
	pages := 0

	for _, entry := range day.Schedules {
		if entry.Scope == scope {
			pages += entry.PagesRead
		}
	}

	return pages
}

func TestWeeklyRecap_GroupReadingIsCountedOnce(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-10-26")

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 61, PagesRead: 3},
		},
		schedules: []recapentity.RecapSchedule{},
	}).GetWeeklyRecap(context.Background(), "user-once", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	day := recap.DailyBreakdown[0]

	fromSchedules := 0
	for _, entry := range day.Schedules {
		fromSchedules += entry.Duration.Seconds
	}

	if fromSchedules != recap.TotalReading.Seconds {
		t.Errorf("sum of schedules = %ds, totalReading = %ds, want them equal",
			fromSchedules, recap.TotalReading.Seconds)
	}

	if recap.TotalReading.Seconds != 61 {
		t.Errorf("totalReading = %ds, want 61s", recap.TotalReading.Seconds)
	}

	if recap.TotalPagesRead != 3 {
		t.Errorf("totalPagesRead = %d, want 3", recap.TotalPagesRead)
	}
}
