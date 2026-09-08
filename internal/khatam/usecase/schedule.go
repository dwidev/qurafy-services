package usecase

import (
	"context"
	"fmt"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"

	"github.com/google/uuid"
)

func (s *Service) Schedules(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
	today := normalizeDate(time.Now())
	err := s.schedules.MarkPastMissed(ctx, planID, today)
	if err != nil {
		return []entity.PlanSchedule{}, err
	}

	schedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return nil, err
	}

	for i := range schedules {
		schedules[i].StartPosition = EnrichPosition(schedules[i].StartPosition)
		schedules[i].EndPosition = EnrichPosition(schedules[i].EndPosition)
	}

	return schedules, nil
}

func (s *Service) TodaySchedule(ctx context.Context, userID string) (entity.PlanSchedule, error) {
	plan, ok, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	today := normalizeDate(time.Now())
	err = s.schedules.MarkPastMissed(ctx, plan.ID, today)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, apperror.New("KHATAM_NO_ACTIVE_PLAN", "no active khatam plan found", 404)
	}

	schedule, ok, err := s.schedules.FindTodayByPlanID(ctx, plan.ID, today)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, apperror.New("KHATAM_NO_SCHEDULE_TODAY", "no schedule found for today", 404)
	}

	schedule.StartPosition = EnrichPosition(schedule.StartPosition)
	schedule.EndPosition = EnrichPosition(schedule.EndPosition)
	return schedule, nil
}

type CompleteScheduleInput struct {
	ScheduleID      string
	EndPosition     entity.ReadingPosition
	EndedAt         time.Time
	DurationSeconds int
	RequestID       *string
}

func (s *Service) CompleteSchedule(ctx context.Context, input CompleteScheduleInput) (entity.ReadingSession, error) {
	schedule, ok, err := s.schedules.FindByID(ctx, input.ScheduleID)
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if !ok {
		return entity.ReadingSession{}, apperror.ErrInvalidRequest
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		idempotencyKey := "idempotency:" + *input.RequestID
		if exists, err := s.cache.Exists(ctx, idempotencyKey); err == nil && exists {
			return entity.ReadingSession{
				ScheduleID: input.ScheduleID,
				RequestID:  input.RequestID,
			}, nil
		}
	}

	if input.EndPosition.Surah <= 0 || input.EndPosition.Verse <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "end_position.surah and end_position.verse are required")
	}

	inBoundary, err := withinBoundary(input.EndPosition, schedule.StartPosition, schedule.EndPosition)
	if err != nil {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "unable to validate reading position against schedule boundary")
	}

	if !inBoundary {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reading position is outside schedule boundary")
	}

	if input.DurationSeconds <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "duration_seconds must be greater than zero")
	}

	startedAt := input.EndedAt.Add(-time.Duration(input.DurationSeconds) * time.Second)
	endPos := EnrichPosition(input.EndPosition)

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return entity.ReadingSession{}, fmt.Errorf("begin tx: %w", err)
	}
	defer txn.Rollback(ctx)

	ktx := repository.NewKhatamTx(txn.PgxTx())

	session, err := ktx.CreateSession(ctx, entity.ReadingSession{
		ID:              uuid.NewString(),
		ScheduleID:      input.ScheduleID,
		StartPosition:   schedule.StartPosition,
		EndPosition:     &endPos,
		StartedAt:       startedAt,
		EndedAt:         &input.EndedAt,
		DurationSeconds: &input.DurationSeconds,
		RequestID:       input.RequestID,
	})
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if err := ktx.UpdateScheduleStatus(ctx, input.ScheduleID, entity.ScheduleStatusCompleted); err != nil {
		return entity.ReadingSession{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.ReadingSession{}, fmt.Errorf("commit tx: %w", err)
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		_ = s.cache.Set(ctx, "idempotency:"+*input.RequestID, "1", 24*time.Hour)
	}

	return session, nil
}
