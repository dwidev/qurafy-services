package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/database"
)

type fakeMilestoneRecorder struct {
	sessionCalled    bool
	completionCalled bool
}

func (f *fakeMilestoneRecorder) Prepare(context.Context, database.Tx, string) error {
	return nil
}

func (f *fakeMilestoneRecorder) EvaluateSession(context.Context, database.Tx, entity.MilestoneSessionEvent) (entity.MilestoneOverlay, error) {
	f.sessionCalled = true
	return entity.MilestoneOverlay{NewlyUnlocked: []string{"streak_10"}, LongestStreakDays: 10}, nil
}

func (f *fakeMilestoneRecorder) EvaluateCompletion(context.Context, database.Tx, entity.MilestoneCompletionEvent) (entity.MilestoneOverlay, error) {
	f.completionCalled = true
	return entity.MilestoneOverlay{NewlyUnlocked: []string{"juz_1"}, JuzCompleted: 1, SchedulesCompleted: 1}, nil
}

func (f *fakeMilestoneRecorder) Progress(context.Context, string) (entity.MilestoneOverlay, error) {
	return entity.MilestoneOverlay{NewlyUnlocked: []string{}}, nil
}

func TestCreateSessionAttachesMilestoneOverlay(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 50},
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: "plan-1", UserID: "user-1"}, true, nil
		},
	}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(context.Context, string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
	}

	mockKtx := &mockKhatamTx{
		createSessionFn: func(_ context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, &mockTxBeginner{}, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return mockKtx }

	recorder := &fakeMilestoneRecorder{}
	svc.WithMilestoneRecorder(recorder)

	startedAt := time.Now().Add(-10 * time.Minute)
	endedAt := time.Now()
	duration := 600

	result, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		StartPosition:   entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:     &entity.ReadingPosition{Surah: 2, Verse: 20},
		StartedAt:       startedAt,
		EndedAt:         &endedAt,
		DurationSeconds: &duration,
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if !recorder.sessionCalled {
		t.Fatal("expected milestone evaluation inside the session transaction")
	}
	if result.Milestone == nil || len(result.Milestone.NewlyUnlocked) != 1 {
		t.Fatalf("milestone = %+v, want one unlock", result.Milestone)
	}
}

func TestCompleteScheduleAttachesMilestoneOverlay(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}
	completed := entity.ScheduleStatusCompleted

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(context.Context, string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(context.Context, string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{{DayNumber: 1, ScheduledDate: time.Now(), Status: &completed}}, nil
		},
	}
	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{ID: "plan-1", UserID: "user-1", StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1}}, true, nil
		},
	}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(_ context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, &mockTxBeginner{}, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return mockKtx }

	recorder := &fakeMilestoneRecorder{}
	svc.WithMilestoneRecorder(recorder)

	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 20},
		EndedAt:         time.Now(),
		DurationSeconds: 600,
	})
	if err != nil {
		t.Fatalf("CompleteSchedule: %v", err)
	}

	if !recorder.completionCalled {
		t.Fatal("expected milestone evaluation inside the completion transaction")
	}
	if result.Milestone == nil || result.Milestone.JuzCompleted != 1 {
		t.Fatalf("milestone = %+v, want juzCompleted 1", result.Milestone)
	}
}
