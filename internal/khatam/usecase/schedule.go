package usecase

import (
	"context"
	"fmt"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/timeutil"

	"github.com/google/uuid"
)

func (s *Service) Schedules(ctx context.Context, planID string, params pagination.Params) ([]entity.PlanSchedule, pagination.Meta, error) {
	today := timeutil.Today()
	err := s.schedules.MarkPastMissed(ctx, planID, today)
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	schedules, total, err := s.schedules.FindByPlanIDPaginated(ctx, planID, params.Limit, params.Offset())
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	meta := pagination.NewMeta(params, total)
	return schedules, meta, nil
}

func (s *Service) TodaySchedule(ctx context.Context, userID string) (entity.PlanSchedule, error) {
	plan, ok, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	today := timeutil.Today()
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

	reqID := resolveRequestID(input.RequestID)

	if input.EndPosition.Surah <= 0 || input.EndPosition.Verse <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "endPosition.surah and endPosition.verse are required")
	}

	inBoundary, err := withinBoundary(input.EndPosition, schedule.StartPosition, schedule.EndPosition)
	if err != nil {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "unable to validate reading position against schedule boundary")
	}

	if !inBoundary {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reading position is outside schedule boundary")
	}

	if input.DurationSeconds <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "durationSeconds must be greater than zero")
	}

	startedAt := input.EndedAt.Add(-time.Duration(input.DurationSeconds) * time.Second)
	endPos := EnrichPosition(input.EndPosition)

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return entity.ReadingSession{}, fmt.Errorf("begin tx: %w", err)
	}
	defer txn.Rollback(ctx)

	var ktx repository.KhatamTx
	if s.newTx != nil {
		ktx = s.newTx(txn)
	} else {
		ktx = repository.NewKhatamTx(txn.PgxTx())
	}

	session, err := ktx.CreateSession(ctx, entity.ReadingSession{
		ID:              uuid.NewString(),
		ScheduleID:      input.ScheduleID,
		StartPosition:   schedule.StartPosition,
		EndPosition:     &endPos,
		StartedAt:       startedAt,
		EndedAt:         &input.EndedAt,
		DurationSeconds: &input.DurationSeconds,
		RequestID:       &reqID,
	})
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if err := ktx.UpdateScheduleStatus(ctx, input.ScheduleID, entity.ScheduleStatusCompleted); err != nil {
		return entity.ReadingSession{}, err
	}

	if isFinalKhatamVerse(endPos) {
		if err := ktx.UpdatePlanStatus(ctx, schedule.PlanID, entity.PlanStatusCompleted); err != nil {
			return entity.ReadingSession{}, err
		}
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.ReadingSession{}, fmt.Errorf("commit tx: %w", err)
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		_ = s.cache.Set(ctx, "idempotency:"+*input.RequestID, "1", 24*time.Hour)
	}

	return session, nil
}
