package usecase

import (
	"context"

	"qurafy-services/internal/khatam/entity"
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

// AchievementRecorder records a moment worth celebrating in the notification
// centre's list.
//
// It is called after the transaction has committed, never inside it, and its
// failure is never fatal. A push can never be sent from inside the khatam
// transaction, and a notification that could not be written must not undo a
// completion: the achievement is a side effect, not part of the work.
type AchievementRecorder interface {
	RecordKhatamCompleted(ctx context.Context, userID string, planID string) error
	// RecordFirstPlan records the first-plan celebration and returns its
	// server-authored text, or nil when this was not the reader's first plan.
	RecordFirstPlan(ctx context.Context, userID string) (*entity.Notification, error)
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
	achievements   AchievementRecorder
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

// WithAchievementRecorder wires the notification centre's achievement list. It
// is optional: with no recorder wired, completions behave exactly as before.
func (s *Service) WithAchievementRecorder(recorder AchievementRecorder) *Service {
	s.achievements = recorder

	return s
}

// recordKhatamCompleted emits the celebration, swallowing failure.
//
// Swallowing is deliberate and matches the error discipline already used for
// RecordTargetMet and CompletePlanWithStats: the completion is the work, and a
// missing list row must not turn a finished khatam into a failed request.
func (s *Service) recordKhatamCompleted(ctx context.Context, userID string, planID string) {
	if s.achievements == nil || userID == "" || planID == "" {
		return
	}

	_ = s.achievements.RecordKhatamCompleted(ctx, userID, planID)
}

// recordFirstPlan emits the welcome celebration for a reader's first plan,
// swallowing failure for the same reason. It returns the server-authored text so
// the caller can hand it to the app, or nil when there is nothing to show.
func (s *Service) recordFirstPlan(ctx context.Context, userID string) *entity.Notification {
	if s.achievements == nil || userID == "" {
		return nil
	}

	celebration, err := s.achievements.RecordFirstPlan(ctx, userID)
	if err != nil {
		return nil
	}

	return celebration
}

type freeTierProvider struct{}

func (freeTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return entitlement.TierFree, nil
}
