package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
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

	var highestPos *entity.ReadingPosition
	if lastCompleted, found, lookupErr := s.schedules.FindLastCompletedByPlanID(ctx, planID); lookupErr == nil && found {
		pos := lastCompleted.EndPosition
		highestPos = &pos
	}

	if s.sessions != nil {
		if sessions, sErr := s.sessions.FindByPlanID(ctx, planID); sErr == nil {
			for _, sess := range sessions {
				if sess.EndPosition != nil {
					if highestPos == nil {
						highestPos = sess.EndPosition
					} else {
						cmp, cErr := ComparePositions(*sess.EndPosition, *highestPos)
						if cErr == nil && cmp > 0 {
							highestPos = sess.EndPosition
						}
					}
				}
			}
		}
	}

	resumePos := plan.StartPosition
	if highestPos != nil {
		resumePos = nextPosition(*highestPos)
	}

	isTodayCompleted := false
	if todaySchedule, found, tErr := s.schedules.FindTodayByPlanID(ctx, planID, today); tErr == nil && found {
		if todaySchedule.Status != nil && *todaySchedule.Status == entity.ScheduleStatusCompleted {
			isTodayCompleted = true
		}
	}

	startRegenDate := today
	if isTodayCompleted {
		startRegenDate = today.AddDate(0, 0, 1)
	}

	if isFinalKhatamVerse(highestPosValue(highestPos, plan.StartPosition)) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "plan is already completed")
	}

	if timeutil.BeforeDate(targetDate, startRegenDate) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be on or after schedule start date")
	}

	if err := s.plans.UpdateTargetDate(ctx, planID, targetDate); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if err := s.schedules.DeleteFutureByPlanID(ctx, planID, startRegenDate); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	schedules, err := GenerateSchedules(resumePos, startRegenDate, targetDate)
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

	now := time.Now().UTC()
	plan.TargetDate = targetDate
	plan.LastRegeneratedAt = &now

	allSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	for i := range allSchedules {
		if allSchedules[i].VerseCount == 0 && allSchedules[i].StartPosition.Surah > 0 && allSchedules[i].EndPosition.Surah > 0 {
			allSchedules[i].VerseCount = quranpkg.VersesBetween(allSchedules[i].StartPosition.Surah, allSchedules[i].StartPosition.Verse, allSchedules[i].EndPosition.Surah, allSchedules[i].EndPosition.Verse)
			allSchedules[i].EstimatedReading = quranpkg.EstimatedReading(allSchedules[i].VerseCount)
		}
	}

	return plan, allSchedules, nil
}

func highestPosValue(highestPos *entity.ReadingPosition, defaultPos entity.ReadingPosition) entity.ReadingPosition {
	if highestPos != nil {
		return *highestPos
	}
	return defaultPos
}
