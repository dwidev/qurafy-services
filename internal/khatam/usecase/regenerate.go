package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"

	"github.com/google/uuid"
)

func (s *Service) Regenerate(ctx context.Context, planID string, targetDate time.Time) (entity.KhatamPlan, []entity.PlanSchedule, error) {
	plan, ok, err := s.plans.FindByID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if !ok {
		return entity.KhatamPlan{}, nil, apperror.ErrInvalidRequest
	}

	today := timeutil.Today(ctx)
	targetDate = timeutil.DateOnly(targetDate)

	if timeutil.BeforeDate(targetDate, today) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be today or in the future")
	}

	resumePos := plan.StartPosition
	if lastCompleted, found, lookupErr := s.schedules.FindLastCompletedByPlanID(ctx, planID); lookupErr == nil && found {
		resumePos = nextPosition(lastCompleted.EndPosition)
	}

	if err := s.plans.UpdateTargetDate(ctx, planID, targetDate); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if err := s.schedules.DeleteFutureByPlanID(ctx, planID, today); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	schedules, err := GenerateSchedules(resumePos, today, targetDate)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	existingSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	dayOffset := len(existingSchedules)

	for i := range schedules {
		schedules[i].ID = uuid.NewString()
		schedules[i].PlanID = planID
		schedules[i].DayNumber = dayOffset + i + 1
	}

	if err := s.schedules.CreateMany(ctx, schedules); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	plan.TargetDate = targetDate

	allSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	return plan, allSchedules, nil
}
