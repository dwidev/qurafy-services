package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/timeutil"
)

// This file exercises the full pause → resume lifecycle across every resume
// timing, using resumePlan's injectable `today` so the "days pass" scenarios run
// deterministically instead of waiting on the wall clock. Each case drives the
// pause state directly (as the database would after a Pause) and then resumes on
// the chosen day, asserting the pause history that survives and the shift.

// resumeCase is one timing of "pause started on startDate, resume happens on
// resumeDay" and the expected outcome.
type resumeCase struct {
	name            string
	startDate       time.Time
	pausedUntil     time.Time
	resumeDay       time.Time // relative offset added to startDate
	chain           []entity.PlanPause
	wantErr         string // empty means no error
	wantShiftDays   int
	wantTruncatedID string // "" means no truncation expected
	wantSurviveIDs  []string
}

// base returns the common "today" the scenarios are written around.
func base() time.Time {
	return timeutil.DateOnly(time.Now())
}

// runResumeCase wires a fixture for a single (possibly chained) running pause and
// drives resumePlan on the given resume day.
func runResumeCase(t *testing.T, c resumeCase) {
	t.Helper()

	plan := activePlan()
	plan.TargetDate = c.startDate.AddDate(0, 0, 25)
	plan.IsPaused = true
	plan.PausedUntil = &c.pausedUntil

	chain := c.chain
	if len(chain) == 0 {
		chain = []entity.PlanPause{
			{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: c.startDate, EndDate: c.pausedUntil},
		}
	}

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.ktx.createdPauses = chain
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return chain[len(chain)-1], true, nil
		}
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return f.livePauses(), nil
		}
	})

	result, err := fixture.svc.resumePlan(context.Background(), plan, c.resumeDay)
	if c.wantErr != "" {
		if err == nil {
			t.Fatalf("expected error %q, got nil", c.wantErr)
		}
		if got := appErrCode(t, err); got != c.wantErr {
			t.Fatalf("expected error code %q, got %q", c.wantErr, got)
		}
		return
	}
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Shift.ShiftDays != c.wantShiftDays {
		t.Errorf("shift days: got %d, want %d", result.Shift.ShiftDays, c.wantShiftDays)
	}

	// Which row was truncated (if any).
	if c.wantTruncatedID == "" {
		if len(fixture.ktx.updatedPauses) != 0 {
			t.Errorf("expected no truncation, got %v", fixture.ktx.updatedPauses)
		}
	} else {
		if len(fixture.ktx.updatedPauses) != 1 {
			t.Fatalf("expected exactly one truncation, got %v", fixture.ktx.updatedPauses)
		}
		if fixture.ktx.updatedPauses[0].PauseID != c.wantTruncatedID {
			t.Errorf("truncated %s, want %s", fixture.ktx.updatedPauses[0].PauseID, c.wantTruncatedID)
		}
	}

	// Which rows survive.
	live := fixture.livePauses()
	if len(live) != len(c.wantSurviveIDs) {
		t.Fatalf("surviving rows: got %v, want %v", ids(live), c.wantSurviveIDs)
	}
	for i, id := range c.wantSurviveIDs {
		if live[i].ID != id {
			t.Errorf("surviving row %d: got %s, want %s", i, live[i].ID, id)
		}
	}
}

func ids(rows []entity.PlanPause) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

// TestResumeLifecycle_ResumeTimings sweeps the boundary conditions of when a
// resume happens relative to the pause start.
func TestResumeLifecycle_ResumeTimings(t *testing.T) {
	today := base()

	cases := []resumeCase{
		{
			name:          "resume same day as start cancels",
			startDate:     today,
			pausedUntil:   today.AddDate(0, 0, 5),
			resumeDay:     today,
			wantShiftDays: 0,
		},
		{
			name:            "resume next day shifts one day",
			startDate:       today,
			pausedUntil:     today.AddDate(0, 0, 5),
			resumeDay:       today.AddDate(0, 0, 1),
			wantShiftDays:   1,
			wantTruncatedID: "pause-1",
			wantSurviveIDs:  []string{"pause-1"},
		},
		{
			name:            "resume two days later shifts two days",
			startDate:       today,
			pausedUntil:     today.AddDate(0, 0, 5),
			resumeDay:       today.AddDate(0, 0, 2),
			wantShiftDays:   2,
			wantTruncatedID: "pause-1",
			wantSurviveIDs:  []string{"pause-1"},
		},
		{
			name:        "resume after end date clamps to end date",
			startDate:   today,
			pausedUntil: today.AddDate(0, 0, 2),
			resumeDay:   today.AddDate(0, 0, 10),
			// Pause covers [today, today+2] = 3 days; the late resume still shifts
			// only those 3 days, not the extra idle days after the pause ended.
			wantShiftDays:   3,
			wantTruncatedID: "pause-1",
			wantSurviveIDs:  []string{"pause-1"},
		},
		{
			name:        "resume before start is rejected",
			startDate:   today.AddDate(0, 0, 3),
			pausedUntil: today.AddDate(0, 0, 8),
			resumeDay:   today,
			wantErr:     "PAUSE_NOT_STARTED",
		},
		{
			name:          "pause starting tomorrow resumed today cancels",
			startDate:     today.AddDate(0, 0, 1),
			pausedUntil:   today.AddDate(0, 0, 4),
			resumeDay:     today,
			wantShiftDays: 0,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			runResumeCase(t, c)
		})
	}
}

// TestResumeLifecycle_ExtendedPauseSweepsTail covers the "pause then extend"
// shape for both same-day and next-day resumes.
func TestResumeLifecycle_ExtendedPause(t *testing.T) {
	today := base()

	t.Run("same-day resume sweeps every segment", func(t *testing.T) {
		chain := []entity.PlanPause{
			{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: today.AddDate(0, 0, 1)},
			{ID: "pause-2", PlanID: "plan-1", Sequence: 2, StartDate: today.AddDate(0, 0, 2), EndDate: today.AddDate(0, 0, 4)},
		}
		runResumeCase(t, resumeCase{
			name:          "same-day cancel",
			startDate:     today,
			pausedUntil:   today.AddDate(0, 0, 4),
			resumeDay:     today,
			chain:         chain,
			wantShiftDays: 0,
		})
	})

	t.Run("next-day resume truncates earliest segment", func(t *testing.T) {
		chain := []entity.PlanPause{
			{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: today.AddDate(0, 0, 1)},
			{ID: "pause-2", PlanID: "plan-1", Sequence: 2, StartDate: today.AddDate(0, 0, 2), EndDate: today.AddDate(0, 0, 4)},
		}
		runResumeCase(t, resumeCase{
			name:            "next-day truncate",
			startDate:       today,
			pausedUntil:     today.AddDate(0, 0, 4),
			resumeDay:       today.AddDate(0, 0, 1),
			chain:           chain,
			wantShiftDays:   1,
			wantTruncatedID: "pause-1",
			wantSurviveIDs:  []string{"pause-1"},
		})
	})
}

// TestResumeLifecycle_PauseResumePauseResume drives repeated cycles through the
// real Pause/Resume entry points, ensuring each pause after a resume starts fresh
// and each resume leaves no zero-shift residue behind.
func TestResumeLifecycle_PauseResumeRepeated(t *testing.T) {
	today := base()

	plan := activePlan()
	plan.TargetDate = today.AddDate(0, 0, 25)

	fixture := newPauseFixture(t, plan, nil)

	// Cycle 1: pause (2 days) then resume next day.
	_, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 2),
	})
	if err != nil {
		t.Fatalf("cycle 1 pause: %v", err)
	}

	// resumePlan runs the resume on "tomorrow" directly (wall clock is fixed at
	// today inside Pause, but resumePlan's today is injectable).
	_, err = fixture.svc.resumePlan(context.Background(), plan, today.AddDate(0, 0, 1))
	if err != nil {
		t.Fatalf("cycle 1 resume: %v", err)
	}

	// The plan must be unpaused and have exactly one historical (shifted) pause.
	if fixture.livePauses() == nil {
		t.Fatal("expected one historical pause after cycle 1 resume")
	}
	if len(fixture.livePauses()) != 1 {
		t.Fatalf("cycle 1: expected 1 pause row, got %d", len(fixture.livePauses()))
	}

	// Cycle 2: pause again (fresh pause, not chained onto history).
	plan2 := activePlan()
	plan2.TargetDate = today.AddDate(0, 0, 25)
	plan2.IsPaused = false

	fixture2 := newPauseFixture(t, plan2, func(f *pauseFixture) {
		// Reuse the surviving pause from cycle 1 as history (shift_days > 0).
		f.ktx.createdPauses = fixture.livePauses()
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return f.livePauses(), nil
		}
	})

	_, err = fixture2.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 3),
	})
	if err != nil {
		t.Fatalf("cycle 2 pause: %v", err)
	}

	// A fresh pause must not chain onto the historical (shifted) row: it starts
	// today, creating a new zero-shift row, not extending history.
	live := fixture2.livePauses()
	if len(live) != 2 {
		t.Fatalf("cycle 2: expected 2 rows (history + new), got %d", len(live))
	}
	var fresh *entity.PlanPause
	for i := range live {
		if live[i].ShiftDays == 0 {
			fresh = &live[i]
		}
	}
	if fresh == nil {
		t.Fatal("cycle 2: expected a fresh zero-shift pause row")
	}
	if !timeutil.EqualDate(fresh.StartDate, today) {
		t.Errorf("cycle 2: fresh pause should start today, got %v", fresh.StartDate)
	}
}

// TestResumeLifecycle_LazyResumePastEnd covers ResumeIfExpired for a plan whose
// pause end date has already passed: it must resume (shift by the full span) on
// the next read, and skip while still paused.
func TestResumeLifecycle_LazyResume(t *testing.T) {
	today := base()

	plan := activePlan()
	plan.TargetDate = today.AddDate(0, 0, 25)

	// Still-paused plan whose end date is in the future: no resume.
	future := today.AddDate(0, 0, 3)
	plan.IsPaused = true
	plan.PausedUntil = &future

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today, EndDate: future}, true, nil
		}
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return f.livePauses(), nil
		}
	})

	_, resumed, err := fixture.svc.ResumeIfExpired(context.Background(), plan)
	if err != nil {
		t.Fatalf("ResumeIfExpired (still paused): %v", err)
	}
	if resumed {
		t.Fatal("expected no resume while still paused")
	}

	// Now the end date has passed (relative to real now), so the lazy resume fires.
	expired := today.AddDate(0, 0, -1)
	plan.PausedUntil = &expired

	fixture2 := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.latestPauseFn = func(context.Context, string) (entity.PlanPause, bool, error) {
			return entity.PlanPause{ID: "pause-1", PlanID: "plan-1", Sequence: 1, StartDate: today.AddDate(0, 0, -3), EndDate: expired}, true, nil
		}
		f.planRepo.pausesFn = func(context.Context, string) ([]entity.PlanPause, error) {
			return f.livePauses(), nil
		}
	})

	_, resumed, err = fixture2.svc.ResumeIfExpired(context.Background(), plan)
	if err != nil {
		t.Fatalf("ResumeIfExpired (expired): %v", err)
	}
	if !resumed {
		t.Fatal("expected a lazy resume once the end date passed")
	}
}
