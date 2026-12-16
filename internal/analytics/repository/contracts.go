package repository

import (
	"context"
	"time"

	"qurafy-services/internal/analytics/entity"
)

type AnalyticsRepository interface {
	FindSummary(ctx context.Context, userID string, today time.Time) (entity.Summary, error)
	// FindSummaryRange menghitung total baca (durasi/halaman/ayat/sesi) hanya
	// untuk rentang tanggal yang diberikan, sementara streak, active days,
	// khatam completed, dan lastActiveDate tetap seumur hidup. Dipakai tab
	// minggu supaya "total ayat" & "total sesi" mencerminkan minggu terpilih.
	FindSummaryRange(ctx context.Context, userID string, today, startDate, endDate time.Time) (entity.Summary, error)
	FindDailyStatsRange(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.DailyStat, entity.TimeDistribution, error)
	// FindDailyTargetMinutes returns the reader's daily target in minutes.
	// found is false when the setting is unset; the caller falls back to 20.
	FindDailyTargetMinutes(ctx context.Context, userID string) (minutes int, found bool, err error)
	// FindTimeDistributionAggregate folds the daily rollups of a date range in
	// SQL into one row: total seconds, total pages, and seconds per prayer
	// window. It is the period-scoped source for speedInsight.timeDistribution,
	// so a week/month/year/all-time view reads only its own range instead of
	// pulling every row into the application.
	FindTimeDistributionAggregate(ctx context.Context, userID string, startDate, endDate time.Time) (entity.TimeDistributionAggregate, error)
	GetComparison(ctx context.Context, userID string, thisWeekStart, thisWeekEnd, lastWeekStart, lastWeekEnd, thisMonthStart, thisMonthEnd, lastMonthStart, lastMonthEnd time.Time) (entity.Comparison, error)
	FindRecentSessions(ctx context.Context, userID string, limit int) ([]entity.RecentSession, error)
	FindCompletedPlans(ctx context.Context, userID string) ([]entity.CompletedPlan, error)
	RecordSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string, pauseRanges entity.PauseRanges) error
	// RecordGroupSessionRollup mencatat sesi baca grup ke rollup harian
	// scope='group' (bar analitik stacked). SENGAJA tidak menyentuh
	// user_reading_streaks: streak adalah disiplin pribadi (BR-GROUP-12, ruang
	// lingkup isolasi), jadi bacaan grup tak menambah/memutus streak pribadi.
	RecordGroupSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error
	RecordTargetMet(ctx context.Context, userID string, activityDate time.Time) error
	RecordPlanCompleted(ctx context.Context, userID string, planID string, completedAt time.Time, totalReadingSeconds, totalDays int) error

	// ListMilestoneCandidates returns the readers whose streak or page total may
	// have crossed a threshold. It is narrowed to a three-day window around the
	// caller's date because the stored date is the reader's local one, so each
	// row carries its own last active date rather than assuming the caller's.
	ListMilestoneCandidates(ctx context.Context, localDate time.Time) ([]entity.MilestoneCandidate, error)
}
