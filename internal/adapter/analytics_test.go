package adapter_test

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/adapter"
	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
)

type stubPlanRepo struct {
	khatamrepo.PlanRepository
	all    []khatamentity.PauseRange
	active []khatamentity.PauseRange
}

func (s stubPlanRepo) FindPauseRangesByUserID(context.Context, string) ([]khatamentity.PauseRange, error) {
	return s.all, nil
}

func (s stubPlanRepo) FindActivePlanPauseRangesByUserID(context.Context, string) ([]khatamentity.PauseRange, error) {
	return s.active, nil
}

func (s stubPlanRepo) FindExcludedRangesByPlanID(context.Context, string) ([]khatamentity.ExcludedRange, error) {
	return nil, nil
}

func (s stubPlanRepo) FindExcludedRangesByUserID(context.Context, string) ([]khatamentity.ExcludedRange, error) {
	return nil, nil
}

func (s stubPlanRepo) FindActivePlanExcludedRangesByUserID(context.Context, string) ([]khatamentity.ExcludedRange, error) {
	return nil, nil
}

// The streak must read the running plan's pause windows only; the calendar keeps
// the whole history through the other method (BR-PAUSE-7).
func TestAnalyticsPauseRange_ActiveScopeIsSeparateFromHistory(t *testing.T) {
	oldPlan := khatamentity.PauseRange{
		StartDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC),
	}
	runningPlan := khatamentity.PauseRange{
		StartDate: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC),
	}

	reader := adapter.NewAnalyticsPauseRange(stubPlanRepo{
		all:    []khatamentity.PauseRange{oldPlan, runningPlan},
		active: []khatamentity.PauseRange{runningPlan},
	})

	history, err := reader.FindPauseRanges(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("FindPauseRanges: %v", err)
	}

	if len(history) != 2 {
		t.Errorf("history pauses = %d, want 2", len(history))
	}

	active, err := reader.FindActivePauseRanges(context.Background(), "user-1")
	if err != nil {
		t.Fatalf("FindActivePauseRanges: %v", err)
	}

	if len(active) != 1 || !active[0].StartDate.Equal(runningPlan.StartDate) {
		t.Errorf("active pauses = %+v, want only the running plan's window", active)
	}
}
