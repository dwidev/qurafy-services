package adapter

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	khatamentity "qurafy-services/internal/khatam/entity"
)

// countingScheduleRepo counts calls so a per-surah or per-session lookup is
// caught as a regression instead of quietly costing one query each.
type countingScheduleRepo struct {
	fakeScheduleRepo
	schedulesCalls atomic.Int32
	sessionsCalls  atomic.Int32
}

func (c *countingScheduleRepo) FindSchedulesForRecap(ctx context.Context, userID string, start, end time.Time) ([]khatamentity.RecapScheduleRow, error) {
	c.schedulesCalls.Add(1)

	return c.fakeScheduleRepo.FindSchedulesForRecap(ctx, userID, start, end)
}

func (c *countingScheduleRepo) FindSessionsForRecap(ctx context.Context, userID string, start, end time.Time) ([]khatamentity.RecapSessionRow, error) {
	c.sessionsCalls.Add(1)

	return c.fakeScheduleRepo.FindSessionsForRecap(ctx, userID, start, end)
}

// TestFindSchedulesForRecap_IssuesConstantNumberOfQueries is the N+1 guard for
// the weekly recap.
//
// Building a week used to resolve every surah through the quran repository,
// which has no cache, so a day with several distinct surahs cost one extra query
// each. Names now come from the static mushaf table, so the adapter must perform
// exactly TWO reads no matter how much data the week holds: one for the
// schedules and one for the sessions.
func TestFindSchedulesForRecap_IssuesConstantNumberOfQueries(t *testing.T) {
	day := time.Date(2026, time.September, 21, 0, 0, 0, 0, time.UTC)
	pos := khatamentity.ReadingPosition{Page: 1, Surah: 1, Verse: 1, Juz: 1}

	// A dense week: 7 schedule rows across 7 distinct surahs, plus 14 sessions
	// (two per day, mixed scopes) — the worst case for a per-row lookup.
	var schedules []khatamentity.RecapScheduleRow
	var sessions []khatamentity.RecapSessionRow

	seconds := 300
	for i := range 7 {
		date := day.AddDate(0, 0, i)
		surah := i + 1

		schedules = append(schedules, khatamentity.RecapScheduleRow{
			ScheduleID:    "sched-" + date.Format("20060102"),
			PlanName:      "Khatam Ramadhan",
			DayNumber:     i + 1,
			ScheduledDate: date,
			StartPosition: khatamentity.ReadingPosition{Page: i + 1, Surah: surah, Verse: 1, Juz: 1},
		})

		// Personal session, then a group share on the same day.
		sessions = append(sessions,
			khatamentity.RecapSessionRow{
				SessionID: "p-" + date.Format("20060102"),
				Scope:     "personal", ScheduledDate: date, ScheduleID: "sched-" + date.Format("20060102"),
				StartPosition: pos, StartedAt: date.Add(9 * time.Hour), DurationSeconds: &seconds,
			},
			khatamentity.RecapSessionRow{
				SessionID: "g-" + date.Format("20060102"),
				Scope:     "group", ScheduledDate: date, ScheduleID: "relay-" + date.Format("20060102"),
				GroupName: "Khatam Bareng", ScheduleDayNumber: i + 1,
				StartPosition: pos, StartedAt: date.Add(20 * time.Hour), DurationSeconds: &seconds,
			},
		)
	}

	repo := &countingScheduleRepo{
		fakeScheduleRepo: fakeScheduleRepo{schedules: schedules},
	}
	repo.fakeScheduleRepo.sessions = sessions

	source := NewRecapScheduleSource(repo)

	rows, err := source.FindSchedulesForRecap(context.Background(), "user-1", day, day.AddDate(0, 0, 6))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(rows) != 7 {
		t.Fatalf("schedules = %d, want 7", len(rows))
	}

	// Exactly one read per source, independent of rows and distinct surahs.
	if got := repo.schedulesCalls.Load(); got != 1 {
		t.Errorf("schedule queries = %d, want exactly 1", got)
	}
	if got := repo.sessionsCalls.Load(); got != 1 {
		t.Errorf("session queries = %d, want exactly 1", got)
	}

	// And the surah names still resolved without any repository call, proving
	// the static table is what answers them.
	for _, row := range rows {
		if len(row.Sessions) == 0 {
			t.Fatalf("schedule day %d lost its sessions", row.DayNumber)
		}
		for _, session := range row.Sessions {
			if session.StartPosition == nil || session.StartPosition.SurahNameID == "" {
				t.Errorf("session %s has no surah name; names must come from pkg/quran",
					session.SessionID)
			}
		}
	}
}
