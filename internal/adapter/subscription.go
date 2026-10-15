package adapter

import (
	"context"

	subscriptionusecase "qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/entitlement"
)

// SubscriptionTier adapts the subscription domain's authoritative tier
// calculation to the entitlement.Provider interface consumed by khatam,
// analytics, recap, and reminder.
type SubscriptionTier struct {
	subscriptions *subscriptionusecase.Service
}

// NewSubscriptionTier builds a SubscriptionTier adapter.
func NewSubscriptionTier(subscriptions *subscriptionusecase.Service) *SubscriptionTier {
	return &SubscriptionTier{subscriptions: subscriptions}
}

func (p *SubscriptionTier) Tier(ctx context.Context, userID string) (entitlement.Tier, error) {
	if p.subscriptions == nil {
		return entitlement.TierFree, nil
	}

	return p.subscriptions.ResolveTier(ctx, userID)
}
