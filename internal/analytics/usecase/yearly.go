package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// GetYearlyAnalytics returns the full calendar year as exactly 12 month buckets.
// Months that have not run yet are marked isAvailable:false with null metrics, so
// a future day is never counted as a miss. ponytail: no cache here — one ranged
// scan over an indexed table; add analytics:yearly:{userID}:{year} if load demands.
func (s *Service) GetYearlyAnalytics(ctx context.Context, userID string, year int) (entity.YearlyAnalytics, error) {
	if userID == "" {
		return entity.YearlyAnalytics{}, apperror.ErrUnauthorized
	}

	tier, err := s.tierFor(ctx, userID)
	if err != nil {
		return entity.YearlyAnalytics{}, err
	}
	if tier != entitlement.TierPro {
		return entity.YearlyAnalytics{}, apperror.ErrAnalyticsProRequired
	}

	today := timeutil.Today(ctx)
	if year <= 0 {
		year = today.Year()
	}
	if year > today.Year() {
		return entity.YearlyAnalytics{}, apperror.WithMessage(
			apperror.ErrInvalidRequest,
			"year cannot be in the future",
		)
	}

	yearStart := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	yearEnd := time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)

	dailyStats, _, err := s.repo.FindDailyStatsRange(ctx, userID, yearStart, yearEnd)
	if err != nil {
		return entity.YearlyAnalytics{}, err
	}

	result := entity.YearlyAnalytics{
		Year:   year,
		Months: make([]entity.YearlyMonth, 12),
	}

	type monthBucket struct {
		durationSeconds int
		pagesRead       int
		sessionsCount   int
		activeDays      int
	}
	buckets := make([]monthBucket, 12)

	for _, ds := range dailyStats {
		parsed, pErr := timeutil.ParseDate(ds.Date)
		if pErr != nil || parsed.Year() != year {
			continue
		}
		idx := int(parsed.Month()) - 1
		buckets[idx].durationSeconds += ds.Duration.Seconds
		buckets[idx].pagesRead += ds.PagesRead
		buckets[idx].sessionsCount += ds.SessionCount
		if ds.Duration.Seconds > 0 || ds.PagesRead > 0 {
			buckets[idx].activeDays++
		}
	}

	for month := 1; month <= 12; month++ {
		bucket := buckets[month-1]
		available := year < today.Year() || month <= int(today.Month())

		monthEntity := entity.YearlyMonth{
			MonthNumber: month,
			Month:       indonesianFullMonths[month],
			IsAvailable: available,
		}
		if available {
			duration := entity.NewDuration(bucket.durationSeconds)
			pages := bucket.pagesRead
			sessions := bucket.sessionsCount
			active := bucket.activeDays
			monthEntity.TotalDuration = &duration
			monthEntity.TotalPagesRead = &pages
			monthEntity.TotalSessionsCount = &sessions
			monthEntity.ActiveDays = &active

			result.Totals.TotalDuration = entity.NewDuration(result.Totals.TotalDuration.Seconds + bucket.durationSeconds)
			result.Totals.TotalPagesRead += bucket.pagesRead
			result.Totals.TotalSessionsCount += bucket.sessionsCount
			result.Totals.ActiveDays += bucket.activeDays
		}
		result.Months[month-1] = monthEntity
	}

	return result, nil
}
