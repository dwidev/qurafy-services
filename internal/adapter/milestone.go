package adapter

import (
	"context"

	khatamentity "qurafy-services/internal/khatam/entity"
	milestoneentity "qurafy-services/internal/milestone/entity"
	milestoneusecase "qurafy-services/internal/milestone/usecase"
	"qurafy-services/pkg/database"
)

// MilestoneRecorder bridges khatam's narrow milestone port to the milestone
// usecase. Both domains keep their own DTOs; only this adapter knows both.
type MilestoneRecorder struct {
	service *milestoneusecase.Service
}

func NewMilestoneRecorder(service *milestoneusecase.Service) *MilestoneRecorder {
	return &MilestoneRecorder{service: service}
}

func (a *MilestoneRecorder) Prepare(ctx context.Context, tx database.Tx, userID string) error {
	return a.service.Prepare(ctx, tx, userID)
}

func (a *MilestoneRecorder) EvaluateSession(ctx context.Context, tx database.Tx, event khatamentity.MilestoneSessionEvent) (khatamentity.MilestoneOverlay, error) {
	result, err := a.service.EvaluateSession(ctx, tx, milestoneentity.SessionEvent{
		UserID:    event.UserID,
		StartedAt: event.StartedAt,
	})
	if err != nil {
		return khatamentity.MilestoneOverlay{}, err
	}

	return toKhatamOverlay(result), nil
}

func (a *MilestoneRecorder) EvaluateCompletion(ctx context.Context, tx database.Tx, event khatamentity.MilestoneCompletionEvent) (khatamentity.MilestoneOverlay, error) {
	result, err := a.service.EvaluateCompletion(ctx, tx, milestoneentity.CompletionEvent{
		UserID:          event.UserID,
		StartedAt:       event.StartedAt,
		CompletedAt:     event.CompletedAt,
		IsPlanCompleted: event.IsPlanCompleted,
	})
	if err != nil {
		return khatamentity.MilestoneOverlay{}, err
	}

	return toKhatamOverlay(result), nil
}

func (a *MilestoneRecorder) Progress(ctx context.Context, userID string) (khatamentity.MilestoneOverlay, error) {
	result, err := a.service.Overlay(ctx, userID)
	if err != nil {
		return khatamentity.MilestoneOverlay{}, err
	}

	return toKhatamOverlay(result), nil
}

func toKhatamOverlay(result milestoneentity.Overlay) khatamentity.MilestoneOverlay {
	newly := result.NewlyUnlocked
	if newly == nil {
		newly = []string{}
	}

	return khatamentity.MilestoneOverlay{
		NewlyUnlocked:      newly,
		JuzCompleted:       result.JuzCompleted,
		SchedulesCompleted: result.SchedulesCompleted,
		KhatamCount:        result.KhatamCount,
		LongestStreakDays:  result.LongestStreakDays,
	}
}
