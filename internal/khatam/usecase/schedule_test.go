package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/database"
)

func TestCompleteSchedule_Success(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	completedStatus := entity.ScheduleStatusCompleted
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{
				{DayNumber: 1, ScheduledDate: time.Now(), Status: &completedStatus},
			}, nil
		},
	}

	var updatedScheduleID string
	var updatedScheduleStatus entity.ScheduleStatus
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			updatedScheduleID = id
			updatedScheduleStatus = status
			return nil
		},
	}

	txBeginner := &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, txBeginner, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	reqID := "req-123"
	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ScheduleID:      "sch-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 20},
		EndedAt:         time.Now(),
		DurationSeconds: 600,
		RequestID:       &reqID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.ScheduleID != "sch-1" {
		t.Errorf("expected result scheduleID 'sch-1', got '%s'", result.ScheduleID)
	}

	if result.Status != string(entity.ScheduleStatusCompleted) {
		t.Errorf("expected result status 'completed', got '%s'", result.Status)
	}

	if result.IsPlanCompleted {
		t.Error("expected isPlanCompleted to be false")
	}

	if result.Progress.TotalDays != 30 || result.Progress.ExactDaysDone != 1 || result.Progress.Streak != 1 {
		t.Errorf("expected progress stats (30, 1, 1), got %+v", result.Progress)
	}

	if !mockTx.committed {
		t.Error("expected transaction to be committed")
	}

	if updatedScheduleID != "sch-1" || updatedScheduleStatus != entity.ScheduleStatusCompleted {
		t.Errorf("expected schedule status update to completed, got %s -> %s", updatedScheduleID, updatedScheduleStatus)
	}
}

func TestCompleteSchedule_HardBoundaryValidation(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, &mockTxBeginner{}, nil)

	// Outside boundary: Surah 2 Verse 50 is past Surah 2 Verse 25
	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ScheduleID:      "sch-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 50},
		EndedAt:         time.Now(),
		DurationSeconds: 300,
	})
	if err == nil {
		t.Fatal("expected boundary validation error, got nil")
	}
}

func TestCompleteSchedule_PlanCompletedOnFinalVerse(t *testing.T) {
	// Last schedule of Qur'an
	schedule := entity.PlanSchedule{
		ID:            "sch-last",
		PlanID:        "plan-1",
		DayNumber:     30,
		StartPosition: entity.ReadingPosition{Surah: 114, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 114, Verse: 6},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	var updatedPlanID string
	var updatedPlanStatus entity.PlanStatus
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			return nil
		},
		updatePlanFn: func(ctx context.Context, id string, status entity.PlanStatus) error {
			updatedPlanID = id
			updatedPlanStatus = status
			return nil
		},
	}

	svc := New(nil, scheduleRepo, nil, &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ScheduleID:      "sch-last",
		EndPosition:     entity.ReadingPosition{Surah: 114, Verse: 6},
		EndedAt:         time.Now(),
		DurationSeconds: 300,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if updatedPlanID != "plan-1" || updatedPlanStatus != entity.PlanStatusCompleted {
		t.Errorf("expected plan-1 to be marked completed, got plan '%s' with status '%s'", updatedPlanID, updatedPlanStatus)
	}

	if !result.IsPlanCompleted {
		t.Error("expected result isPlanCompleted to be true")
	}
}

func TestCompleteSchedule_Idempotency(t *testing.T) {
	redisStore := newMockRedisStore()
	redisStore.store["idempotency:req-duplicate"] = "1"

	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, nil, redisStore)

	reqID := "req-duplicate"
	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ScheduleID:      "sch-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 25},
		EndedAt:         time.Now(),
		DurationSeconds: 300,
		RequestID:       &reqID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.ScheduleID != "sch-1" || result.Status != string(entity.ScheduleStatusCompleted) {
		t.Errorf("expected idempotent replay response with status completed, got %+v", result)
	}
}

func TestCompleteSchedule_NonUUIDRequestIDHandledGracefully(t *testing.T) {
	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 2, Verse: 25},
	}

	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
	}

	var savedSession entity.ReadingSession
	mockTx := &mockTx{}
	mockKtx := &mockKhatamTx{
		createSessionFn: func(ctx context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			savedSession = session
			return session, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status entity.ScheduleStatus) error {
			return nil
		},
	}

	txBeginner := &mockTxBeginner{
		beginTxFn: func(ctx context.Context) (database.Tx, error) {
			return mockTx, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, txBeginner, nil)
	svc.newTx = func(tx database.Tx) repository.KhatamTx {
		return mockKtx
	}

	// 13-digit Unix millisecond timestamp like mobile sent
	reqID := "1789119030579"
	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ScheduleID:      "sch-1",
		EndPosition:     entity.ReadingPosition{Surah: 2, Verse: 20},
		EndedAt:         time.Now(),
		DurationSeconds: 600,
		RequestID:       &reqID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if savedSession.RequestID == nil || *savedSession.RequestID == "" {
		t.Fatal("expected requestID to be resolved and saved")
	}

	// Must be valid UUID format
	if len(*savedSession.RequestID) != 36 {
		t.Errorf("expected 36-char UUID, got %s (len %d)", *savedSession.RequestID, len(*savedSession.RequestID))
	}
}
