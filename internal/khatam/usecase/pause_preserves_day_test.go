package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/timeutil"
)

// Pausing is a statement about the days ahead, never a rewrite of the day the
// reader already finished. BR-PAUSE-1 keeps reading history intact, and
// BR-PAUSE-9 keeps a past schedule's status as it was. This pins the stronger
// case: the day the reader just completed stays completed through a pause.
func TestPause_DoesNotTouchTodaysCompletedSchedule(t *testing.T) {
	completed := entity.ScheduleStatusCompleted
	plan := activePlan()
	today := timeutil.Today()

	var statusWrites []entity.ScheduleStatus

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.findByIDFn = func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return f.plan, true, nil
		}
	})

	fixture.ktx.updateStatusFn = func(_ context.Context, _ string, status entity.ScheduleStatus) error {
		statusWrites = append(statusWrites, status)
		return nil
	}

	fixture.svc.schedules = &mockScheduleRepo{
		findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{ID: "sch-today", Status: &completed}, true, nil
		},
		findByPlanIDFn: func(context.Context, string) ([]entity.PlanSchedule, error) { return nil, nil },
	}

	if _, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 1),
	}); err != nil {
		t.Fatalf("pause: %v", err)
	}

	if len(statusWrites) != 0 {
		t.Fatalf("pause wrote %d schedule statuses, want 0: %v", len(statusWrites), statusWrites)
	}

	// And the pause starts tomorrow, because today was already read: the reader
	// did not lose a day they had finished.
	created := fixture.ktx.createdPauses[0]

	if !created.StartDate.Equal(today.AddDate(0, 0, 1)) {
		t.Errorf("pause start = %v, want tomorrow", created.StartDate)
	}
}

// The same holds when today is still unread: nothing is rewritten then either.
// The pause simply starts today and silences the rest of it.
func TestPause_DoesNotTouchTodaysUnreadSchedule(t *testing.T) {
	pending := entity.ScheduleStatusToday
	plan := activePlan()
	today := timeutil.Today()

	var statusWrites []entity.ScheduleStatus

	fixture := newPauseFixture(t, plan, func(f *pauseFixture) {
		f.planRepo.findByIDFn = func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return f.plan, true, nil
		}
	})

	fixture.ktx.updateStatusFn = func(_ context.Context, _ string, status entity.ScheduleStatus) error {
		statusWrites = append(statusWrites, status)
		return nil
	}

	fixture.svc.schedules = &mockScheduleRepo{
		findTodayFn: func(context.Context, string, time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{ID: "sch-today", Status: &pending}, true, nil
		},
		findByPlanIDFn: func(context.Context, string) ([]entity.PlanSchedule, error) { return nil, nil },
	}

	if _, err := fixture.svc.Pause(context.Background(), PauseInput{
		PlanID:  "plan-1",
		UserID:  "user-1",
		EndDate: today.AddDate(0, 0, 1),
	}); err != nil {
		t.Fatalf("pause: %v", err)
	}

	if len(statusWrites) != 0 {
		t.Fatalf("pause wrote %d schedule statuses, want 0: %v", len(statusWrites), statusWrites)
	}

	// An unread day still counts: the pause covers it, so it starts today.
	created := fixture.ktx.createdPauses[0]

	if !created.StartDate.Equal(today) {
		t.Errorf("pause start = %v, want today", created.StartDate)
	}

	if got := created.EndDate; !got.Equal(today.AddDate(0, 0, 1)) {
		t.Errorf("pause end = %v, want tomorrow", got)
	}
}
