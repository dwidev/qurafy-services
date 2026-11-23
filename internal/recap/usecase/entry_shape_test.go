package usecase_test

import (
	"context"
	"testing"
	"time"

	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

// TestWeeklyRecap_TwoRelaysFoldIntoOneGroupEntry pins the reporting rule: a day
// reports at most two entries, one personal and one group, however many relay
// slots the reader held. Two sessions on the first relay plus one on the second
// arrive as a single group entry holding three sessions, in order.
func TestWeeklyRecap_TwoRelaysFoldIntoOneGroupEntry(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-10-26")

	ownStartSurah, ownStartAyah := 2, 1
	ownEndSurah, ownEndAyah := 2, 5
	pickStartSurah, pickStartAyah := 3, 10
	pickEndSurah, pickEndAyah := 3, 20

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 600, PagesRead: 4},
		},
		schedules: []recapentity.RecapSchedule{{
			Date: monday, PlanName: "Khatam Ramadhan", DayNumber: 1, TotalDays: 30,
			Sessions: []recapentity.RecapSession{
				// Relay 1, two sessions.
				{SessionID: "own-a", Scope: recapentity.RecapSessionScopeGroup,
					ScheduleID: "relay-own", GroupName: "Khatam Bareng",
					ScheduleDayNumber: 3, Seconds: 200, Duration: durPtr(200),
					SlotStartSurah: &ownStartSurah, SlotStartAyah: &ownStartAyah,
					SlotEndSurah: &ownEndSurah, SlotEndAyah: &ownEndAyah},
				{SessionID: "own-b", Scope: recapentity.RecapSessionScopeGroup,
					ScheduleID: "relay-own", GroupName: "Khatam Bareng",
					ScheduleDayNumber: 3, Seconds: 100, Duration: durPtr(100),
					SlotStartSurah: &ownStartSurah, SlotStartAyah: &ownStartAyah,
					SlotEndSurah: &ownEndSurah, SlotEndAyah: &ownEndAyah},
				// Relay 2, one session.
				{SessionID: "taken-c", Scope: recapentity.RecapSessionScopeGroup,
					ScheduleID: "relay-taken", GroupName: "Khatam Bareng",
					ScheduleDayNumber: 3, Seconds: 300, Duration: durPtr(300),
					SlotStartSurah: &pickStartSurah, SlotStartAyah: &pickStartAyah,
					SlotEndSurah: &pickEndSurah, SlotEndAyah: &pickEndAyah},
			},
		}},
	}).GetWeeklyRecap(context.Background(), "user-two-relays", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The plan row yields a personal entry; the two relays share the group one.
	entries := recap.DailyBreakdown[0].Schedules
	if len(entries) != 2 {
		t.Fatalf("schedules = %d, want 2 (one personal, one group)", len(entries))
	}

	group := entries[1]
	if group.Scope != recapentity.RecapSessionScopeGroup {
		t.Fatalf("entries[1].scope = %q, want group", group.Scope)
	}

	if group.SessionCount != 3 || len(group.Sessions) != 3 {
		t.Fatalf("group sessionCount = %d / sessions = %d, want 3 and 3",
			group.SessionCount, len(group.Sessions))
	}

	// Sessions keep their own order: relay 1 first, then relay 2.
	want := []string{"own-a", "own-b", "taken-c"}
	for i, session := range group.Sessions {
		if session.SessionID != want[i] {
			t.Errorf("sessions[%d] = %q, want %q", i, session.SessionID, want[i])
		}
	}

	// Seconds are summed across both relays: 200 + 100 + 300.
	if group.Duration.Seconds != 600 {
		t.Errorf("group duration = %ds, want 600s", group.Duration.Seconds)
	}

	// One entry for the whole day, so the pages belong to it and nowhere else.
	if group.PagesRead != 4 {
		t.Errorf("group pagesRead = %d, want 4", group.PagesRead)
	}

	// The entry is labelled by the FIRST relay of the day.
	if group.StartPosition == nil || group.StartPosition.Surah != 2 {
		t.Errorf("group start = %+v, want the first relay's range (surah 2)", group.StartPosition)
	}
}

// TestWeeklyRecap_EveryEntryWithPositionNamesItsSurah is the invariant behind
// the shared entry shape: a client must be able to label any schedule without
// branching on scope. Whenever an entry carries a position it also names the
// surah, so the group entry can never silently drift back to empty names.
func TestWeeklyRecap_EveryEntryWithPositionNamesItsSurah(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-10-26")
	groupStart := monday.Add(20 * time.Hour)

	surahStart, ayahStart := 2, 1
	surahEnd, ayahEnd := 2, 5

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: "personal", DurationSeconds: 600, PagesRead: 4},
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 300, PagesRead: 2},
		},
		schedules: []recapentity.RecapSchedule{{
			Date: monday, PlanName: "Khatam Ramadhan", DayNumber: 1, TotalDays: 30,
			StartPosition: &recapentity.RecapPosition{
				Surah: 2, Verse: 1,
				SurahNameID: "Al-Baqarah", SurahNameArabic: "البقرة",
			},
			Sessions: []recapentity.RecapSession{
				{SessionID: "p1", Scope: recapentity.RecapSessionScopePersonal,
					ScheduleID: "plan-day-1", Seconds: 600, Duration: durPtr(600)},
				{SessionID: "g1", Scope: recapentity.RecapSessionScopeGroup,
					ScheduleID: "relay-slot-1", GroupName: "Khatam Bareng",
					ScheduleDayNumber: 3, StartedAt: &groupStart,
					Seconds: 300, Duration: durPtr(300),
					SlotStartSurah: &surahStart, SlotStartAyah: &ayahStart,
					SlotEndSurah: &surahEnd, SlotEndAyah: &ayahEnd},
			},
		}},
	}).GetWeeklyRecap(context.Background(), "user-shape", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	seen := map[string]bool{}
	for _, day := range recap.DailyBreakdown {
		for _, entry := range day.Schedules {
			seen[entry.Scope] = true

			if entry.PlanName == "" {
				t.Errorf("%s entry on %s has no planName", entry.Scope, day.Date)
			}

			if entry.StartPosition == nil {
				continue
			}

			if entry.StartPosition.SurahNameID == "" || entry.StartPosition.SurahNameArabic == "" {
				t.Errorf("%s entry on %s has a position but no surah names: %+v",
					entry.Scope, day.Date, entry.StartPosition)
			}
		}
	}

	for _, scope := range []string{
		recapentity.RecapSessionScopePersonal,
		recapentity.RecapSessionScopeGroup,
	} {
		if !seen[scope] {
			t.Errorf("no %s entry produced, the invariant went unchecked for that scope", scope)
		}
	}
}

// TestWeeklyRecap_GroupEntryWithoutSlotLeavesSurahEmpty pins the other half of
// the invariant: a relay slot with no verse range has no surah to name, so the
// entry stays label-free instead of borrowing the personal plan's surah.
func TestWeeklyRecap_GroupEntryWithoutSlotLeavesSurahEmpty(t *testing.T) {
	monday, _ := timeutil.ParseDate("2026-10-26")

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 300, PagesRead: 2},
		},
		schedules: []recapentity.RecapSchedule{},
	}).GetWeeklyRecap(context.Background(), "user-noslot", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entries := recap.DailyBreakdown[0].Schedules
	if len(entries) != 1 {
		t.Fatalf("schedules = %d, want 1 (group fallback)", len(entries))
	}

	if entries[0].StartPosition != nil || entries[0].EndPosition != nil {
		t.Errorf("fallback entry invented a position: %+v", entries[0])
	}
	if entries[0].PlanName != "" {
		t.Errorf("fallback entry invented a plan name: %q", entries[0].PlanName)
	}
}
