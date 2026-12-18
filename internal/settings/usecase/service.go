package usecase

import (
	"context"

	"qurafy-services/internal/settings/repository"
	"qurafy-services/pkg/entitlement"
)

// AnalyticsCacheInvalidator drops the analytics read model after a setting that
// feeds it (the daily target) changes.
type AnalyticsCacheInvalidator interface {
	InvalidateAnalytics(ctx context.Context, userID string) error
}

type Service struct {
	repo           repository.SettingsRepository
	tiers          entitlement.Resolver
	analyticsCache AnalyticsCacheInvalidator
}

func New(repo repository.SettingsRepository) *Service {
	return &Service{repo: repo, tiers: entitlement.NewResolver(nil)}
}

// WithTierProvider wires the entitlement source that gates Pro mushaf themes.
func (s *Service) WithTierProvider(provider entitlement.Provider) *Service {
	s.tiers = entitlement.NewResolver(provider)

	return s
}

// WithAnalyticsCache wires the invalidator so changing the daily target does
// not leave a stale analytics snapshot behind.
func (s *Service) WithAnalyticsCache(invalidator AnalyticsCacheInvalidator) *Service {
	s.analyticsCache = invalidator

	return s
}
