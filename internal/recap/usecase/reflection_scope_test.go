package usecase_test

import (
	"context"
	"testing"

	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

// TestWeeklyRecap_ReflectionBelongsToPersonalScheduleOnly locks where a
// reflection is reported.
//
// A reflection is stored on plan_schedules (see FindKhatamSchedulesForRecap, which
// joins schedule_reflections on schedule_id), so it belongs to the PERSONAL
// schedule. It must never be lifted to the day: on a day a reader both followed
// their plan and read a group share, a day-level reflection would sit next to the
// group entry and read as if the group reading had been reflected on too.
func TestWeeklyRecap_ReflectionBelongsToPersonalScheduleOnly(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")
	iv := "test-iv"

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: "personal", DurationSeconds: 600, PagesRead: 4},
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 300, PagesRead: 2},
		},
		schedules: []recapentity.RecapSchedule{{
			Date: monday, PlanName: "Khatam Ramadhan", DayNumber: 1, TotalDays: 30,
			Reflection: &recapentity.ReflectionPayload{
				FeelingEmoji:     "🤲",
				EncryptedContent: "ciphertext-base64",
				EncryptionIv:     &iv,
			},
		}},
	}).GetWeeklyRecap(context.Background(), "user-reflection", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entries := recap.DailyBreakdown[0].Schedules
	if len(entries) != 2 {
		t.Fatalf("schedules = %d, want 2 (personal + group)", len(entries))
	}

	var personal, group *recapentity.RecapScheduleEntry
	for i := range entries {
		switch entries[i].Scope {
		case recapentity.RecapSessionScopePersonal:
			personal = &entries[i]
		case recapentity.RecapSessionScopeGroup:
			group = &entries[i]
		}
	}
	if personal == nil || group == nil {
		t.Fatalf("expected one personal and one group entry, got %+v", entries)
	}

	if personal.Reflection == nil {
		t.Fatal("personal schedule lost the reflection")
	}
	if personal.Reflection.EncryptedContent != "ciphertext-base64" {
		t.Errorf("reflection ciphertext = %q", personal.Reflection.EncryptedContent)
	}
	if personal.Reflection.FeelingEmoji != "🤲" {
		t.Errorf("reflection feelingEmoji = %q", personal.Reflection.FeelingEmoji)
	}

	// The whole point: the group share carries no reflection.
	if group.Reflection != nil {
		t.Errorf("group schedule must not carry a reflection, got %+v", group.Reflection)
	}
}

// TestWeeklyRecap_GroupOnlyDayHasNoReflection covers the case that proves the
// rule: a day read only in a group has no plan_schedules row, so there is no
// reflection to report anywhere — and no fallback should invent one.
func TestWeeklyRecap_GroupOnlyDayHasNoReflection(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: 300, PagesRead: 2},
		},
		schedules: []recapentity.RecapSchedule{{
			Date: monday, PlanName: "Khatam Ramadhan", DayNumber: 1, TotalDays: 30,
			// A group-only day is normally reported without a schedule row at all;
			// even when one arrives, it must not carry a reflection.
		}},
	}).GetWeeklyRecap(context.Background(), "user-group-only-refl", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, entry := range recap.DailyBreakdown[0].Schedules {
		if entry.Reflection != nil {
			t.Errorf("scope %q carried a reflection on a group-only day: %+v",
				entry.Scope, entry.Reflection)
		}
	}
}

// TestWeeklyRecap_ReflectionSurvivesFallbackSchedule guards the ordering inside
// buildDaySchedules: the reflection is attached after the fallback entries are
// built, so a day whose totals exist without session rows still exposes it.
func TestWeeklyRecap_ReflectionSurvivesFallbackSchedule(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")
	iv := "iv"

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: "personal", DurationSeconds: 600, PagesRead: 4},
		},
		schedules: []recapentity.RecapSchedule{{
			Date: monday, PlanName: "Khatam Ramadhan", DayNumber: 1, TotalDays: 30,
			Reflection: &recapentity.ReflectionPayload{
				FeelingEmoji:     "🤲",
				EncryptedContent: "ct",
				EncryptionIv:     &iv,
			},
		}},
	}).GetWeeklyRecap(context.Background(), "user-fallback-refl", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	entries := recap.DailyBreakdown[0].Schedules
	if len(entries) != 1 {
		t.Fatalf("schedules = %d, want 1 built from stored totals", len(entries))
	}
	if entries[0].Reflection == nil || entries[0].Reflection.EncryptedContent != "ct" {
		t.Fatalf("fallback personal entry lost the reflection: %+v", entries[0].Reflection)
	}
}
