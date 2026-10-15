package usecase

import (
	"context"
	"fmt"
	"strings"
	"time"

	"qurafy-services/internal/subscription/entity"
	subscriptionRepository "qurafy-services/internal/subscription/repository"
)

// GrantRequest is an operator-initiated grant of Pro to a reader. It exists
// because the store integrations (Google Play, App Store) are not live yet, so
// beta testers, internal accounts, and founding members need a way to hold Pro
// without going through a store they cannot reach.
//
// The provider is recorded as a manual one so a granted entitlement is
// distinguishable from a purchased one in the table, and so a later store
// webhook for the same reader does not collide with it.
type GrantRequest struct {
	UserID     string
	Duration   *time.Duration // nil means no expiry; the row stays active until revoked.
	Reason     string
	ProviderID string
}

// ManualGrantProvider is the provider recorded for operator-granted Pro.
const ManualGrantProvider = "manual"

// GrantPro writes a Pro subscription for a reader without a store receipt.
//
// It deliberately writes the same subscriptions row a webhook would, through
// the same transaction seam, so the entitlement engine needs no special case:
// a granted Pro is resolved exactly like a purchased one. The entitlement cache
// is invalidated after commit so the new tier is visible immediately.
func (s *Service) GrantPro(ctx context.Context, request GrantRequest) (entity.Subscription, error) {
	userID := strings.TrimSpace(request.UserID)
	if userID == "" {
		return entity.Subscription{}, fmt.Errorf("userId is required")
	}

	if s.subscriptions == nil {
		return entity.Subscription{}, fmt.Errorf("subscription repository is not configured")
	}

	if s.tx == nil {
		return entity.Subscription{}, fmt.Errorf("transaction runner is not configured")
	}

	provider := entity.Provider(ManualGrantProvider)
	if strings.TrimSpace(request.ProviderID) != "" {
		provider = entity.Provider(strings.TrimSpace(request.ProviderID))
	}

	now := s.now()

	var expiresAt *time.Time
	if request.Duration != nil && *request.Duration > 0 {
		expiry := now.Add(*request.Duration)
		expiresAt = &expiry
	}

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return entity.Subscription{}, fmt.Errorf("begin tx: %w", err)
	}
	defer txn.Rollback(ctx)

	var stx subscriptionRepository.SubscriptionTx
	if s.newTx != nil {
		stx = s.newTx(txn)
	} else {
		stx = subscriptionRepository.NewSubscriptionTx(txn.PgxTx())
	}

	if stx == nil {
		return entity.Subscription{}, fmt.Errorf("transaction writer is not configured")
	}

	// A manual grant carries no provider subscription id, so it inserts a fresh
	// row rather than upserting on (provider, provider_sub_id). That keeps the
	// grant's own history intact and leaves any store row untouched.
	subscription := entity.Subscription{
		UserID:      userID,
		Tier:        entity.TierPro,
		Status:      entity.StatusActive,
		Provider:    provider,
		StartedAt:   now,
		ExpiresAt:   expiresAt,
		Environment: "manual",
	}

	created, err := stx.Insert(ctx, subscription)
	if err != nil {
		return entity.Subscription{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.Subscription{}, err
	}

	_ = s.InvalidateEntitlement(ctx, userID)

	return created, nil
}
