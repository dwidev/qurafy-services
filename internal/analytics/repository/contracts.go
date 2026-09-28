package repository

import (
	"context"
	"time"

	"qurafy-services/internal/analytics/entity"
)

type AnalyticsRepository interface {
	FindSummary(ctx context.Context, userID string, today time.Time) (entity.Summary, error)
	FindDailyStatsRange(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.DailyStat, entity.TimeDistribution, error)
	GetComparison(ctx context.Context, userID string, thisWeekStart, thisWeekEnd, lastWeekStart, lastWeekEnd, thisMonthStart, thisMonthEnd, lastMonthStart, lastMonthEnd time.Time) (entity.Comparison, error)
	FindRecentSessions(ctx context.Context, userID string, limit int) ([]entity.RecentSession, error)
	FindCompletedPlans(ctx context.Context, userID string) ([]entity.CompletedPlan, error)
	RecordSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string, pauseRanges entity.PauseRanges) error
	RecordTargetMet(ctx context.Context, userID string, activityDate time.Time) error
	RecordPlanCompleted(ctx context.Context, userID string, planID string, completedAt time.Time, totalReadingSeconds, totalDays int) error
}
