package repository

import (
	"context"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/khatam/entity"
)

type PlanRepository interface {
	ListArchives(context.Context, string, int, int) ([]entity.KhatamArchive, int, error)
	FindArchiveDetail(context.Context, string, string) (entity.KhatamArchiveDetail, bool, error)
	ExportArchiveHistory(context.Context, string) ([]entity.KhatamArchiveExportRow, error)
	FindActiveByUserID(context.Context, string) (entity.KhatamPlan, bool, error)
	// FindActiveByUserIDs resolves the running plan for many readers in one
	// statement, keyed by reader. Readers with no active plan are absent from
	// the map, matching the single-reader "found=false".
	FindActiveByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.KhatamPlan, error)
	FindActivePlanLastPageByUserID(ctx context.Context, userID string) (entity.ActivePlanLastPage, bool, error)
	FindActivePlanLastPagesByUserIDs(ctx context.Context, userIDs []string) (map[string]entity.ActivePlanLastPage, error)
	FindByID(context.Context, string) (entity.KhatamPlan, bool, error)
	// FindByIDForUser is the owner-scoped lookup every client-facing entry
	// point must use. It returns not-found when the plan belongs to another
	// reader (SEC-AC-1).
	FindByIDForUser(ctx context.Context, id, userID string) (entity.KhatamPlan, bool, error)
	Create(context.Context, entity.KhatamPlan) (entity.KhatamPlan, error)
	UpdateTargetDate(context.Context, string, time.Time) error
	UpdateStatus(context.Context, string, entity.PlanStatus) error
	FindPausesByPlanID(context.Context, string) ([]entity.PlanPause, error)
	FindLatestPauseByPlanID(ctx context.Context, planID string) (entity.PlanPause, bool, error)
	CountPausesByPlanID(context.Context, string) (int, error)
	SumPauseShiftDaysByPlanID(context.Context, string) (int, error)
	UpdatePause(ctx context.Context, pauseID string, endDate time.Time, shiftDays int) error
	// DeletePause removes a pause that never took effect. Resuming on the day a
	// pause starts means no day was actually skipped, so the row is dropped
	// instead of being kept as a zero-length pause: it must not spend the pause
	// quota, freeze the streak, or shift the target.
	DeletePause(ctx context.Context, pauseID string) error
	FindPauseRangesByUserID(context.Context, string) ([]entity.PauseRange, error)
	FindExcludedRangesByPlanID(ctx context.Context, planID string) ([]entity.ExcludedRange, error)
	FindExcludedRangesByUserID(ctx context.Context, userID string) ([]entity.ExcludedRange, error)
	FindActivePlanExcludedRangesByUserID(ctx context.Context, userID string) ([]entity.ExcludedRange, error)
	// FindActivePlanPauseRangesByUserID returns the pause windows of the running
	// plan only. The streak freeze is scoped to that plan (BR-PAUSE-7): ranges of
	// finished plans stay in history but must not freeze the next journey.
	FindActivePlanPauseRangesByUserID(context.Context, string) ([]entity.PauseRange, error)
	// HasAnyPlan reports whether the user has ever created a plan, including
	// ones since completed. Reminders use it to hold back their offer until the
	// reader has a plan to be reminded about.
	HasAnyPlan(context.Context, string) (bool, error)
}

type ScheduleRepository interface {
	CreateMany(context.Context, []entity.PlanSchedule) error
	FindByPlanID(context.Context, string) ([]entity.PlanSchedule, error)
	FindByPlanIDPaginated(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error)
	FindByID(context.Context, string) (entity.PlanSchedule, bool, error)
	// FindByIDForUser is the owner-scoped schedule lookup. Ownership lives on
	// the plan, so the query joins to it and returns not-found when the plan
	// belongs to another reader (SEC-AC-1).
	FindByIDForUser(ctx context.Context, id, userID string) (entity.PlanSchedule, bool, error)
	FindTodayByPlanID(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error)
	FindNextUpcomingByPlanID(ctx context.Context, planID string, afterDate time.Time) (entity.PlanSchedule, bool, error)
	FindLastCompletedByPlanID(ctx context.Context, planID string) (entity.PlanSchedule, bool, error)
	GetProgressStats(ctx context.Context, planID string) (totalDays, completedDays int, err error)
	GetSchedulesSummary(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error)
	FindConsistencyByPlanID(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error)
	UpdateStatus(context.Context, string, entity.ScheduleStatus) error
	DeleteFutureByPlanID(context.Context, string, time.Time) error
	DeleteUntouchedInPauseRanges(context.Context, string) error
	MarkPastMissed(context.Context, string, time.Time) error
	FindPauseRangesByPlanID(context.Context, string) ([]entity.PauseRange, error)
	FindMaxDayNumber(context.Context, string) (int, error)
	FindLastKeptScheduleDate(context.Context, string) (time.Time, bool, error)
	FindReflectionByScheduleID(ctx context.Context, scheduleID string) (entity.ScheduleReflection, bool, error)
	FindReflectionsByScheduleIDs(ctx context.Context, scheduleIDs []string) ([]entity.ScheduleReflection, error)
	// FindSchedulesForRecap returns the user's schedules in a local date range
	// with the owning plan name and any reflection ciphertext, for the weekly
	// recap read-model. It never decrypts the reflection.
	FindSchedulesForRecap(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.RecapScheduleRow, error)
	// FindSessionsForRecap returns the user's reading sessions in a local date
	// range (keyed by the schedule's date), for the weekly recap's per-day
	// positions and session list.
	FindSessionsForRecap(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.RecapSessionRow, error)
}

type SessionRepository interface {
	Create(context.Context, entity.ReadingSession) (entity.ReadingSession, error)
	FindByScheduleID(context.Context, string) ([]entity.ReadingSession, error)
	FindByScheduleIDs(context.Context, []string) ([]entity.ReadingSession, error)
	FindByPlanID(context.Context, string) ([]entity.ReadingSession, error)
	FindByID(context.Context, string) (entity.ReadingSession, bool, error)
}

type KhatamTx interface {
	CreatePlan(context.Context, entity.KhatamPlan) (entity.KhatamPlan, error)
	CreateSession(context.Context, entity.ReadingSession) (entity.ReadingSession, error)
	UpdateScheduleStatus(context.Context, string, entity.ScheduleStatus) error
	UpdatePlanStatus(context.Context, string, entity.PlanStatus) error
	CompletePlanWithStats(context.Context, string, string, time.Time, int, int) error
	RecordSessionRollup(context.Context, string, time.Time, int, int, int, string, analyticsentity.PauseRanges) error
	RecordTargetMet(context.Context, string, time.Time) error
	CreateReflection(context.Context, entity.ScheduleReflection) (entity.ScheduleReflection, error)
	LockPlan(context.Context, string) error
	CreatePause(context.Context, entity.PlanPause) (entity.PlanPause, error)
	UpdatePause(context.Context, string, time.Time, int) error
	DeletePause(context.Context, string) error
	// DeleteRunningPauses removes every unclosed pause (shift_days = 0) of the
	// plan, including all segments a running pause accumulated by extension.
	DeleteRunningPauses(context.Context, string) error
	SetPausedUntil(ctx context.Context, planID string, pausedUntil *time.Time) error
	UpdateTargetDate(context.Context, string, time.Time) error
	IncrementAdjustmentCount(context.Context, string) error
	RecordSmartRecovery(context.Context, string) error
	DeleteFutureSchedules(context.Context, string, time.Time) error
	DeleteUntouchedSchedulesInPauseRanges(context.Context, string) error
	DeleteUntouchedSchedulesInExcludedRanges(context.Context, string) error
	CreateExcludedRange(ctx context.Context, excluded entity.ExcludedRange) error
	UpdateExcludedRange(ctx context.Context, excluded entity.ExcludedRange) error
	DeleteExcludedRange(ctx context.Context, planID, id string) error
	MaxDayNumber(context.Context, string) (int, error)
	CreateSchedules(context.Context, []entity.PlanSchedule) error
}
