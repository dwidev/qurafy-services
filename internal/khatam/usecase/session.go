package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/apperror"

	"github.com/google/uuid"
)

type CreateSessionInput struct {
	ScheduleID      string
	StartPosition   entity.ReadingPosition
	EndPosition     *entity.ReadingPosition
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds *int
	RequestID       *string
}

func (s *Service) CreateSession(ctx context.Context, input CreateSessionInput) (entity.ReadingSession, error) {
	if input.ScheduleID == "" {
		return entity.ReadingSession{}, apperror.ErrInvalidRequest
	}

	if input.StartPosition.Surah <= 0 || input.StartPosition.Verse <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "startPosition.surah and startPosition.verse are required")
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

	session := entity.ReadingSession{
		ID:              uuid.NewString(),
		ScheduleID:      input.ScheduleID,
		StartPosition:   EnrichPosition(input.StartPosition),
		EndPosition:     enrichPositionPtr(input.EndPosition),
		StartedAt:       input.StartedAt,
		EndedAt:         input.EndedAt,
		DurationSeconds: input.DurationSeconds,
		RequestID:       &reqID,
	}

	created, err := s.sessions.Create(ctx, session)
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		_ = s.cache.Set(ctx, "idempotency:"+*input.RequestID, "1", 24*time.Hour)
	}

	return created, nil
}
