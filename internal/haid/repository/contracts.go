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
	// Finish atomically closes an open period that has never applied a plan
	// choice. claimed=false means the row was already closed or adjusted, so the
	// caller must not apply the plan choice a second time.
	Finish(ctx context.Context, id, userID string, startedOn, endedOn time.Time, note *string, planChoice string) (period entity.Period, claimed bool, err error)
	Delete(ctx context.Context, id, userID string) (bool, error)
	ListOpenForReminder(ctx context.Context) ([]entity.ReminderCandidate, error)
	ClaimReminder(ctx context.Context, id string) (bool, error)
}
