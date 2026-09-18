package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

const (
	defaultDays        = 35
	minDays            = 7
	maxDays            = 90
	defaultRecentLimit = 5
	minRecentLimit     = 1
	maxRecentLimit     = 20
	cacheTTL           = 1 * time.Hour
)

type AnalyticsParams struct {
	Days        int
	RecentLimit int
}

func (s *Service) GetAnalytics(ctx context.Context, userID string, params AnalyticsParams) (entity.AnalyticsData, error) {
	if userID == "" {
		return entity.AnalyticsData{}, apperror.ErrUnauthorized
	}

	days := params.Days
	if days <= 0 {
		days = defaultDays
	}
	if days < minDays {
		days = minDays
	}
	if days > maxDays {
		days = maxDays
	}

	recentLimit := params.RecentLimit
	if recentLimit <= 0 {
		recentLimit = defaultRecentLimit
	}
	if recentLimit < minRecentLimit {
		recentLimit = minRecentLimit
	}
	if recentLimit > maxRecentLimit {
		recentLimit = maxRecentLimit
	}

	cacheKey := fmt.Sprintf("analytics:global:%s:%d:%d", userID, days, recentLimit)
	if s.cache != nil {
		if cached, found, err := s.cache.Get(ctx, cacheKey); err == nil && found && cached != "" {
			var data entity.AnalyticsData
			if jsonErr := json.Unmarshal([]byte(cached), &data); jsonErr == nil {
				return data, nil
			}
		}
	}

	today := timeutil.Today(ctx)
	startDate := today.AddDate(0, 0, -(days - 1))
	endDate := today

	thisWeekStart, thisWeekEnd := timeutil.ThisWeekRange(today)
	lastWeekStart, lastWeekEnd := timeutil.LastWeekRange(today)
	thisMonthStart, thisMonthEnd := timeutil.ThisMonthRange(today)
	lastMonthStart, lastMonthEnd := timeutil.LastMonthRange(today)

	summary, err := s.repo.FindSummary(ctx, userID, today)
	if err != nil {
		return entity.AnalyticsData{}, err
	}

	dailyStats, totalDistSeconds, err := s.repo.FindDailyStatsRange(ctx, userID, startDate, endDate)
	if err != nil {
		return entity.AnalyticsData{}, err
	}

	comparison, err := s.repo.GetComparison(
		ctx,
		userID,
		thisWeekStart, thisWeekEnd,
		lastWeekStart, lastWeekEnd,
		thisMonthStart, thisMonthEnd,
		lastMonthStart, lastMonthEnd,
	)
	if err != nil {
		return entity.AnalyticsData{}, err
	}

	recentSessions, err := s.repo.FindRecentSessions(ctx, userID, recentLimit)
	if err != nil {
		return entity.AnalyticsData{}, err
	}

	completedPlans, err := s.repo.FindCompletedPlans(ctx, userID)
	if err != nil {
		return entity.AnalyticsData{}, err
	}

	speedInsight := computeSpeedInsight(summary.TotalReadingSeconds, summary.TotalPagesRead, totalDistSeconds)

	result := entity.AnalyticsData{
		Summary:        summary,
		SpeedInsight:   speedInsight,
		Comparison:     comparison,
		DailyStats:     dailyStats,
		RecentSessions: recentSessions,
		CompletedPlans: completedPlans,
	}

	if s.cache != nil {
		if marshaled, mErr := json.Marshal(result); mErr == nil {
			_ = s.cache.Set(ctx, cacheKey, string(marshaled), cacheTTL)
		}
	}

	return result, nil
}

func computeSpeedInsight(totalSeconds, totalPages int, distSeconds entity.TimeDistribution) entity.SpeedInsight {
	avgMinutes := 0.0
	if totalPages > 0 && totalSeconds > 0 {
		avg := (float64(totalSeconds) / 60.0) / float64(totalPages)
		avgMinutes = math.Round(avg*10) / 10
	}

	sumSeconds := distSeconds.Subuh + distSeconds.Dhuha + distSeconds.Dzuhur +
		distSeconds.Ashar + distSeconds.Maghrib + distSeconds.Isya + distSeconds.Night

	pctDist := entity.TimeDistribution{}
	primeKey := "subuh"
	maxSec := -1

	keys := []struct {
		key string
		sec int
		set func(int)
	}{
		{"subuh", distSeconds.Subuh, func(v int) { pctDist.Subuh = v }},
		{"dhuha", distSeconds.Dhuha, func(v int) { pctDist.Dhuha = v }},
		{"dzuhur", distSeconds.Dzuhur, func(v int) { pctDist.Dzuhur = v }},
		{"ashar", distSeconds.Ashar, func(v int) { pctDist.Ashar = v }},
		{"maghrib", distSeconds.Maghrib, func(v int) { pctDist.Maghrib = v }},
		{"isya", distSeconds.Isya, func(v int) { pctDist.Isya = v }},
		{"night", distSeconds.Night, func(v int) { pctDist.Night = v }},
	}

	for _, item := range keys {
		if item.sec > maxSec {
			maxSec = item.sec
			primeKey = item.key
		}
	}

	if sumSeconds > 0 {
		totalPct := 0
		for _, item := range keys {
			pct := int(math.Round(float64(item.sec) * 100.0 / float64(sumSeconds)))
			item.set(pct)
			totalPct += pct
		}

		diff := 100 - totalPct
		if diff != 0 {
			for _, item := range keys {
				if item.key == primeKey {
					item.set(item.sec*100/sumSeconds + diff)
					break
				}
			}
		}
	}

	return entity.SpeedInsight{
		AverageMinutesPerPage: avgMinutes,
		PrimeTimeWindow:       timeutil.PrayerWindowLabel(primeKey),
		TimeDistribution:      pctDist,
	}
}
