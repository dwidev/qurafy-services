package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
)

// These tests pin the SEC-AC-1 fix: every client-facing entry point that takes
// an id from the request must resolve it through the owner-scoped lookup, so an
// id that belongs to another reader reads as not-found (404) rather than
// leaking or mutating their plan, schedule, or session.

const (
	ownerID    = "user-owner"
	attackerID = "user-attacker"
)

func ownedPlanFixture() entity.KhatamPlan {
	return entity.KhatamPlan{
		ID:            "plan-1",
		UserID:        ownerID,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartDate:     timeutilToday().AddDate(0, 0, -5),
		TargetDate:    timeutilToday().AddDate(0, 0, 25),
		Status:        entity.PlanStatusActive,
	}
}

func timeutilToday() time.Time {
	return time.Now().UTC().Truncate(24 * time.Hour)
}

func assertNotFound(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("expected a not-found error for a non-owned resource, got nil")
	}

	if code := apperror.As(err).Code; code != "KHATAM_PLAN_NOT_FOUND" && code != "KHATAM_SCHEDULE_NOT_FOUND" {
		t.Fatalf("expected a not-found error, got %s: %v", code, err)
	}

	if status := apperror.As(err).HTTPStatus; status != 404 {
		t.Fatalf("expected HTTP 404 for a non-owned resource, got %d", status)
	}
}

func TestDetail_RejectsAnotherUsersPlan(t *testing.T) {
	plan := ownedPlanFixture()
	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	svc := New(planRepo, nil, nil, nil, nil)

	_, err := svc.Detail(context.Background(), plan.ID, attackerID)
	assertNotFound(t, err)
}

func TestDetail_AllowsTheOwner(t *testing.T) {
	plan := ownedPlanFixture()
	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	svc := New(planRepo, nil, nil, nil, nil)

	if _, err := svc.Detail(context.Background(), plan.ID, ownerID); err != nil {
		t.Fatalf("expected the owner to read their own plan, got %v", err)
	}
}

func TestCancel_RejectsAnotherUsersPlan(t *testing.T) {
	plan := ownedPlanFixture()
	var updated bool
	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
		updateStatFn: func(context.Context, string, entity.PlanStatus) error {
			updated = true
			return nil
		},
	}

	svc := New(planRepo, nil, nil, nil, nil)

	err := svc.Cancel(context.Background(), plan.ID, attackerID)
	assertNotFound(t, err)

	if updated {
		t.Fatal("a non-owner must not be able to cancel another reader's plan")
	}
}

func TestRegenerate_RejectsAnotherUsersPlan(t *testing.T) {
	plan := ownedPlanFixture()
	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	svc := New(planRepo, nil, nil, nil, nil)

	_, _, err := svc.Regenerate(context.Background(), plan.ID, attackerID, timeutilToday().AddDate(0, 0, 10), entity.RegenerateOperationTargetChange)
	assertNotFound(t, err)
}

func TestSchedules_RejectsAnotherUsersPlan(t *testing.T) {
	plan := ownedPlanFixture()
	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return plan, true, nil
		},
	}

	svc := New(planRepo, &mockScheduleRepo{}, nil, nil, nil)

	_, _, err := svc.Schedules(context.Background(), plan.ID, attackerID, pagination.Params{Page: 1, Limit: 10}, "all", "")
	assertNotFound(t, err)
}

func TestCompleteSchedule_RejectsAnotherUsersSchedule(t *testing.T) {
	schedule := entity.PlanSchedule{ID: "sch-1", PlanID: "plan-1"}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		ownerOfPlanFn: func(context.Context, string) (string, bool, error) {
			return ownerID, true, nil
		},
	}

	svc := New(nil, scheduleRepo, nil, nil, nil)

	_, err := svc.CompleteSchedule(context.Background(), CompleteScheduleInput{
		ReadingSource:   "app",
		ScheduleID:      schedule.ID,
		UserID:          attackerID,
		EndPosition:     entity.ReadingPosition{Surah: 1, Verse: 5},
		EndedAt:         time.Now(),
		DurationSeconds: 60,
	})
	assertNotFound(t, err)
}

func TestCreateSession_RejectsAnotherUsersSchedule(t *testing.T) {
	schedule := entity.PlanSchedule{ID: "sch-1", PlanID: "plan-1"}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		ownerOfPlanFn: func(context.Context, string) (string, bool, error) {
			return ownerID, true, nil
		},
	}

	svc := New(nil, scheduleRepo, &mockSessionRepo{}, nil, nil)

	_, err := svc.CreateSession(context.Background(), CreateSessionInput{
		ReadingSource: "app",
		ScheduleID:    schedule.ID,
		UserID:        attackerID,
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
		StartedAt:     time.Now(),
	})
	assertNotFound(t, err)
}

func TestGetSessionHistory_RejectsAnotherUsersSchedule(t *testing.T) {
	schedule := entity.PlanSchedule{ID: "sch-1", PlanID: "plan-1"}
	scheduleRepo := &mockScheduleRepo{
		findByIDFn: func(context.Context, string) (entity.PlanSchedule, bool, error) {
			return schedule, true, nil
		},
		ownerOfPlanFn: func(context.Context, string) (string, bool, error) {
			return ownerID, true, nil
		},
	}

	svc := New(nil, scheduleRepo, &mockSessionRepo{}, nil, nil)

	_, err := svc.GetSessionHistory(context.Background(), schedule.ID, attackerID)
	assertNotFound(t, err)
}

func TestOwnedPlan_EmptyIdentityIsNotFound(t *testing.T) {
	planRepo := &mockPlanRepo{
		findByIDFn: func(context.Context, string) (entity.KhatamPlan, bool, error) {
			return ownedPlanFixture(), true, nil
		},
	}
	svc := New(planRepo, nil, nil, nil, nil)

	if _, err := svc.ownedPlan(context.Background(), "", ownerID); err == nil {
		t.Fatal("expected not-found for an empty plan id")
	}
	if _, err := svc.ownedPlan(context.Background(), "plan-1", ""); err == nil {
		t.Fatal("expected not-found for an empty user id")
	}
}
