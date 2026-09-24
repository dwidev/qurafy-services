package repository

import (
	"context"
	"time"

	"qurafy-services/internal/khatam/entity"
)

type PlanRepository interface {
	FindActiveByUserID(context.Context, string) (entity.KhatamPlan, bool, error)
	FindByID(context.Context, string) (entity.KhatamPlan, bool, error)
	Create(context.Context, entity.KhatamPlan) (entity.KhatamPlan, error)
	UpdateTargetDate(context.Context, string, time.Time) error
	UpdateStatus(context.Context, string, entity.PlanStatus) error
}

type ScheduleRepository interface {
	CreateMany(context.Context, []entity.PlanSchedule) error
	FindByPlanID(context.Context, string) ([]entity.PlanSchedule, error)
	FindByPlanIDPaginated(ctx context.Context, planID string, limit, offset int, status string) ([]entity.PlanSchedule, int, error)
	FindByID(context.Context, string) (entity.PlanSchedule, bool, error)
	FindTodayByPlanID(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error)
	FindNextUpcomingByPlanID(ctx context.Context, planID string, afterDate time.Time) (entity.PlanSchedule, bool, error)
	FindLastCompletedByPlanID(ctx context.Context, planID string) (entity.PlanSchedule, bool, error)
	GetProgressStats(ctx context.Context, planID string) (totalDays, completedDays int, err error)
	GetSchedulesSummary(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error)
	FindConsistencyByPlanID(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error)
	UpdateStatus(context.Context, string, entity.ScheduleStatus) error
	DeleteFutureByPlanID(context.Context, string, time.Time) error
	MarkPastMissed(context.Context, string, time.Time) error
	FindReflectionByScheduleID(ctx context.Context, scheduleID string) (entity.ScheduleReflection, bool, error)
	FindReflectionsByScheduleIDs(ctx context.Context, scheduleIDs []string) ([]entity.ScheduleReflection, error)
}

type SessionRepository interface {
	Create(context.Context, entity.ReadingSession) (entity.ReadingSession, error)
	FindByScheduleID(context.Context, string) ([]entity.ReadingSession, error)
	FindByScheduleIDs(context.Context, []string) ([]entity.ReadingSession, error)
	FindByPlanID(context.Context, string) ([]entity.ReadingSession, error)
	FindByID(context.Context, string) (entity.ReadingSession, bool, error)
}

type KhatamTx interface {
	CreateSession(context.Context, entity.ReadingSession) (entity.ReadingSession, error)
	UpdateScheduleStatus(context.Context, string, entity.ScheduleStatus) error
	UpdatePlanStatus(context.Context, string, entity.PlanStatus) error
	CompletePlanWithStats(context.Context, string, string, time.Time, int, int) error
	RecordSessionRollup(context.Context, string, time.Time, int, int, int, string) error
	RecordTargetMet(context.Context, string, time.Time) error
	CreateReflection(context.Context, entity.ScheduleReflection) (entity.ScheduleReflection, error)
}
