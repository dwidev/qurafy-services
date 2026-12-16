package adapter

import (
	"context"

	analyticsentity "qurafy-services/internal/analytics/entity"
	analyticsusecase "qurafy-services/internal/analytics/usecase"
	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
	redispkg "qurafy-services/pkg/redis"
	"qurafy-services/pkg/timeutil"
)

// AnalyticsPauseRange exposes khatam pause windows to the analytics domain
// without letting analytics touch khatam tables.
type AnalyticsPauseRange struct {
	plans khatamrepo.PlanRepository
}

// NewAnalyticsPauseRange builds an AnalyticsPauseRange adapter.
func NewAnalyticsPauseRange(plans khatamrepo.PlanRepository) *AnalyticsPauseRange {
	return &AnalyticsPauseRange{plans: plans}
}

func (a *AnalyticsPauseRange) FindPauseRanges(ctx context.Context, userID string) (analyticsentity.PauseRanges, error) {
	ranges, err := a.plans.FindPauseRangesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	excluded, err := a.plans.FindExcludedRangesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	return append(convertPauseRanges(ranges), convertExcludedRanges(excluded)...), nil
}

// FindActivePauseRanges is the streak's freeze scope: the running plan only
// (BR-PAUSE-7). The calendar keeps using FindPauseRanges because it shows the
// whole history.
func (a *AnalyticsPauseRange) FindActivePauseRanges(ctx context.Context, userID string) (analyticsentity.PauseRanges, error) {
	ranges, err := a.plans.FindActivePlanPauseRangesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	excluded, err := a.plans.FindActivePlanExcludedRangesByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	return append(convertPauseRanges(ranges), convertExcludedRanges(excluded)...), nil
}

func convertExcludedRanges(ranges []khatamentity.ExcludedRange) analyticsentity.PauseRanges {
	if len(ranges) == 0 {
		return nil
	}

	converted := make(analyticsentity.PauseRanges, 0, len(ranges))
	for _, window := range ranges {
		converted = append(converted, analyticsentity.PauseRange{
			StartDate: timeutil.DateOnly(window.StartDate),
			EndDate:   timeutil.DateOnly(window.EndDate),
		})
	}

	return converted
}

func convertPauseRanges(ranges []khatamentity.PauseRange) analyticsentity.PauseRanges {
	if len(ranges) == 0 {
		return nil
	}

	converted := make(analyticsentity.PauseRanges, 0, len(ranges))
	for _, window := range ranges {
		converted = append(converted, analyticsentity.PauseRange{
			StartDate: timeutil.DateOnly(window.StartDate),
			EndDate:   timeutil.DateOnly(window.EndDate),
		})
	}

	return converted
}

// AnalyticsCacheInvalidator drops the analytics read model after a pause or
// resume, so a cached response cannot hide the new streak or calendar.
type AnalyticsCacheInvalidator struct {
	cache redispkg.Store
}

// NewAnalyticsCacheInvalidator builds an AnalyticsCacheInvalidator adapter.
func NewAnalyticsCacheInvalidator(cache redispkg.Store) *AnalyticsCacheInvalidator {
	return &AnalyticsCacheInvalidator{cache: cache}
}

func (a *AnalyticsCacheInvalidator) InvalidateAnalytics(ctx context.Context, userID string) error {
	if a.cache == nil {
		return nil
	}

	return a.cache.DelPattern(ctx, analyticsusecase.GlobalCachePattern(userID))
}
