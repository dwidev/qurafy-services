package usecase_test

import (
	"context"
	"testing"
	"time"

	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

// TestWeeklyRecap_GroupSessionBelowFloorNeverReachesEntry reproduces a day whose
// stored group total clears the one-minute floor but whose only session was
// timed for 2 seconds. Summing raw sessions made the entry report 2s while the
// day and week totals said 61s — the same day contradicting itself.
func TestWeeklyRecap_GroupSessionBelowFloorNeverReachesEntry(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-10-26")
	startedAt := monday.Add(4*time.Hour + 45*time.Minute)

	surahStart, ayahStart := 27, 40
	surahEnd, ayahEnd := 27, 89

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			// The rollup row says 61 seconds: the day is reportable.
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 61, PagesRead: 9},
		},
		schedules: []recapentity.RecapSchedule{{
			// A group-only day has no plan schedule: the sessions arrive as a
			// carrier with no plan identity at all, so no personal entry may be
			// inferred from it.
			Date: monday,
			Sessions: []recapentity.RecapSession{
				{SessionID: "1aa94477-5d44-423f-90f8-26e0c160ae59",
					Scope:      recapentity.RecapSessionScopeGroup,
					ScheduleID: "relay-slot-1", GroupName: "Khatam Bersama",
					ScheduleDayNumber: 1, StartedAt: &startedAt,
					// A 2-second session: below the reporting floor.
					Seconds: 2, Duration: durPtr(2),
					SlotStartSurah: &surahStart, SlotStartAyah: &ayahStart,
					SlotEndSurah: &surahEnd, SlotEndAyah: &ayahEnd},
			},
		}},
	}).GetWeeklyRecap(context.Background(), "user-2s", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	day := recap.DailyBreakdown[0]
	if len(day.Schedules) != 1 {
		t.Fatalf("schedules = %d, want 1 (the day cleared the floor)", len(day.Schedules))
	}

	group := day.Schedules[0]
	// The entry must agree with the day and week totals, never with a raw
	// 2-second session that the floor already discarded.
	if group.Duration.Seconds != 61 {
		t.Errorf("entry duration = %ds, want 61s (the day's reported total)", group.Duration.Seconds)
	}

	if group.Duration.Seconds != recap.TotalGroupReading.Seconds {
		t.Errorf("entry = %ds but totalGroupReading = %ds",
			group.Duration.Seconds, recap.TotalGroupReading.Seconds)
	}

	for _, session := range group.Sessions {
		if session.Duration != nil && session.Duration.Seconds < 60 {
			t.Errorf("sub-minute session %s leaked into the entry: %ds",
				session.SessionID, session.Duration.Seconds)
		}
	}
}

// TestWeeklyRecap_FallbackEntryWithoutSessionsCountsAsNoSessions pins the other
// half of the same issue: when a day has a stored total but no session rows at
// all, the entry must say sessionCount 0 explicitly instead of leaving clients
// to guess why sessions[] is missing.
func TestWeeklyRecap_FallbackEntryWithoutSessionsCountsAsNoSessions(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-10-26")

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 61, PagesRead: 3},
		},
		schedules: []recapentity.RecapSchedule{},
	}).GetWeeklyRecap(context.Background(), "user-fallback", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	day := recap.DailyBreakdown[0]
	if len(day.Schedules) != 1 {
		t.Fatalf("schedules = %d, want 1", len(day.Schedules))
	}

	group := day.Schedules[0]
	if group.SessionCount != 0 {
		t.Errorf("sessionCount = %d, want 0 explicitly", group.SessionCount)
	}
	if len(group.Sessions) != 0 {
		t.Errorf("sessions = %d, want none", len(group.Sessions))
	}
	if group.Duration.Seconds != 61 {
		t.Errorf("duration = %ds, want the stored 61s", group.Duration.Seconds)
	}
}
