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
	GetLongestStreak(ctx context.Context, tx database.Tx, userID string) (int, error)
	GetUserCreatedAt(ctx context.Context, tx database.Tx, userID string) (time.Time, error)
	ListPersonalSessionStarts(ctx context.Context, tx database.Tx, userID string) ([]time.Time, error)
	ListCompletedPlanTimes(ctx context.Context, tx database.Tx, userID string) ([]entity.CompletedPlan, error)

	ListTrophies(ctx context.Context, tx database.Tx, userID string) ([]entity.SpecialTrophy, error)
	AddTrophy(ctx context.Context, tx database.Tx, userID, code string, unlockedAt time.Time) (bool, error)
	// DeleteTrophy removes one badge the reader no longer qualifies for. It is
	// the only delete: badges are otherwise permanent.
	DeleteTrophy(ctx context.Context, tx database.Tx, userID, code string) (bool, error)
	// ListPendingTrophies returns the badges the app has not acknowledged yet,
	// oldest first. Acknowledged rows are excluded rather than deleted: the
	// badge stays on the shelf.
	ListPendingTrophies(ctx context.Context, tx database.Tx, userID string) ([]string, error)
	// MarkTrophiesNotified stamps notified_at on the reader's own pending rows.
	// Unknown codes and other readers' codes simply match nothing.
	MarkTrophiesNotified(ctx context.Context, tx database.Tx, userID string, codes []string, notifiedAt time.Time) error
}
