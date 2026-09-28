package usecase

import (
	"context"

	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/entitlement"
	redispkg "qurafy-services/pkg/redis"
)

// TierProvider resolves the package a user is entitled to. The free
// implementation lives in cmd/api; the Pro one arrives with the subscription
// phase and plugs into the same seam.
type TierProvider interface {
	Tier(ctx context.Context, userID string) (entitlement.Tier, error)
}

// AnalyticsCacheInvalidator drops the analytics read model for a user, so a
// pause or resume is not hidden by a cached response.
type AnalyticsCacheInvalidator interface {
	InvalidateAnalytics(ctx context.Context, userID string) error
}

type Service struct {
	plans          repository.PlanRepository
	schedules      repository.ScheduleRepository
	sessions       repository.SessionRepository
	tx             database.TxBeginner
	newTx          func(database.Tx) repository.KhatamTx
	cache          redispkg.Store
	tiers          TierProvider
	analyticsCache AnalyticsCacheInvalidator
}

func New(
	plans repository.PlanRepository,
	schedules repository.ScheduleRepository,
	sessions repository.SessionRepository,
	tx database.TxBeginner,
	cache redispkg.Store,
) *Service {
	return &Service{
		plans:     plans,
		schedules: schedules,
		sessions:  sessions,
		tx:        tx,
		newTx: func(txn database.Tx) repository.KhatamTx {
			if txn == nil {
				return nil
			}
			return repository.NewKhatamTx(txn.PgxTx())
		},
		cache: cache,
		tiers: freeTierProvider{},
	}
}

// WithTierProvider swaps the entitlement resolver. Wiring happens in cmd/api;
// tests use it to exercise the Pro limits without a subscription table.
func (s *Service) WithTierProvider(provider TierProvider) *Service {
	if provider != nil {
		s.tiers = provider
	}

	return s
}

// WithAnalyticsCache wires the analytics cache invalidation used after pause and resume.
func (s *Service) WithAnalyticsCache(invalidator AnalyticsCacheInvalidator) *Service {
	s.analyticsCache = invalidator

	return s
}

type freeTierProvider struct{}

func (freeTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return entitlement.TierFree, nil
}
