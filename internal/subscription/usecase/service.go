package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"qurafy-services/internal/subscription/entity"
	subscriptionRepository "qurafy-services/internal/subscription/repository"
	"qurafy-services/pkg/database"
	"qurafy-services/pkg/entitlement"
	redispkg "qurafy-services/pkg/redis"
)

const entitlementCacheTTL = 10 * time.Minute

func entitlementCacheKey(userID string) string {
	return "entitlement:user:" + userID
}

type Service struct {
	subscriptions subscriptionRepository.Repository
	tx            database.TxBeginner
	newTx         func(database.Tx) subscriptionRepository.SubscriptionTx
	cache         redispkg.Store
	now           func() time.Time
	logger        *slog.Logger
}

func New(
	subscriptions subscriptionRepository.Repository,
	tx database.TxBeginner,
	cache redispkg.Store,
) *Service {
	return &Service{
		subscriptions: subscriptions,
		tx:            tx,
		newTx: func(txn database.Tx) subscriptionRepository.SubscriptionTx {
			if txn == nil {
				return nil
			}

			return subscriptionRepository.NewSubscriptionTx(txn.PgxTx())
		},
		cache:  cache,
		now:    time.Now,
		logger: slog.Default(),
	}
}

// WithLogger swaps the logger. It exists for wiring and tests; the default is
// the process logger so a subscription failure is never silent.
func (s *Service) WithLogger(logger *slog.Logger) *Service {
	if logger != nil {
		s.logger = logger
	}

	return s
}

// WithTxFactory swaps how a transaction becomes the webhook's write seam. It
// exists for tests, which supply a fence that fails the subscription write on
// purpose to prove the event row rolls back with it.
func (s *Service) WithTxFactory(factory func(database.Tx) subscriptionRepository.SubscriptionTx) *Service {
	if factory != nil {
		s.newTx = factory
	}

	return s
}

func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}
	return s
}

func (s *Service) ResolveTier(ctx context.Context, userID string) (entitlement.Tier, error) {
	if strings.TrimSpace(userID) == "" {
		return entitlement.TierFree, nil
	}

	if s.cache != nil {
		value, hit, err := s.cache.Get(ctx, entitlementCacheKey(userID))
		if err == nil && hit {
			switch strings.TrimSpace(value) {
			case string(entitlement.TierPro):
				return entitlement.TierPro, nil
			case string(entitlement.TierFree):
				return entitlement.TierFree, nil
			}
		}
		// A cache error is not an entitlement error: fall through and let the
		// database answer. Free is only the last resort when storage is down,
		// not when the accelerator is.
	}

	if s.subscriptions == nil {
		return entitlement.TierFree, nil
	}

	subscription, found, err := s.subscriptions.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entitlement.TierFree, nil
	}
	if !found {
		_ = s.setTierCache(ctx, userID, entitlement.TierFree)
		return entitlement.TierFree, nil
	}

	if !subscription.IsActive(s.now()) {
		_ = s.setTierCache(ctx, userID, entitlement.TierFree)
		return entitlement.TierFree, nil
	}

	_ = s.setTierCache(ctx, userID, entitlement.TierPro)
	return entitlement.TierPro, nil
}

func (s *Service) setTierCache(ctx context.Context, userID string, tier entitlement.Tier) error {
	if s.cache == nil {
		return nil
	}
	return s.cache.Set(ctx, entitlementCacheKey(userID), string(tier), entitlementCacheTTL)
}

func (s *Service) InvalidateEntitlement(ctx context.Context, userID string) error {
	if s.cache == nil || strings.TrimSpace(userID) == "" {
		return nil
	}
	return s.cache.Del(ctx, entitlementCacheKey(userID))
}

func (s *Service) GetEntitlements(ctx context.Context, userID string) (entity.EntitlementsView, error) {
	if strings.TrimSpace(userID) == "" {
		return freeEntitlements(), nil
	}

	tier, err := s.ResolveTier(ctx, userID)
	if err != nil {
		return freeEntitlements(), nil
	}
	if tier == entitlement.TierFree {
		return freeEntitlements(), nil
	}

	if s.subscriptions == nil {
		return freeEntitlements(), nil
	}

	subscription, found, err := s.subscriptions.FindActiveByUserID(ctx, userID)
	if err != nil || !found || !subscription.IsActive(s.now()) {
		return freeEntitlements(), nil
	}

	return entity.EntitlementsView{
		Tier:              entitlement.TierPro,
		Status:            subscription.Status,
		ExpiresAt:         subscription.ExpiresAt,
		CancelAtPeriodEnd: subscription.CancelAtPeriodEnd,
		Features:          append([]string(nil), entity.ProFeatures...),
	}, nil
}

func freeEntitlements() entity.EntitlementsView {
	return entity.EntitlementsView{
		Tier:     entitlement.TierFree,
		Status:   entity.StatusExpired,
		Features: []string{},
	}
}

type WebhookPayload struct {
	ProviderSubID     *string    `json:"providerSubId"`
	UserID            *string    `json:"userId"`
	Tier              *string    `json:"tier"`
	Status            *string    `json:"status"`
	StartedAt         *time.Time `json:"startedAt"`
	ExpiresAt         *time.Time `json:"expiresAt"`
	CancelAtPeriodEnd *bool      `json:"cancelAtPeriodEnd"`
	Environment       *string    `json:"environment"`
}

func (s *Service) ProcessWebhookEvent(ctx context.Context, provider, eventID, eventType string, raw json.RawMessage) error {
	provider = strings.TrimSpace(provider)
	eventID = strings.TrimSpace(eventID)
	eventType = strings.TrimSpace(eventType)

	if provider == "" || eventID == "" || eventType == "" {
		return fmt.Errorf("provider, eventID and eventType are required")
	}

	if s.subscriptions == nil {
		return nil
	}

	// The event row and the subscription row must land together. Recording the
	// event first and the subscription second, each on its own pool connection,
	// leaves a window where the event is committed but the entitlement never
	// is — and the store's retry would then be absorbed as a duplicate.
	if s.tx == nil {
		return fmt.Errorf("transaction runner is not configured")
	}

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer txn.Rollback(ctx)

	var stx subscriptionRepository.SubscriptionTx
	if s.newTx != nil {
		stx = s.newTx(txn)
	} else {
		stx = subscriptionRepository.NewSubscriptionTx(txn.PgxTx())
	}

	inserted, err := stx.InsertEvent(ctx, entity.SubscriptionEvent{
		EventID:   eventID,
		Provider:  entity.Provider(provider),
		EventType: eventType,
		Payload:   []byte(raw),
	})
	if err != nil {
		return err
	}

	// A duplicate is not an error: it is how webhook replay is absorbed. There
	// is nothing left to write, so the transaction is committed only to release
	// it.
	if !inserted {
		s.logger.DebugContext(ctx, "subscription webhook duplicate absorbed",
			"provider", provider,
			"event_id", eventID,
			"event_type", eventType,
		)

		return txn.Commit(ctx)
	}

	var payload WebhookPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return fmt.Errorf("decode webhook payload: %w", err)
	}

	if payload.UserID == nil || strings.TrimSpace(*payload.UserID) == "" {
		return fmt.Errorf("webhook payload is missing userId")
	}
	userID := strings.TrimSpace(*payload.UserID)

	status, tier, err := mapWebhookState(eventType, payload)
	if err != nil {
		// An unrecognised event type is the failure that used to vanish: the
		// event was recorded and the reader left unchanged with no trace. It is
		// logged at warn so a store adding an event type we do not map is
		// visible rather than silent. The event row still rolls back, so the
		// store's retry is not lost.
		s.logger.WarnContext(ctx, "subscription webhook event type is not mapped",
			"provider", provider,
			"event_id", eventID,
			"event_type", eventType,
		)

		return err
	}

	startedAt := s.now()
	if payload.StartedAt != nil && !payload.StartedAt.IsZero() {
		startedAt = *payload.StartedAt
	}

	var cancelAtPeriodEnd bool
	if payload.CancelAtPeriodEnd != nil {
		cancelAtPeriodEnd = *payload.CancelAtPeriodEnd
	}

	environment := "production"
	if payload.Environment != nil && strings.TrimSpace(*payload.Environment) != "" {
		environment = strings.TrimSpace(*payload.Environment)
	}

	_, err = stx.UpsertByProviderSubID(ctx, entity.Subscription{
		UserID:            userID,
		Tier:              tier,
		Status:            status,
		Provider:          entity.Provider(provider),
		ProviderSubID:     payload.ProviderSubID,
		StartedAt:         startedAt,
		ExpiresAt:         payload.ExpiresAt,
		CancelAtPeriodEnd: cancelAtPeriodEnd,
		Environment:       environment,
	})
	if err != nil {
		return err
	}

	if err := txn.Commit(ctx); err != nil {
		return err
	}

	// Invalidation runs after the commit: a cache drop before a failed commit
	// would only make the next read re-cache the still-correct old tier.
	_ = s.InvalidateEntitlement(ctx, userID)

	s.logger.InfoContext(ctx, "subscription webhook applied",
		"provider", provider,
		"event_id", eventID,
		"event_type", eventType,
		"user_id", userID,
		"status", string(status),
		"tier", string(tier),
	)

	return nil
}

func mapWebhookState(eventType string, payload WebhookPayload) (entity.Status, entity.Tier, error) {
	tier := entity.TierPro
	if payload.Tier != nil && strings.TrimSpace(*payload.Tier) != "" {
		normalized := entity.Tier(strings.ToLower(strings.TrimSpace(*payload.Tier)))
		if normalized == entity.TierFree || normalized == entity.TierPro {
			tier = normalized
		}
	}

	if payload.Status != nil && strings.TrimSpace(*payload.Status) != "" {
		normalized := entity.Status(strings.ToLower(strings.TrimSpace(*payload.Status)))
		switch normalized {
		case entity.StatusActive, entity.StatusGrace, entity.StatusExpired, entity.StatusRefunded, entity.StatusRevoked:
			return normalized, tier, nil
		}
	}

	switch strings.ToLower(strings.TrimSpace(eventType)) {
	case "purchase", "renewal", "subscription_purchased", "subscription_renewed", "subscription_active", "entitlement_granted":
		return entity.StatusActive, tier, nil
	case "grace", "billing_issue", "subscription_in_grace_period":
		return entity.StatusGrace, tier, nil
	case "expired", "expiration", "subscription_expired":
		return entity.StatusExpired, tier, nil
	case "refund", "refunded", "subscription_refunded":
		return entity.StatusRefunded, tier, nil
	case "revoked", "revoke", "subscription_revoked", "cancelled", "canceled":
		return entity.StatusRevoked, tier, nil
	default:
		return "", "", fmt.Errorf("unknown webhook event type %q", eventType)
	}
}
