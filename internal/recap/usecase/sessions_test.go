package usecase_test

import (
	"context"
	"testing"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

// TestWeeklyRecap_SessionsFoldIntoOneEntryPerSchedule locks the shape the app
// needs: a day reports one entry per SCHEDULE, not one per raw session.
//
// Two personal sessions on the same plan day are ONE entry with SessionCount 2
// and their seconds summed; the group share is a SEPARATE entry. Merging them
// would hide which reading belonged to the plan and which to the group.
func TestWeeklyRecap_SessionsFoldIntoOneEntryPerSchedule(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")

	personalA := monday.Add(9 * time.Hour)
	personalB := monday.Add(12 * time.Hour)
	groupStart := monday.Add(20 * time.Hour)

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: "personal", DurationSeconds: 900, PagesRead: 5},
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 300, PagesRead: 2},
		},
		schedules: []recapentity.RecapSchedule{
			{
				Date: monday, PlanName: "Khatam Ramadhan", DayNumber: 1, TotalDays: 30,
				SurahNameID: "Al-Baqarah", SurahNameArabic: "البقرة",
				Sessions: []recapentity.RecapSession{
					// Two personal sessions on the SAME plan schedule.
					{SessionID: "p1", Scope: recapentity.RecapSessionScopePersonal,
						ScheduleID: "plan-day-1", StartedAt: &personalA,
						Duration: durPtr(600), Seconds: 600},
					{SessionID: "p2", Scope: recapentity.RecapSessionScopePersonal,
						ScheduleID: "plan-day-1", StartedAt: &personalB,
						Duration: durPtr(300), Seconds: 300},
					// One group share on its relay slot.
					{SessionID: "g1", Scope: recapentity.RecapSessionScopeGroup,
						ScheduleID: "relay-slot-9", GroupName: "Khatam Bareng",
						ScheduleDayNumber: 3, StartedAt: &groupStart,
						Duration: durPtr(300), Seconds: 300},
				},
			},
		},
	}).GetWeeklyRecap(context.Background(), "user-fold", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entries := recap.DailyBreakdown[0].Schedules
	if len(entries) != 2 {
		t.Fatalf("schedules = %d, want 2 (one personal, one group); sessions must fold per schedule", len(entries))
	}

	personal := entries[0]
	if personal.Scope != recapentity.RecapSessionScopePersonal {
		t.Fatalf("entries[0].scope = %q, want personal first", personal.Scope)
	}
	if personal.SessionCount != 2 || len(personal.Sessions) != 2 {
		t.Errorf("personal sessionCount = %d / sessions = %d, want 2 and 2",
			personal.SessionCount, len(personal.Sessions))
	}
	// 600 + 300 summed in seconds, then rounded once.
	if personal.Duration.Seconds != 900 || personal.Duration.Minutes != 15 {
		t.Errorf("personal summarised duration = %+v, want 900s/15m", personal.Duration)
	}
	if personal.PlanName != "Khatam Ramadhan" || personal.DayNumber != 1 || personal.TotalDays != 30 {
		t.Errorf("personal plan fields = %+v", personal)
	}
	if personal.SurahNameID != "Al-Baqarah" || personal.SurahNameArabic != "البقرة" {
		t.Errorf("personal surah names = %q/%q", personal.SurahNameID, personal.SurahNameArabic)
	}
	if personal.PagesRead != 5 {
		t.Errorf("personal pagesRead = %d, want 5", personal.PagesRead)
	}

	group := entries[1]
	if group.Scope != recapentity.RecapSessionScopeGroup {
		t.Fatalf("entries[1].scope = %q, want group", group.Scope)
	}
	if group.SessionCount != 1 || group.Duration.Seconds != 300 {
		t.Errorf("group summary = %+v, want 1 session / 300s", group)
	}
	// A group share names its group instead of borrowing the personal plan.
	if group.PlanName != "Khatam Bareng" {
		t.Errorf("group planName = %q, want the group name", group.PlanName)
	}
	if group.DayNumber != 3 {
		t.Errorf("group dayNumber = %d, want 3 (relay slot day)", group.DayNumber)
	}
	if group.PagesRead != 2 {
		t.Errorf("group pagesRead = %d, want 2", group.PagesRead)
	}
}

// TestWeeklyRecap_GroupOnlyDayReportsGroupSchedule covers the reader who joined
// only a group that day: the day still exposes one schedule entry, labelled with
// the group, so the app can show what was read.
func TestWeeklyRecap_GroupOnlyDayReportsGroupSchedule(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")
	start := monday.Add(20 * time.Hour)

	surahStart, ayahStart := 2, 1
	surahEnd, ayahEnd := 2, 5

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 240, PagesRead: 2},
		},
		schedules: []recapentity.RecapSchedule{
			{
				Date: monday, PlanName: "Khatam Ramadhan", DayNumber: 1, TotalDays: 30,
				Sessions: []recapentity.RecapSession{
					{SessionID: "g-only", Scope: recapentity.RecapSessionScopeGroup,
						ScheduleID: "relay-slot-1", GroupName: "Khatam Bareng", ScheduleDayNumber: 2,
						StartedAt: &start, Duration: durPtr(240), Seconds: 240,
						SlotStartSurah: &surahStart, SlotStartAyah: &ayahStart,
						SlotEndSurah: &surahEnd, SlotEndAyah: &ayahEnd},
				},
			},
		},
	}).GetWeeklyRecap(context.Background(), "user-group-only", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entries := recap.DailyBreakdown[0].Schedules
	if len(entries) != 1 {
		t.Fatalf("schedules = %d, want 1 (group only)", len(entries))
	}
	if entries[0].Scope != recapentity.RecapSessionScopeGroup {
		t.Errorf("scope = %q, want group", entries[0].Scope)
	}
	if entries[0].PlanName != "Khatam Bareng" {
		t.Errorf("planName = %q, want the group name", entries[0].PlanName)
	}
	// The relay slot's verse range becomes the schedule's planned range, enriched
	// from quran metadata rather than left as zeros.
	if entries[0].StartPosition == nil || entries[0].StartPosition.Surah != 2 || entries[0].StartPosition.Verse != 1 {
		t.Fatalf("startPosition = %+v, want surah 2 verse 1", entries[0].StartPosition)
	}
	if entries[0].StartPosition.Page == 0 || entries[0].StartPosition.Juz == 0 {
		t.Errorf("startPosition not enriched: %+v", entries[0].StartPosition)
	}
	if entries[0].EndPosition == nil || entries[0].EndPosition.Verse != 5 {
		t.Errorf("endPosition = %+v, want verse 5", entries[0].EndPosition)
	}
	// The personal segment stays empty; the group entry owns the reading.
	if recap.DailyBreakdown[0].Duration.Seconds != 0 {
		t.Errorf("personal duration = %ds, want 0", recap.DailyBreakdown[0].Duration.Seconds)
	}
}

// TestWeeklyRecap_ScopeWithTotalsButNoSessionsStillAppears guards the fallback:
// the stats table can hold a day whose session rows are gone, and hiding that
// entry would contradict the day's own totals.
func TestWeeklyRecap_ScopeWithTotalsButNoSessionsStillAppears(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: "personal", DurationSeconds: 600, PagesRead: 4},
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 120, PagesRead: 1},
		},
		schedules: []recapentity.RecapSchedule{
			{Date: monday, PlanName: "Khatam Ramadhan", DayNumber: 1, TotalDays: 30},
		},
	}).GetWeeklyRecap(context.Background(), "user-no-sessions", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entries := recap.DailyBreakdown[0].Schedules
	if len(entries) != 2 {
		t.Fatalf("schedules = %d, want 2 entries built from stored totals", len(entries))
	}
	if entries[0].Scope != recapentity.RecapSessionScopePersonal || entries[0].Duration.Seconds != 600 {
		t.Errorf("personal fallback = %+v, want 600s", entries[0])
	}
	if entries[0].PagesRead != 4 {
		t.Errorf("personal pagesRead = %d, want 4", entries[0].PagesRead)
	}
	if entries[1].Scope != recapentity.RecapSessionScopeGroup || entries[1].Duration.Seconds != 120 {
		t.Errorf("group fallback = %+v, want 120s", entries[1])
	}
}

func durPtr(seconds int) *analyticsentity.Duration {
	duration := analyticsentity.NewDuration(seconds)

	return &duration
}
