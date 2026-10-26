package adapter

import (
	"context"
	"testing"
	"time"

	khatamentity "qurafy-services/internal/khatam/entity"
	quranentity "qurafy-services/internal/quran/entity"
)

// sessionsFakeRepo serves session rows so the adapter's row-to-entity mapping
// for the per-day session list is exercised without a database.
type sessionsFakeRepo struct {
	fakeScheduleRepo
	sessions []khatamentity.RecapSessionRow
}

func (f sessionsFakeRepo) FindSessionsForRecap(context.Context, string, time.Time, time.Time) ([]khatamentity.RecapSessionRow, error) {
	return f.sessions, nil
}

// TestFindSchedulesForRecap_KeepsScopeAndSessionIDPerRow guards the contract the
// app relies on to list a day's sessions separately: each session must carry its
// own scope ("personal" vs "group") and a stable id. If the adapter drops either
// one, the client can no longer tell a group session from a personal one.
func TestFindSchedulesForRecap_KeepsScopeAndSessionIDPerRow(t *testing.T) {
	day := time.Date(2026, time.September, 21, 0, 0, 0, 0, time.UTC)
	pos := khatamentity.ReadingPosition{Page: 1, Surah: 1, Verse: 1, Juz: 1}

	personalSeconds := 600
	groupSeconds := 300
	startedPersonal := day.Add(9 * time.Hour)
	startedGroup := day.Add(18 * time.Hour)

	source := NewRecapScheduleSource(
		sessionsFakeRepo{
			fakeScheduleRepo: fakeScheduleRepo{schedules: []khatamentity.RecapScheduleRow{
				{
					ScheduleID:    "11111111-1111-1111-1111-111111111111",
					PlanName:      "Khatam Bareng",
					DayNumber:     1,
					ScheduledDate: day,
					StartPosition: pos,
				},
			}},
			sessions: []khatamentity.RecapSessionRow{
				{
					SessionID: "sess-personal", Scope: "personal", ScheduledDate: day,
					StartPosition: pos, StartedAt: startedPersonal, DurationSeconds: &personalSeconds,
				},
				{
					SessionID: "sess-group", Scope: "group", ScheduledDate: day,
					StartPosition: pos, StartedAt: startedGroup, DurationSeconds: &groupSeconds,
				},
			},
		},
		fakeSurahLookup{surah: quranentity.Surah{ID: 1, NameSimple: "Al-Fatihah"}},
	)

	rows, err := source.FindSchedulesForRecap(context.Background(), "user-1", day, day)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("schedules = %d, want 1", len(rows))
	}

	sessions := rows[0].Sessions
	if len(sessions) != 2 {
		t.Fatalf("sessions = %d, want 2 (personal and group kept apart)", len(sessions))
	}

	// The query orders by started_at, so personal (09:00) comes first.
	if sessions[0].Scope != "personal" || sessions[0].SessionID != "sess-personal" {
		t.Errorf("sessions[0] = (%q, %q), want (personal, sess-personal)",
			sessions[0].Scope, sessions[0].SessionID)
	}
	if sessions[1].Scope != "group" || sessions[1].SessionID != "sess-group" {
		t.Errorf("sessions[1] = (%q, %q), want (group, sess-group)",
			sessions[1].Scope, sessions[1].SessionID)
	}

	// Each keeps its own duration; neither is the merged total.
	if sessions[0].Duration == nil || sessions[0].Duration.Seconds != personalSeconds {
		t.Errorf("personal duration = %+v, want %ds", sessions[0].Duration, personalSeconds)
	}
	if sessions[1].Duration == nil || sessions[1].Duration.Seconds != groupSeconds {
		t.Errorf("group duration = %+v, want %ds", sessions[1].Duration, groupSeconds)
	}
}
