package repository

import (
	"context"
	"time"

	"qurafy-services/internal/haid/entity"
)

type Repository interface {
	ListPeriods(ctx context.Context, userID string) ([]entity.Period, error)
	FindByIDForUser(ctx context.Context, id, userID string) (entity.Period, bool, error)
	FindOpen(ctx context.Context, userID string) (entity.Period, bool, error)
	FindByStartedOn(ctx context.Context, userID string, startedOn time.Time) (entity.Period, bool, error)
	Create(ctx context.Context, userID string, startedOn time.Time, endedOn *time.Time, note *string) (entity.Period, error)
	Update(ctx context.Context, id, userID string, startedOn time.Time, endedOn *time.Time, note *string) (entity.Period, error)
	Delete(ctx context.Context, id, userID string) (bool, error)
}
