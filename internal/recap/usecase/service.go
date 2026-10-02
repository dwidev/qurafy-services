package usecase

import (
	"context"
	"time"

	"qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/entitlement"
)

// TierProvider resolves the package a user is entitled to.
type TierProvider interface {
	Tier(ctx context.Context, userID string) (entitlement.Tier, error)
}

// DailyStatsReader provides the per-date aggregates needed to build a weekly recap.
// The adapter from the analytics repository should implement this interface,
// mapping its own read model into the narrower recap entity.
type DailyStatsReader interface {
	FindDailyStatsRange(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.DailyStat, error)
}

// PauseRangeReader supplies the user's khatam pause windows. The khatam domain owns
// the table; cmd/api adapts it, the same way the analytics domain reads pauses.
type PauseRangeReader interface {
	FindPauseRanges(ctx context.Context, userID string) (entity.PauseRanges, error)
}

type Service struct {
	repo   DailyStatsReader
	pauses PauseRangeReader
	tiers  TierProvider
}

func New(repo DailyStatsReader) *Service {
	return &Service{repo: repo}
}

// WithTierProvider wires the entitlement resolver that gates the weekly recap.
// Without it every user is treated as free.
func (s *Service) WithTierProvider(provider TierProvider) *Service {
	if provider != nil {
		s.tiers = provider
	}

	return s
}

// WithPauseRangeReader wires pause awareness into the recap daily statuses.
// Without it a paused day reads as missed.
func (s *Service) WithPauseRangeReader(reader PauseRangeReader) *Service {
	if reader != nil {
		s.pauses = reader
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
