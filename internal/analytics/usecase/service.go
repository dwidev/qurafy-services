package usecase

import (
	"context"

	"qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/analytics/repository"
	"qurafy-services/pkg/entitlement"
	redispkg "qurafy-services/pkg/redis"
)

// TierProvider is the entitlement resolver this domain consumes. It is an
// alias for the shared contract in pkg/entitlement.
type TierProvider = entitlement.Provider

// PauseRangeReader supplies the user's khatam pause windows. The khatam domain owns
// the table; cmd/api adapts it, the same way the quran domain adapts schedules.
//
// Two scopes are needed on purpose: the calendar marks every paused day in the
// user's history, while the streak only freezes days paused by the running plan
// (BR-PAUSE-7). A finished plan's ranges must not freeze the next journey.
type PauseRangeReader interface {
	FindPauseRanges(ctx context.Context, userID string) (entity.PauseRanges, error)
	FindActivePauseRanges(ctx context.Context, userID string) (entity.PauseRanges, error)
}

type Service struct {
	repo   repository.AnalyticsRepository
	cache  redispkg.Store
	pauses PauseRangeReader
	tiers  entitlement.Resolver
}

func New(repo repository.AnalyticsRepository, cache redispkg.Store) *Service {
	return &Service{
		repo:  repo,
		cache: cache,
		tiers: entitlement.NewResolver(nil),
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
	s.tiers = entitlement.NewResolver(provider)

	return s
}

func (s *Service) tierFor(ctx context.Context, userID string) (entitlement.Tier, error) {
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

// activePauseRanges is the freeze scope of the streak: the running plan's pauses
// only. Falling back to nil on error is safe — a failed lookup must not freeze a
// lapse, so the streak resets instead of silently continuing.
func (s *Service) activePauseRanges(ctx context.Context, userID string) entity.PauseRanges {
	if s.pauses == nil {
		return nil
	}

	ranges, err := s.pauses.FindActivePauseRanges(ctx, userID)
	if err != nil {
		return nil
	}

	return ranges
}
