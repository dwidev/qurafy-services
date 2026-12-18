package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/iap"
	subscriptionRepository "qurafy-services/internal/subscription/repository"
	"qurafy-services/pkg/apperror"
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
	storeClients  map[string]iap.StoreClient
	trophies      SpecialTrophyAwarder
	notifier      EntitlementNotifier
	// notifySandbox forwards sandbox purchases too. It is false in production:
	// a sandbox renewal is noise on a real reader's phone.
	notifySandbox bool
	// allowPayloadUserID re-enables the legacy dev-only webhook fallback that
	// trusts payload.userId when the ledger has no row. Production leaves false.
	allowPayloadUserID bool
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
		cache:        cache,
		now:          time.Now,
		logger:       slog.Default(),
		storeClients: map[string]iap.StoreClient{},
	}
}

// WithStoreClients registers the per-provider store verifiers. A provider with
// no client is treated as not enabled, and a verify for it is refused rather
// than trusted.
func (s *Service) WithStoreClients(clients map[string]iap.StoreClient) *Service {
	if clients != nil {
		s.storeClients = clients
	}

	return s
}

// proBadgeCode is the permanent badge for a reader's first paid period. It is
// awarded here, not in the milestone domain, because only billing knows whether
// a period was paid rather than a free trial.
const proBadgeCode = "first_pro_member"

// SpecialTrophyAwarder stores permanent badges owned by the milestone domain
// and reports the ones the app has not acknowledged yet. It reports true from
// AwardSpecial only when this call created the badge, so an already-earned badge
// is never celebrated twice.
type SpecialTrophyAwarder interface {
	AwardSpecial(ctx context.Context, userID, code string) (bool, error)
	// PendingSpecial returns unacknowledged badge codes, oldest first.
	PendingSpecial(ctx context.Context, userID string) ([]string, error)
	// AcknowledgeSpecial marks the reader's own codes as seen. Unknown codes and
	// other readers' codes are ignored.
	AcknowledgeSpecial(ctx context.Context, userID string, codes []string) error
	// RevokeSpecial removes a badge that no longer applies, e.g. a supporter
	// badge after every contribution was refunded.
	RevokeSpecial(ctx context.Context, userID, code string) (bool, error)
}

// WithTrophyAwarder wires the badge store. Without it the Pro badge is simply
// not awarded; billing keeps working.
func (s *Service) WithTrophyAwarder(awarder SpecialTrophyAwarder) *Service {
	s.trophies = awarder

	return s
}

// EntitlementNotifier tells the app that a reader's subscription state changed.
// It is implemented by the notification domain and wired in the container, so
// billing never imports the push transport or the copy catalogue.
//
// The call is best-effort: a push failure must not fail the webhook, because
// the app still refreshes on resume.
type EntitlementNotifier interface {
	NotifyEntitlement(ctx context.Context, userID, reason, eventID string) error
}

// WithEntitlementNotifier wires the entitlement push. Without it the webhook
// still commits; the app just learns about the change on its next refresh.
func (s *Service) WithEntitlementNotifier(notifier EntitlementNotifier) *Service {
	s.notifier = notifier

	return s
}

// WithSandboxNotifications forwards sandbox purchases as pushes too. It exists
// for UAT, where the only purchases are test purchases.
func (s *Service) WithSandboxNotifications(enabled bool) *Service {
	s.notifySandbox = enabled

	return s
}

// WithLegacyWebhookPayloadUserID re-enables the dev-only fallback that trusts a
// userId field in a signed webhook payload. It must stay false outside dev.
func (s *Service) WithLegacyWebhookPayloadUserID(enabled bool) *Service {
	s.allowPayloadUserID = enabled

	return s
}

// notifyEntitlementChange pushes after the commit and cache drop, never before:
// a push sent first would race the app's read and hand it the old tier. The
// reason decides the payload (and whether the reader sees anything); unknown
// events, test notifications, and duplicates send nothing.
func (s *Service) notifyEntitlementChange(
	ctx context.Context,
	userID, eventType string,
	status entity.Status,
	environment, eventID string,
) {
	if s.notifier == nil || userID == "" {
		return
	}

	if strings.EqualFold(strings.TrimSpace(environment), "sandbox") && !s.notifySandbox {
		return
	}

	reason, ok := webhookNotifyReason(eventType, status)
	if !ok {
		return
	}

	if err := s.notifier.NotifyEntitlement(ctx, userID, reason, eventID); err != nil {
		s.logger.WarnContext(ctx, "subscription entitlement push failed",
			"user_id", userID, "reason", reason, "event_id", eventID, "error", err)
	}
}

// webhookNotifyReason maps a store event to the push reason. The reason states
// what the store did, not the resulting tier: CANCELED keeps access until the
// period ends, so it is a silent "cancelled" rather than an expiry.
//
// A grace event is user-visible only when the subscription is actually in
// grace; Play reports ON_HOLD as the same notification type, and that state is
// not entitled, so it is sent as a silent expiry refresh instead.
func webhookNotifyReason(eventType string, status entity.Status) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(eventType)) {
	case "purchase":
		return "purchase", true
	case "renewal":
		return "renewal", true
	case "cancelled", "canceled":
		return "cancelled", true
	case "grace":
		if status == entity.StatusGrace {
			return "grace", true
		}

		return "expired", true
	case "paused":
		return "paused", true
	case "expired":
		return "expired", true
	case "refunded":
		return "refunded", true
	case "revoked":
		return "revoked", true
	default:
		// test, price_change, and any notification Play adds later.
		return "", false
	}
}

// awardProBadge unlocks the Pro badge once the reader has actually paid. Play
// reports a free trial as an offer on the current billing period, so a period
// with no offer is the first paid one; a renewal notification reaches the same
// state a week later.
//
// The badge is stored with notified_at NULL; the pending read in
// GetEntitlements is what reports it to the app, so there is one definition of
// newlyUnlocked.
//
// shortcoming: only Play exposes that signal here. Apple periods are not
// awarded yet; wire the equivalent when iOS ships.
func (s *Service) awardProBadge(ctx context.Context, userID string, receipt iap.Receipt, status entity.Status) {
	if s.trophies == nil || userID == "" {
		return
	}

	if receipt.Provider != iap.ProviderPlayStore || receipt.TrialPeriod {
		return
	}

	if status != entity.StatusActive && status != entity.StatusGrace {
		return
	}

	if _, err := s.trophies.AwardSpecial(ctx, userID, proBadgeCode); err != nil {
		// A badge must never fail a purchase or a store notification: the
		// entitlement is already written and the store will not retry for this.
		s.logger.WarnContext(ctx, "could not award pro badge", "user_id", userID, "error", err)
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

// ResolveTiers resolves a whole batch of readers' tiers, keyed by reader. It
// reads the entitlement cache with a single MGet when the store offers it, so a
// fan-out does not issue one Redis GET per reader. Cache misses fall through to
// ResolveTier, which answers from the database and warms the cache, so the
// batched path stays a strict superset of the single-reader path.
func (s *Service) ResolveTiers(ctx context.Context, userIDs []string) (map[string]entitlement.Tier, error) {
	tiers := make(map[string]entitlement.Tier, len(userIDs))

	if len(userIDs) == 0 {
		return tiers, nil
	}

	// Warm from the cache in one round-trip when possible.
	if s.cache != nil {
		if mgetter, ok := s.cache.(redispkg.MGetter); ok {
			keys := make([]string, len(userIDs))

			for index, userID := range userIDs {
				keys[index] = entitlementCacheKey(userID)
			}

			values, err := mgetter.MGet(ctx, keys...)
			if err == nil {
				for index, userID := range userIDs {
					switch strings.TrimSpace(values[index]) {
					case string(entitlement.TierPro):
						tiers[userID] = entitlement.TierPro
					case string(entitlement.TierFree):
						tiers[userID] = entitlement.TierFree
					}
				}
			}
			// A cache error is not an entitlement error: fall through and let
			// ResolveTier answer from the database below.
		}
	}

	// Resolve anything still unanswered, one reader at a time. This also warms
	// the cache for the next pass.
	for _, userID := range userIDs {
		if _, ok := tiers[userID]; ok {
			continue
		}

		tier, err := s.ResolveTier(ctx, userID)
		if err != nil {
			return nil, err
		}

		tiers[userID] = tier
	}

	return tiers, nil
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

	view := s.entitlementsForUser(ctx, userID)
	// Badges are pending until the app acknowledges them, whatever the tier
	// is: a special badge can belong to a reader who is not Pro.
	view.NewlyUnlocked = s.pendingSpecialTrophies(ctx, userID)
	view.TrialEligible = s.trialEligible(ctx, userID)
	view.HasPurchases = s.hasPurchases(ctx, userID)

	return view, nil
}

// AcknowledgeEntitlements records that the app has shown the given badges, so
// they stop being returned as newlyUnlocked. It is idempotent and ignores codes
// that are unknown or not the reader's own.
func (s *Service) AcknowledgeEntitlements(ctx context.Context, userID string, codes []string) error {
	if strings.TrimSpace(userID) == "" {
		return apperror.ErrUnauthorized
	}

	if s.trophies == nil {
		return nil
	}

	return s.trophies.AcknowledgeSpecial(ctx, userID, codes)
}

// trialEligible reports whether the reader may still start a free trial. It
// fails closed: when the ledger cannot be read, the paywall shows the neutral
// label instead of promising a trial the store will refuse.
func (s *Service) trialEligible(ctx context.Context, userID string) bool {
	if s.subscriptions == nil {
		return true
	}

	used, err := s.subscriptions.HasUsedTrial(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "could not read trial history", "user_id", userID, "error", err)

		return false
	}

	return !used
}

// hasPurchases reports whether the reader has ever had a purchase row. A failed
// lookup answers true: the app then offers restore, which is recoverable, while
// a false would silently strand a real purchase.
func (s *Service) hasPurchases(ctx context.Context, userID string) bool {
	if s.subscriptions == nil {
		return true
	}

	found, err := s.subscriptions.HasPurchases(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "could not read purchase history", "user_id", userID, "error", err)

		return true
	}

	return found
}

// pendingSpecialTrophies never fails an entitlements read: losing the badge
// notice is recoverable on the next fetch, while refusing the snapshot is not.
func (s *Service) pendingSpecialTrophies(ctx context.Context, userID string) []string {
	if s.trophies == nil {
		return nil
	}

	codes, err := s.trophies.PendingSpecial(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "could not read pending badges", "user_id", userID, "error", err)

		return nil
	}

	return codes
}

func (s *Service) entitlementsForUser(ctx context.Context, userID string) entity.EntitlementsView {
	tier, err := s.ResolveTier(ctx, userID)
	if err != nil {
		return freeEntitlements()
	}
	if tier == entitlement.TierFree {
		return freeEntitlements()
	}

	if s.subscriptions == nil {
		return freeEntitlements()
	}

	subscription, found, err := s.subscriptions.FindActiveByUserID(ctx, userID)
	if err != nil || !found || !subscription.IsActive(s.now()) {
		return freeEntitlements()
	}

	return entity.EntitlementsView{
		Tier:              entitlement.TierPro,
		Status:            subscription.Status,
		ExpiresAt:         subscription.ExpiresAt,
		CancelAtPeriodEnd: subscription.CancelAtPeriodEnd,
		Features:          append([]string(nil), entity.ProFeatures...),
		Limits:            limitsView(entitlement.TierPro),
	}
}

// ListPlans returns the purchase catalogue. It needs no user: the catalogue is
// the same for every reader, and the client pairs it with the live store price
// and the reader's own entitlement snapshot.
func (s *Service) ListPlans() []entity.Plan {
	return entity.Catalog()
}

func freeEntitlements() entity.EntitlementsView {
	return entity.EntitlementsView{
		Tier:     entitlement.TierFree,
		Status:   entity.StatusExpired,
		Features: []string{},
		Limits:   limitsView(entitlement.TierFree),
	}
}

// limitsView maps the enforced limits onto the wire shape. It is the single
// place the numbers cross from pkg/entitlement to the client, so a change to
// the source of truth cannot drift from the snapshot.
func limitsView(tier entitlement.Tier) entity.PauseLimits {
	limits := entitlement.LimitsFor(tier)

	return entity.PauseLimits{
		MaxDaysPerPause:    limits.PauseMaxDays,
		MaxPausesPerPlan:   limits.PauseMaxCount,
		MaxTotalShiftDays:  limits.PauseMaxTotalShiftDays,
		MaxRemindersPerDay: limits.ReminderMaxPerDay,
	}
}

type WebhookPayload struct {
	ProductID             *string    `json:"productId"`
	ProviderSubID         *string    `json:"providerSubId"`
	OriginalTransactionID *string    `json:"originalTransactionId"`
	UserID                *string    `json:"userId"`
	Tier                  *string    `json:"tier"`
	Status                *string    `json:"status"`
	StartedAt             *time.Time `json:"startedAt"`
	ExpiresAt             *time.Time `json:"expiresAt"`
	CancelAtPeriodEnd     *bool      `json:"cancelAtPeriodEnd"`
	Environment           *string    `json:"environment"`
	ExpiresDate           *int64     `json:"expiresDate"`
	// ProductType is Play's notification field: 1 subscription, 2 one-time
	// product. A one-time product has no subscription state to fetch.
	ProductType *int `json:"productType"`
	// PurchaseToken is only a fallback for the canonical purchase event id when
	// a delivery names the token this way instead of providerSubId.
	PurchaseToken *string `json:"purchaseToken"`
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

	var payload WebhookPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return fmt.Errorf("decode webhook payload: %w", err)
	}

	// A purchase has one canonical id shared with verify, so the two paths
	// dedupe whichever arrives first. Other event types keep the store's id,
	// because they are distinct moments in the timeline.
	if canonicalID, ok := canonicalPurchaseEventID(eventType, payload); ok {
		eventID = canonicalID
	}

	// The reader is resolved from the ledger, never from the payload. A
	// payload's userId is attacker-controlled if a signature ever leaks, so it
	// is ignored (SEC-WHK-1). The purchase token or original transaction id
	// names the subscription the store is talking about.
	userID, err := s.resolveWebhookUser(ctx, entity.Provider(provider), payload)
	if err != nil {
		return err
	}

	// A refund is final. Play emits revoked/expired moments after a void, and
	// those events must not rewrite a row that is already refunded; they are
	// still recorded for the timeline.
	refunded, err := s.subscriptionRefunded(ctx, entity.Provider(provider), payload.ProviderSubID)
	if err != nil {
		return err
	}

	// Play RTDN carries no expiry or trustworthy state of its own. Fetch the
	// authoritative subscription before writing anything; a store outage must
	// roll the event back so Pub/Sub retries and the stored expiry is untouched.
	// A one-time product is not a subscription, so subscriptionsv2 has nothing
	// to say about it.
	oneTime := isOneTimeProduct(payload.ProductType)
	// An event we cannot interpret must not touch the entitlement, and it must
	// not fail either: a 4xx makes Pub/Sub retry it forever.
	unactionable := isUnactionableWebhookEvent(eventType)
	var playReceipt *iap.Receipt
	playFetchHandled := false
	if provider == iap.ProviderPlayStore && !oneTime && !unactionable {
		playReceipt, playFetchHandled, err = s.fetchPlayNotification(ctx, eventID, payload)
		if err != nil {
			return err
		}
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
		UserID:    userID,
		ProductID: eventProductID(payload, playReceipt),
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

	if playFetchHandled && playReceipt == nil {
		// Play is configured and refused the token. Do not fall back to the
		// event type: an untrusted payload must not write an entitlement. The
		// event is recorded for audit; the token stays as it was.
		s.logger.WarnContext(ctx, "play notification could not be resolved; ledger left unchanged",
			"event_id", eventID, "event_type", eventType)

		return txn.Commit(ctx)
	}

	// Dukungan Qurafy never reaches the subscription ledger, so it is handled
	// before the reader lookup (a support token has no subscription row).
	support, err := s.isSupportNotification(ctx, entity.Provider(provider), payload)
	if err != nil {
		return err
	}
	if support {
		return s.applySupportEvent(ctx, txn, entity.Provider(provider), payload, eventType)
	}

	if userID == "" {
		// No row matches this transaction: a webhook for a subscription we never
		// verified. The store call above may already have acknowledged the
		// purchase; the event is recorded for audit, and the client's verify will
		// write the entitlement with the user.
		s.logger.WarnContext(ctx, "subscription webhook has no matching subscription",
			"provider", provider, "event_id", eventID, "event_type", eventType)

		return txn.Commit(ctx)
	}

	status, tier, err := s.webhookState(eventType, payload, playReceipt)
	if err != nil {
		s.logger.WarnContext(ctx, "subscription webhook event type is not mapped",
			"provider", provider,
			"event_id", eventID,
			"event_type", eventType,
		)

		return err
	}

	if unactionable {
		// Recorded for audit only: we do not know what it means, so the ledger
		// is left exactly as it was.
		return txn.Commit(ctx)
	}

	if oneTime {
		return s.applyOneTimeEvent(ctx, txn, stx, eventID, userID, entity.Provider(provider), payload, eventType, status)
	}

	startedAt := s.now()
	expiresAt := payload.ExpiresAt
	cancelAtPeriodEnd := false
	environment := "production"
	originalTransactionID := payload.OriginalTransactionID
	providerSubID := payload.ProviderSubID

	if playReceipt != nil {
		startedAt = playReceipt.PurchasedAt
		if startedAt.IsZero() {
			startedAt = s.now()
		}

		expiresAt = playReceipt.ExpiresAt
		cancelAtPeriodEnd = !playReceipt.AutoRenewing
		environment = receiptEnvironment(playReceipt.Environment)
		originalTransactionID = originalTransactionIDFor(playReceipt)
		providerSubID = providerSubIDFor(playReceipt)
	} else {
		if payload.StartedAt != nil && !payload.StartedAt.IsZero() {
			startedAt = *payload.StartedAt
		}

		if payload.CancelAtPeriodEnd != nil {
			cancelAtPeriodEnd = *payload.CancelAtPeriodEnd
		}

		if payload.Environment != nil && strings.TrimSpace(*payload.Environment) != "" {
			environment = strings.TrimSpace(*payload.Environment)
		}

		if expiresAt == nil && payload.ExpiresDate != nil && *payload.ExpiresDate > 0 {
			value := time.UnixMilli(*payload.ExpiresDate)
			expiresAt = &value
		}
	}

	if refunded && status != entity.StatusRefunded {
		// Keep the refunded row exactly as it is; the event is still a fact.
		s.logger.WarnContext(ctx, "subscription event ignored after refund",
			"provider", provider,
			"event_id", eventID,
			"event_type", eventType,
			"user_id", userID,
		)

		if err := stx.SetEventState(ctx, eventID, status, expiresAt, environment); err != nil {
			return err
		}

		return txn.Commit(ctx)
	}

	sub := entity.Subscription{
		UserID:                userID,
		Tier:                  tier,
		Status:                status,
		Provider:              entity.Provider(provider),
		ProviderSubID:         providerSubID,
		OriginalTransactionID: originalTransactionID,
		StartedAt:             startedAt,
		ExpiresAt:             expiresAt,
		CancelAtPeriodEnd:     cancelAtPeriodEnd,
		Environment:           environment,
		ProductID:             eventProductID(payload, playReceipt),
		TrialStartedAt:        trialStartedAt(playReceipt, s.now()),
	}

	if playReceipt != nil {
		sub.LinkedPurchaseToken = linkedPurchaseToken(*playReceipt)
	}

	// The timeline records the state this event left, in the same transaction as
	// the event row and the subscription, so history can never show an event
	// that failed to apply.
	if err := stx.SetEventState(ctx, eventID, status, expiresAt, environment); err != nil {
		return err
	}

	if _, err := stx.UpsertByProviderSubID(ctx, sub); err != nil {
		return err
	}

	if playReceipt != nil {
		linked := strings.TrimSpace(playReceipt.LinkedPurchaseToken)
		if linked != "" && linked != strings.TrimSpace(playReceipt.PurchaseToken) {
			if err := s.expireLinkedSubscription(ctx, stx, entity.Provider(provider), linked, s.now()); err != nil {
				return err
			}
		}
	}

	if err := txn.Commit(ctx); err != nil {
		return err
	}

	// Invalidation runs after the commit: a cache drop before a failed commit
	// would only make the next read re-cache the still-correct old tier.
	_ = s.InvalidateEntitlement(ctx, userID)

	// The first paid renewal is when a trial reader actually pays. The badge is
	// stored after the entitlement commits, so a badge failure can never roll
	// back access.
	if playReceipt != nil {
		s.awardProBadge(ctx, userID, *playReceipt, status)
	}

	s.logger.InfoContext(ctx, "subscription webhook applied",
		"provider", provider,
		"event_id", eventID,
		"event_type", eventType,
		"user_id", userID,
		"status", string(status),
		"tier", string(tier),
	)

	s.notifyEntitlementChange(ctx, userID, eventType, status, environment, eventID)

	return nil
}

// isOneTimeProduct reads Play's notification productType: 1 subscription,
// 2 one-time product.
func isOneTimeProduct(productType *int) bool {
	return productType != nil && *productType == 2
}

// isUnactionableWebhookEvent reports an event we record but must not apply: the
// refund is still under review, or Play sent a shape we do not map yet.
func isUnactionableWebhookEvent(eventType string) bool {
	switch strings.ToLower(strings.TrimSpace(eventType)) {
	case "refund_review_pending", "unknown":
		return true
	default:
		return false
	}
}

// findStoreSubscription looks up the row a store identity maps to. An empty or
// missing token has no row.
func (s *Service) findStoreSubscription(ctx context.Context, provider entity.Provider, providerSubID *string) (entity.Subscription, bool, error) {
	token := ""
	if providerSubID != nil {
		token = strings.TrimSpace(*providerSubID)
	}
	if token == "" {
		return entity.Subscription{}, false, nil
	}

	return s.subscriptions.FindByProviderSubID(ctx, provider, token)
}

// subscriptionRefunded reports whether the row this store identity maps to is
// already refunded. A refund is final: no later event and no repeated verify may
// change it.
func (s *Service) subscriptionRefunded(ctx context.Context, provider entity.Provider, providerSubID *string) (bool, error) {
	existing, found, err := s.findStoreSubscription(ctx, provider, providerSubID)
	if err != nil {
		return false, err
	}

	return found && existing.Status == entity.StatusRefunded, nil
}

// canonicalPurchaseEventID is the id verify also writes for the same purchase.
// Sharing it means a purchase seen by both the webhook and verify is stored
// once, whichever path arrives first.
func canonicalPurchaseEventID(eventType string, payload WebhookPayload) (string, bool) {
	if !strings.EqualFold(strings.TrimSpace(eventType), "purchase") {
		return "", false
	}

	token := ""
	if payload.ProviderSubID != nil {
		token = strings.TrimSpace(*payload.ProviderSubID)
	}
	if token == "" && payload.PurchaseToken != nil {
		token = strings.TrimSpace(*payload.PurchaseToken)
	}
	if token == "" {
		return "", false
	}

	return "purchase:" + token, true
}

// applyOneTimeEvent updates an entitlement bought once, without asking
// subscriptionsv2 about it. Play sends no subscription state for such a
// purchase, so the store lookup would reject a genuine token. The row is keyed
// by its purchase token, and every other field is kept as verified.
func (s *Service) applyOneTimeEvent(
	ctx context.Context,
	txn database.Tx,
	stx subscriptionRepository.SubscriptionTx,
	eventID, userID string,
	provider entity.Provider,
	payload WebhookPayload,
	eventType string,
	status entity.Status,
) error {
	token := ""
	if payload.ProviderSubID != nil {
		token = strings.TrimSpace(*payload.ProviderSubID)
	}

	existing, found, err := s.subscriptions.FindByProviderSubID(ctx, provider, token)
	if err != nil {
		return err
	}

	if !found {
		// No row to update: the event is kept for audit and the client's verify
		// will write the entitlement with the reader.
		return txn.Commit(ctx)
	}

	existing.Status = status
	existing.CancelAtPeriodEnd = false

	if _, err := stx.UpsertByProviderSubID(ctx, existing); err != nil {
		return err
	}

	if err := stx.SetEventState(ctx, eventID, status, existing.ExpiresAt, existing.Environment); err != nil {
		return err
	}

	if err := txn.Commit(ctx); err != nil {
		return err
	}

	_ = s.InvalidateEntitlement(ctx, userID)

	s.logger.InfoContext(ctx, "one-time purchase webhook applied",
		"provider", provider,
		"event_id", eventID,
		"event_type", eventType,
		"user_id", userID,
		"status", string(status),
	)

	s.notifyEntitlementChange(ctx, userID, eventType, status, existing.Environment, eventID)

	return nil
}

// fetchPlayNotification asks Play for the current state of the token in an RTDN.
// It returns nil when the provider is not configured (development/HMAC path), so
// the legacy payload mapping still works there. A store outage is returned so the
// caller rolls the event back and Pub/Sub retries without touching the ledger.
// fetchPlayNotification returns (receipt, handled, error). handled is false when
// Play is not configured or the notification has no token, in which case the
// legacy payload mapping is safe for development. handled is true when Play was
// asked: receipt nil then means the ledger must not be changed.
func (s *Service) fetchPlayNotification(ctx context.Context, eventID string, payload WebhookPayload) (*iap.Receipt, bool, error) {
	client := s.storeClients[iap.ProviderPlayStore]
	if client == nil {
		return nil, false, nil
	}

	token := ""
	if payload.ProviderSubID != nil {
		token = strings.TrimSpace(*payload.ProviderSubID)
	}
	if token == "" {
		// A test notification carries no token.
		return nil, false, nil
	}

	productID := ""
	if payload.ProductID != nil {
		productID = strings.TrimSpace(*payload.ProductID)
	}

	receipt, err := client.VerifyReceipt(ctx, iap.ReceiptQuery{
		Provider:      iap.ProviderPlayStore,
		ProductID:     productID,
		PurchaseToken: token,
	})
	if err != nil {
		if errors.Is(err, iap.ErrStoreUnavailable) {
			return nil, true, fmt.Errorf("fetch play subscription for notification: %w", err)
		}

		s.logger.WarnContext(ctx, "play notification receipt was rejected",
			"event_id", eventID, "error", err)

		return nil, true, nil
	}

	if receipt.AckPending {
		s.logger.WarnContext(ctx, "play notification needs another acknowledgement",
			"event_id", eventID, "product_id", receipt.ProductID)
	}

	return &receipt, true, nil
}

// webhookState prefers the authoritative Play state. Revocation/refund events
// are the exception: Play may still report the subscription active while the
// refund is being processed, so the event's own status wins.
func (s *Service) webhookState(eventType string, payload WebhookPayload, receipt *iap.Receipt) (entity.Status, entity.Tier, error) {
	normalized := strings.ToLower(strings.TrimSpace(eventType))
	if receipt != nil {
		switch normalized {
		case "revoked", "revoke", "subscription_revoked":
			return entity.StatusRevoked, entity.TierPro, nil
		case "refund", "refunded", "subscription_refunded":
			return entity.StatusRefunded, entity.TierPro, nil
		default:
			status, tier := stateFromReceipt(*receipt, s.now())
			return status, tier, nil
		}
	}

	return mapWebhookState(eventType, payload)
}

func providerSubIDFor(receipt *iap.Receipt) *string {
	return providerSubID(*receipt)
}

// trialStartedAt records the first moment a trial period was seen. The column is
// sticky in SQL, so a later paid receipt (nil here) cannot clear it.
func trialStartedAt(receipt *iap.Receipt, now time.Time) *time.Time {
	if receipt == nil || !receipt.TrialPeriod {
		return nil
	}

	value := now.UTC()
	return &value
}

// eventProductID prefers the store's authoritative SKU over the payload, which
// is only a hint for legacy and dev deliveries.
func eventProductID(payload WebhookPayload, receipt *iap.Receipt) string {
	if receipt != nil && strings.TrimSpace(receipt.ProductID) != "" {
		return strings.TrimSpace(receipt.ProductID)
	}

	if payload.ProductID != nil {
		return strings.TrimSpace(*payload.ProductID)
	}

	return ""
}

func originalTransactionIDFor(receipt *iap.Receipt) *string {
	return originalTransactionID(*receipt)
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
	case "test", "price_change", "paused", "refund_review_pending", "unknown":
		// These carry no entitlement change; map them to a no-op so the event is
		// recorded and the endpoint answers 200 rather than logging a warning on
		// every benign notification.
		return entity.StatusActive, tier, nil
	default:
		return "", "", fmt.Errorf("unknown webhook event type %q", eventType)
	}
}

// resolveWebhookUser finds the reader a store notification belongs to, using the
// ledger rather than the payload. It tries the purchase token first (Play), then
// the original transaction id (Apple and Play renewals), and returns "" when
// neither matches an existing subscription.
func (s *Service) resolveWebhookUser(ctx context.Context, provider entity.Provider, payload WebhookPayload) (string, error) {
	if s.subscriptions == nil {
		return "", fmt.Errorf("subscription repository is not configured")
	}

	if payload.ProviderSubID != nil && strings.TrimSpace(*payload.ProviderSubID) != "" {
		sub, found, err := s.subscriptions.FindByProviderSubID(ctx, provider, strings.TrimSpace(*payload.ProviderSubID))
		if err != nil {
			return "", err
		}
		if found {
			return sub.UserID, nil
		}
	}

	if payload.OriginalTransactionID != nil && strings.TrimSpace(*payload.OriginalTransactionID) != "" {
		sub, found, err := s.subscriptions.FindByOriginalTransactionID(ctx, provider, strings.TrimSpace(*payload.OriginalTransactionID))
		if err != nil {
			return "", err
		}
		if found {
			return sub.UserID, nil
		}
	}

	// SEC-WHK-1 fallback: a signed dev payload may carry a userId when the
	// ledger has no row yet. It is disabled by default and only re-enabled by
	// the explicit dev flag; real deployments resolve the owner from the ledger.
	if s.allowPayloadUserID && payload.UserID != nil && strings.TrimSpace(*payload.UserID) != "" {
		return strings.TrimSpace(*payload.UserID), nil
	}

	return "", nil
}
