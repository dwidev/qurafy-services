package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/timeutil"
)

func TestRegenerate_HistoryImmutability(t *testing.T) {
	today := timeutil.Today()
	oldTarget := today.Add(10 * 24 * time.Hour)
	newTarget := today.Add(20 * 24 * time.Hour)

	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today.Add(-5 * 24 * time.Hour), // started 5 days ago
		TargetDate:    oldTarget,
		Status:        entity.PlanStatusActive,
	}

	lastCompletedSchedule := entity.PlanSchedule{
		ID:            "sch-past-5",
		PlanID:        "plan-1",
		DayNumber:     5,
		ScheduledDate: today.Add(-1 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 100},
	}

	existingPastSchedules := []entity.PlanSchedule{
		{ID: "sch-1", DayNumber: 1},
		{ID: "sch-2", DayNumber: 2},
		{ID: "sch-3", DayNumber: 3},
		{ID: "sch-4", DayNumber: 4},
		{ID: "sch-5", DayNumber: 5},
	}

	var deletedFutureDate time.Time
	var createdNewSchedules []entity.PlanSchedule
	var updatedTargetDate time.Time

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
		updateDateFn: func(ctx context.Context, id string, targetDate time.Time) error {
			updatedTargetDate = targetDate
			return nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findLastCompFn: func(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
			return lastCompletedSchedule, true, nil
		},
		deleteFutureFn: func(ctx context.Context, id string, scheduledDate time.Time) error {
			deletedFutureDate = scheduledDate
			return nil
		},
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
			return existingPastSchedules, nil
		},
		createManyFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)

	_, _, err := svc.Regenerate(context.Background(), "plan-1", newTarget)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Rule 1: DeleteFuture only deletes today onward, never past history
	if !deletedFutureDate.Equal(today) {
		t.Errorf("expected DeleteFuture to be called with today %v, got %v", today, deletedFutureDate)
	}

	// Rule 2: Target date updated on plan
	if !updatedTargetDate.Equal(newTarget) {
		t.Errorf("expected plan target date to be updated to %v, got %v", newTarget, updatedTargetDate)
	}

	// Rule 3: New schedules resume from next verse of last completed (2:101)
	if len(createdNewSchedules) == 0 {
		t.Fatal("expected new future schedules to be created")
	}

	firstNew := createdNewSchedules[0]
	if firstNew.StartPosition.Surah != 2 || firstNew.StartPosition.Verse != 101 {
		t.Errorf("expected new schedule to resume from 2:101, got %d:%d", firstNew.StartPosition.Surah, firstNew.StartPosition.Verse)
	}

	// Rule 4: DayNumber continues sequentially from past count (starts at 6)
	if firstNew.DayNumber != 6 {
		t.Errorf("expected first new schedule dayNumber 6, got %d", firstNew.DayNumber)
	}
}

func TestRegenerate_ResumeFromMaxSessionEndPosition(t *testing.T) {
	today := timeutil.Today()
	newTarget := today.Add(20 * 24 * time.Hour)

	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     today.Add(-5 * 24 * time.Hour),
		TargetDate:    today.Add(10 * 24 * time.Hour),
		Status:        entity.PlanStatusActive,
	}

	// Last completed schedule was up to Surah 2 Verse 50
	lastCompletedSchedule := entity.PlanSchedule{
		ID:            "sch-past-5",
		PlanID:        "plan-1",
		DayNumber:     5,
		ScheduledDate: today.Add(-1 * 24 * time.Hour),
		StartPosition: entity.ReadingPosition{Surah: 2, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	// But user logged a reading session today up to Surah 2 Verse 80
	dur := 300
	session := entity.ReadingSession{
		ID:              "ses-today-1",
		ScheduleID:      "sch-today",
		StartPosition:   entity.ReadingPosition{Surah: 2, Verse: 51},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 80},
		DurationSeconds: &dur,
	}

	var createdNewSchedules []entity.PlanSchedule

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
		updateDateFn: func(ctx context.Context, id string, targetDate time.Time) error {
			return nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		findLastCompFn: func(ctx context.Context, planID string) (entity.PlanSchedule, bool, error) {
			return lastCompletedSchedule, true, nil
		},
		deleteFutureFn: func(ctx context.Context, id string, scheduledDate time.Time) error {
			return nil
		},
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
			return []entity.PlanSchedule{lastCompletedSchedule}, nil
		},
		createManyFn: func(ctx context.Context, schedules []entity.PlanSchedule) error {
			createdNewSchedules = schedules
			return nil
		},
	}

	sessionRepo := &mockSessionRepo{
		findByPlanIDFn: func(ctx context.Context, planID string) ([]entity.ReadingSession, error) {
			return []entity.ReadingSession{session}, nil
		},
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, nil, nil)

	_, _, err := svc.Regenerate(context.Background(), "plan-1", newTarget)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(createdNewSchedules) == 0 {
		t.Fatal("expected new schedules to be created")
	}

	// Sesi bacaan terakhir di 2:80 -> new schedule harus resume dari 2:81 (MAX end_position)
	firstNew := createdNewSchedules[0]
	if firstNew.StartPosition.Surah != 2 || firstNew.StartPosition.Verse != 81 {
		t.Errorf("expected schedule to resume from MAX session position 2:81, got %d:%d", firstNew.StartPosition.Surah, firstNew.StartPosition.Verse)
	}
}
