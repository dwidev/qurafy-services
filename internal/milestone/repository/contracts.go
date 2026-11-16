package repository

import (
	"context"
	"time"

	"qurafy-services/internal/milestone/entity"
	"qurafy-services/pkg/database"
)

// Repository persists the lifetime milestone rollup and permanent trophies.
// Every method that participates in a reading event takes the caller's
// transaction, so the milestone update commits or rolls back with the event.
type Repository interface {
	FindRollup(ctx context.Context, tx database.Tx, userID string) (entity.Rollup, bool, error)
	EnsureRollup(ctx context.Context, tx database.Tx, userID string) (entity.Rollup, error)
	SaveRollup(ctx context.Context, tx database.Tx, rollup entity.Rollup) error

	ListCompletedSchedules(ctx context.Context, tx database.Tx, userID string) ([]entity.ScheduleRange, error)
	CountCompletedPlans(ctx context.Context, tx database.Tx, userID string) (int, error)
	GetLongestStreak(ctx context.Context, tx database.Tx, userID string) (int, error)
	GetUserCreatedAt(ctx context.Context, tx database.Tx, userID string) (time.Time, error)
	ListPersonalSessionStarts(ctx context.Context, tx database.Tx, userID string) ([]time.Time, error)
	ListCompletedPlanTimes(ctx context.Context, tx database.Tx, userID string) ([]time.Time, error)

	ListTrophies(ctx context.Context, tx database.Tx, userID string) ([]entity.SpecialTrophy, error)
	AddTrophy(ctx context.Context, tx database.Tx, userID, code string, unlockedAt time.Time) (bool, error)
}
