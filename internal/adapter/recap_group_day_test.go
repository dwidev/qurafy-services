package adapter

import (
	"context"
	"testing"
	"time"

	khatamentity "qurafy-services/internal/khatam/entity"
)

// TestFindSchedulesForRecap_GroupOnlyDayKeepsItsSessions reproduces the reported
// bug: a day read only through a group relay came back with sessionCount 0 even
// though the session row existed.
//
// FindSchedulesForRecap reads plan_schedules, and a relay share never writes one.
// Sessions were therefore only ever attached to a plan row that happened to exist
// on the same date — a group-only day had no carrier at all and its sessions were
// dropped, while the day's totals still counted them.
func TestFindSchedulesForRecap_GroupOnlyDayKeepsItsSessions(t *testing.T) {
	monday := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	startedAt := time.Date(2026, 10, 26, 4, 45, 8, 0, time.UTC)
	seconds := 62

	repo := fakeScheduleRepo{
		// No plan schedule at all: the reader only joined a group.
		schedules: nil,
		sessions: []khatamentity.RecapSessionRow{{
			SessionID:         "1aa94477-5d44-423f-90f8-26e0c160ae59",
			Scope:             "group",
			ScheduledDate:     monday,
			GroupName:         "Khatam Bersama",
			ScheduleDayNumber: 1,
			StartedAt:         startedAt,
			DurationSeconds:   &seconds,
			ScheduleID:        "relay-slot-1",
		}},
	}

	got, err := NewRecapScheduleSource(repo).
		FindSchedulesForRecap(context.Background(), "user-group-only", monday, monday.AddDate(0, 0, 6))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("schedules = %d, want 1 carrier for the group-only day", len(got))
	}

	carrier := got[0]
	if !carrier.Date.Equal(monday) {
		t.Errorf("carrier date = %s, want %s", carrier.Date, monday.Format("2006-01-02"))
	}
	if len(carrier.Sessions) != 1 {
		t.Fatalf("carrier sessions = %d, want the group session carried through", len(carrier.Sessions))
	}
	if carrier.Sessions[0].SessionID != "1aa94477-5d44-423f-90f8-26e0c160ae59" {
		t.Errorf("carried the wrong session: %+v", carrier.Sessions[0])
	}

	// The carrier must not invent plan identity for a relay share.
	if carrier.PlanName != "" || carrier.TotalDays != 0 {
		t.Errorf("carrier invented plan identity: planName=%q totalDays=%d",
			carrier.PlanName, carrier.TotalDays)
	}
}

// TestFindSchedulesForRecap_PlanDayKeepsSessions guards the other direction: a
// day that DOES have a plan row must not receive a second carrier, or the recap
// would report the same reading twice.
func TestFindSchedulesForRecap_PlanDayKeepsSessions(t *testing.T) {
	monday := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC)
	seconds := 600

	repo := fakeScheduleRepo{
		schedules: []khatamentity.RecapScheduleRow{{
			ScheduledDate: monday,
			DayNumber:     1,
			PlanTotalDays: 30,
			PlanName:      "Khatam Ramadhan",
		}},
		sessions: []khatamentity.RecapSessionRow{{
			SessionID:       "personal-1",
			Scope:           "personal",
			ScheduledDate:   monday,
			StartedAt:       monday.Add(5 * time.Hour),
			DurationSeconds: &seconds,
		}},
	}

	got, err := NewRecapScheduleSource(repo).
		FindSchedulesForRecap(context.Background(), "user-plan-day", monday, monday.AddDate(0, 0, 6))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("schedules = %d, want exactly 1 (no duplicate carrier)", len(got))
	}
	if len(got[0].Sessions) != 1 {
		t.Errorf("plan day sessions = %d, want 1", len(got[0].Sessions))
	}
}
