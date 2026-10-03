package adapter

import (
	"context"
	"time"

	analyticsrepo "qurafy-services/internal/analytics/repository"
	khatamrepo "qurafy-services/internal/khatam/repository"
	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

// RecapDailyStats exposes the analytics read model to the recap domain as the
// narrower recap entity, dropping fields the recap must not read.
type RecapDailyStats struct {
	analytics analyticsrepo.AnalyticsRepository
}

// NewRecapDailyStats builds a RecapDailyStats adapter.
func NewRecapDailyStats(analytics analyticsrepo.AnalyticsRepository) *RecapDailyStats {
	return &RecapDailyStats{analytics: analytics}
}

func (a *RecapDailyStats) FindDailyStatsRange(ctx context.Context, userID string, startDate, endDate time.Time) ([]recapentity.DailyStat, error) {
	stats, _, err := a.analytics.FindDailyStatsRange(ctx, userID, startDate, endDate)
	if err != nil {
		return nil, err
	}

	converted := make([]recapentity.DailyStat, 0, len(stats))
	for _, stat := range stats {
		parsedDate, pErr := timeutil.ParseDate(stat.Date)
		if pErr != nil {
			continue
		}

		converted = append(converted, recapentity.DailyStat{
			Date:            parsedDate,
			DurationSeconds: stat.DurationSeconds,
			PagesRead:       stat.PagesRead,
			VersesRead:      stat.VersesRead,
			SessionCount:    stat.SessionCount,
			IsTargetMet:     stat.IsTargetMet,
		})
	}

	return converted, nil
}

// RecapPauseRange exposes khatam pause windows to the recap domain without
// letting recap touch khatam tables.
type RecapPauseRange struct {
	plans khatamrepo.PlanRepository
}

// NewRecapPauseRange builds a RecapPauseRange adapter.
func NewRecapPauseRange(plans khatamrepo.PlanRepository) *RecapPauseRange {
	return &RecapPauseRange{plans: plans}
}

func (a *RecapPauseRange) FindPauseRanges(ctx context.Context, userID string) (recapentity.PauseRanges, error) {
	ranges, err := a.plans.FindPauseRangesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if len(ranges) == 0 {
		return nil, nil
	}

	converted := make(recapentity.PauseRanges, 0, len(ranges))
	for _, window := range ranges {
		converted = append(converted, recapentity.PauseRange{
			StartDate: timeutil.DateOnly(window.StartDate),
			EndDate:   timeutil.DateOnly(window.EndDate),
		})
	}

	return converted, nil
}
