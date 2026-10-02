package usecase

import (
	"context"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/repository"
	"qurafy-services/pkg/entitlement"
	redispkg "qurafy-services/pkg/redis"
)

// TierProvider resolves the package a user is entitled to. Wired from cmd/api
// via the subscription entitlement provider; nil means every tier is free.
type TierProvider interface {
	Tier(ctx context.Context, userID string) (entitlement.Tier, error)
}

// PauseRangeReader supplies the user's khatam pause windows. The khatam domain owns
// the table; cmd/api adapts it, the same way the quran domain adapts schedules.
type PauseRangeReader interface {
	FindPauseRanges(ctx context.Context, userID string) (entity.PauseRanges, error)
}

type Service struct {
	repo   repository.AnalyticsRepository
	cache  redispkg.Store
	pauses PauseRangeReader
	tiers  TierProvider
}

func New(repo repository.AnalyticsRepository, cache redispkg.Store) *Service {
	return &Service{
		repo:  repo,
		cache: cache,
	}
}

// WithPauseRangeReader wires pause awareness into the streak and the calendar.
// Without it the analytics behave as if the user never paused.
func (s *Service) WithPauseRangeReader(reader PauseRangeReader) *Service {
	s.pauses = reader

	return s
}

// WithTierProvider wires the entitlement resolver that gates the retrospective
// analytics. Without it every user is treated as free.
func (s *Service) WithTierProvider(provider TierProvider) *Service {
	if provider != nil {
		s.tiers = provider
	}

	return s
}

func (s *Service) tierFor(ctx context.Context, userID string) (entitlement.Tier, error) {
	if s.tiers == nil {
		return entitlement.TierFree, nil
	}

	return s.tiers.Tier(ctx, userID)
}

func (s *Service) pauseRanges(ctx context.Context, userID string) entity.PauseRanges {
	if s.pauses == nil {
		return nil
	}

	ranges, err := s.pauses.FindPauseRanges(ctx, userID)
	if err != nil {
		return nil
	}

	return ranges
}
