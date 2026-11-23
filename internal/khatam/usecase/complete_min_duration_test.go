package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
)

// completeScheduleFixture builds a service for CompleteSchedule and reports how
// many closing sessions reached the transaction.
func completeScheduleFixture() (Service, *int) {
	stored := 0

	schedule := entity.PlanSchedule{
		ID:            "sch-1",
		PlanID:        "plan-1",
		DayNumber:     1,
		ScheduledDate: time.Now().UTC(),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		EndPosition:   entity.ReadingPosition{Surah: 1, Verse: 7},
	}
	plan := entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        "user-1",
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		Status:        entity.PlanStatusActive,
	}

	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		getProgressStatsFn: func(context.Context, string) (int, int, error) {
			return 30, 1, nil
		},
		findConsistencyFn: func(context.Context, string) ([]entity.ScheduleConsistency, error) {
			return []entity.ScheduleConsistency{}, nil
		},
	}
	sessionRepo := &mockSessionRepo{
		findByScheduleIDFn: func(context.Context, string) ([]entity.ReadingSession, error) {
			return nil, nil
		},
	}

	mockKtx := &mockKhatamTx{
		createSessionFn: func(_ context.Context, session entity.ReadingSession) (entity.ReadingSession, error) {
			stored++

			return session, nil
		},
	}
	txBeginner := &mockTxBeginner{
		beginTxFn: func(context.Context) (database.Tx, error) { return &mockTx{}, nil },
	}

	svc := New(planRepo, scheduleRepo, sessionRepo, txBeginner, nil)
	svc.newTx = func(database.Tx) repository.KhatamTx { return mockKtx }

	return *svc, &stored
}

// TestCompleteSchedule_RejectsSubMinuteDuration covers the closing path: ending a
// schedule through CompleteSchedule also writes a reading_sessions row, so it
// must honour the same one-minute floor as CreateSession.
func TestCompleteSchedule_RejectsSubMinuteDuration(t *testing.T) {
	svc, stored := completeScheduleFixture()

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 7},
		EndedAt:         time.Now().UTC(),
		DurationSeconds: 30,
	})
	if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("30s must be rejected as invalid request, got %v", err)
	}
	if *stored != 0 {
		t.Errorf("a rejected completion must not store a session, stored %d", *stored)
	}
}

// TestCompleteSchedule_ZeroDurationRejected is the immediate tap: the reader hits
// "selesai" without having read, so no elapsed time exists.
func TestCompleteSchedule_ZeroDurationRejected(t *testing.T) {
	svc, stored := completeScheduleFixture()

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 7},
		EndedAt:         time.Now().UTC(),
		DurationSeconds: 0,
	})
	if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
		t.Fatalf("0s must be rejected, got %v", err)
	}
	if *stored != 0 {
		t.Errorf("a rejected completion must not store a session, stored %d", *stored)
	}
}

// TestCompleteSchedule_ReflectionIsOptional locks the note that a reflection is
// not required to end a schedule. The reader may close the day without writing
// one, and the result must say so plainly instead of failing.
func TestCompleteSchedule_ReflectionIsOptional(t *testing.T) {
	svc, stored := completeScheduleFixture()

	result, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 7},
		EndedAt:         time.Now().UTC(),
		DurationSeconds: 120,
		// No Reflection on purpose.
	})
	if err != nil {
		t.Fatalf("ending a schedule without a reflection must succeed, got %v", err)
	}
	if result.Reflection != nil {
		t.Errorf("no reflection was sent, expected nil, got %+v", result.Reflection)
	}
	if *stored != 1 {
		t.Errorf("the closing session must be stored once, stored %d", *stored)
	}
}

// TestCompleteSchedule_AcceptsExactlyOneMinute is the boundary: 60 seconds is
// valid, so the floor is never accidentally "more than a minute".
func TestCompleteSchedule_AcceptsExactlyOneMinute(t *testing.T) {
	svc, stored := completeScheduleFixture()

	if _, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      "sch-1",
		UserID:          "user-1",
		EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 7},
		EndedAt:         time.Now().UTC(),
		DurationSeconds: 60,
	}); err != nil {
		t.Fatalf("exactly 60s must be accepted, got %v", err)
	}
	if *stored != 1 {
		t.Errorf("the closing session must be stored once, stored %d", *stored)
	}
}

// TestCompleteSchedule_RejectsPartialReflection guards the other half of
// "optional": when a reflection IS sent it must be complete, so a half-filled
// reflection cannot be stored as if it were a whole one.
func TestCompleteSchedule_RejectsPartialReflection(t *testing.T) {
	for name, reflection := range map[string]*entity.CreateReflectionInput{
		"missing content": {FeelingEmoji: "🤲", FeelingLabel: "Tenang"},
		"missing mood":    {EncryptedContent: "ciphertext"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, stored := completeScheduleFixture()

			_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
				ReadingSource:   "app",
				ScheduleID:      "sch-1",
				UserID:          "user-1",
				EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 7},
				EndedAt:         time.Now().UTC(),
				DurationSeconds: 120,
				Reflection:      reflection,
			})
			if apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
				t.Fatalf("incomplete reflection must be rejected, got %v", err)
			}
			if *stored != 0 {
				t.Errorf("nothing should be stored, stored %d", *stored)
			}
		})
	}
}
