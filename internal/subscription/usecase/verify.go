package usecase

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/iap"
	subscriptionRepository "qurafy-services/internal/subscription/repository"
	"qurafy-services/pkg/apperror"
)

// VerifyPurchaseInput is what the client posts after a store purchase succeeds.
// PurchaseToken carries the Play purchase token; TransactionID carries the App
// Store transaction id (or a JWS the provider knows how to read).
type VerifyPurchaseInput struct {
	Provider      string
	ProductID     string
	PurchaseToken string
	TransactionID string
}

// VerifyPurchase verifies a client's purchase proof with the store and, on
// success, writes the entitlement. The reader's identity comes from the
// authenticated session, never from the receipt, so a stolen token cannot be
// pointed at someone else's account; and a replayed verify is absorbed by the
// (provider, transaction, environment) uniqueness of iap_verifications.
func (s *Service) VerifyPurchase(ctx context.Context, userID string, input VerifyPurchaseInput) (entity.EntitlementsView, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return freeEntitlements(), apperror.ErrUnauthorized
	}

	provider := strings.TrimSpace(input.Provider)
	productID := strings.TrimSpace(input.ProductID)

	if provider == "" || productID == "" {
		return freeEntitlements(), apperror.WithMessage(apperror.ErrInvalidRequest, "provider and productId are required")
	}

	if !entity.KnownProductID(productID) {
		return freeEntitlements(), apperror.WithMessage(apperror.ErrPurchaseProductUnknown, fmt.Sprintf("product %q is not in the catalogue", productID))
	}

	client, ok := s.storeClients[provider]
	if !ok || client == nil {
		// The provider is not enabled: the deployment is incomplete, not the
		// caller at fault, so this is a 503 the operator must fix.
		return freeEntitlements(), apperror.WithMessage(apperror.ErrPurchaseProviderUnavailable, fmt.Sprintf("provider %q is not enabled", provider))
	}

	receipt, err := client.VerifyReceipt(ctx, iap.ReceiptQuery{
		Provider:      provider,
		ProductID:     productID,
		PurchaseToken: strings.TrimSpace(input.PurchaseToken),
		TransactionID: strings.TrimSpace(input.TransactionID),
		ProductType:   storeProductType(productID),
	})
	if err != nil {
		return freeEntitlements(), s.mapVerifyError(ctx, userID, provider, input, err)
	}

	// A receipt that verified but names a different product than the client
	// claimed is a mismatch worth refusing: the client should resend the SKU the
	// store actually returned.
	if receipt.ProductID != "" && receipt.ProductID != productID {
		return freeEntitlements(), apperror.WithMessage(apperror.ErrPurchaseProductUnknown, "verified product does not match the requested product")
	}

	// The store-bound account id (Play obfuscatedExternalAccountId / Apple
	// appAccountToken) must name the reader verifying the purchase. A receipt
	// that carries another account's binding is refused before it can award an
	// entitlement; old purchases with no binding keep the ledger guard below.
	if err := verifyAccountBinding(userID, provider, receipt.AccountID); err != nil {
		s.logger.WarnContext(ctx, "purchase verification rejected: store account binding does not match",
			"provider", provider,
			"user_id", userID,
		)
		return freeEntitlements(), err
	}

	// Dukungan Qurafy is a consumable one-time purchase: it must never touch the
	// subscription ledger or the tier.
	if entity.IsSupportProduct(productID) {
		return s.verifySupport(ctx, userID, provider, receipt)
	}

	// A store identity belongs to the reader who bought it. Refuse to move it,
	// and keep a refunded row refunded: re-verifying must not revive Pro. A new
	// purchase has a new token, so it is unaffected.
	existing, found, err := s.findStoreSubscription(ctx, entity.Provider(receipt.Provider), providerSubID(receipt))
	if err != nil {
		return freeEntitlements(), err
	}
	if found && existing.UserID != userID {
		s.logger.WarnContext(ctx, "purchase verification rejected: store identity belongs to another user",
			"provider", provider,
			"user_id", userID,
			"owner_user_id", existing.UserID,
		)

		return freeEntitlements(), apperror.ErrPurchaseAlreadyLinked
	}
	if found && existing.Status == entity.StatusRefunded {
		s.logger.WarnContext(ctx, "purchase verification ignored: subscription is refunded",
			"provider", provider, "user_id", userID)

		view, err := s.GetEntitlements(ctx, userID)
		if err != nil {
			return view, err
		}

		return view, nil
	}

	status, tier := stateFromReceipt(receipt, s.now())

	subscription, replay, err := s.writeVerifiedPurchase(ctx, userID, receipt, status, tier, input)
	if err != nil {
		return freeEntitlements(), err
	}

	if receipt.AckPending {
		s.logger.WarnContext(ctx, "purchase verification needs another acknowledgement",
			"provider", provider, "user_id", userID, "product_id", receipt.ProductID)
	}

	_ = s.InvalidateEntitlement(ctx, userID)

	if replay {
		s.logger.InfoContext(ctx, "purchase verification replayed",
			"provider", provider, "user_id", userID, "transaction_id", receipt.TransactionID)
	} else {
		s.logger.InfoContext(ctx, "purchase verified",
			"provider", provider, "user_id", userID, "transaction_id", receipt.TransactionID,
			"status", string(subscription.Status))
	}

	s.awardProBadge(ctx, userID, receipt, status)

	view, err := s.GetEntitlements(ctx, userID)
	if err != nil {
		return view, err
	}

	return view, nil
}

// writeVerifiedPurchase records the verification row and the entitlement row in
// one transaction. replay is true when the transaction was already verified, in
// which case the entitlement is left exactly as it was: a replay must never
// change a reader's state.
func (s *Service) writeVerifiedPurchase(
	ctx context.Context,
	userID string,
	receipt iap.Receipt,
	status entity.Status,
	tier entity.Tier,
	input VerifyPurchaseInput,
) (entity.Subscription, bool, error) {
	if s.tx == nil {
		return entity.Subscription{}, false, fmt.Errorf("transaction runner is not configured")
	}

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return entity.Subscription{}, false, fmt.Errorf("begin tx: %w", err)
	}
	defer txn.Rollback(ctx)

	var stx subscriptionRepository.SubscriptionTx
	if s.newTx != nil {
		stx = s.newTx(txn)
	} else {
		stx = subscriptionRepository.NewSubscriptionTx(txn.PgxTx())
	}
	if stx == nil {
		return entity.Subscription{}, false, fmt.Errorf("transaction writer is not configured")
	}

	inserted, err := stx.InsertVerification(ctx, entity.IAPVerification{
		UserID:        userID,
		Provider:      entity.Provider(receipt.Provider),
		ProviderSubID: providerSubID(receipt),
		TransactionID: receipt.TransactionID,
		Environment:   receiptEnvironment(receipt.Environment),
		Status:        entity.VerificationVerified,
		RequestHash:   requestHash(input),
	})
	if err != nil {
		return entity.Subscription{}, false, err
	}

	if !inserted {
		// Already verified before: commit only to release the transaction and
		// leave the entitlement untouched.
		if err := txn.Commit(ctx); err != nil {
			return entity.Subscription{}, false, err
		}
		return entity.Subscription{}, true, nil
	}

	now := s.now()
	startedAt := receipt.PurchasedAt
	if startedAt.IsZero() {
		startedAt = now
	}

	sub := entity.Subscription{
		UserID:                userID,
		Tier:                  tier,
		Status:                status,
		Provider:              entity.Provider(receipt.Provider),
		ProviderSubID:         providerSubID(receipt),
		OriginalTransactionID: originalTransactionID(receipt),
		LinkedPurchaseToken:   linkedPurchaseToken(receipt),
		LastVerifiedAt:        &now,
		StartedAt:             startedAt,
		ExpiresAt:             receipt.ExpiresAt,
		CancelAtPeriodEnd:     !receipt.AutoRenewing && !receipt.OneTime,
		Environment:           receiptEnvironment(receipt.Environment),
		ProductID:             receipt.ProductID,
		TrialStartedAt:        trialStartedAt(&receipt, now),
	}

	created, err := stx.UpsertByProviderSubID(ctx, sub)
	if err != nil {
		if errors.Is(err, entity.ErrSubscriptionOwnedByOther) {
			// A row appeared between the pre-check and the write, or the guard is
			// the only thing that saw the conflict. Nothing in this transaction
			// may commit, so the verification row and purchase event roll back.
			s.logger.WarnContext(ctx, "purchase verification rejected: store identity belongs to another user",
				"provider", receipt.Provider,
				"user_id", userID,
				"verification", "upsert",
			)

			return entity.Subscription{}, false, apperror.ErrPurchaseAlreadyLinked
		}

		return entity.Subscription{}, false, err
	}

	if linked := strings.TrimSpace(receipt.LinkedPurchaseToken); linked != "" && linked != strings.TrimSpace(receipt.PurchaseToken) {
		if err := s.expireLinkedSubscription(ctx, stx, entity.Provider(receipt.Provider), linked, now); err != nil {
			return entity.Subscription{}, false, err
		}
	}

	if err := recordPurchaseEvent(ctx, stx, sub, receipt); err != nil {
		return entity.Subscription{}, false, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.Subscription{}, false, err
	}

	return created, false, nil
}

// recordPurchaseEvent writes the canonical purchase row for the timeline. The
// store's PURCHASED notification usually arrives before the subscription exists,
// so it lands with no reader; verify is the first moment that can name one.
// event_id comes from the store token, shared with the webhook, so a purchase
// seen by both paths is stored once.
//
// If the webhook got there first, its row has no user_id. Rather than write a
// second entry, verify fills that row's owner: the timeline then shows one
// purchase that belongs to the reader.
func recordPurchaseEvent(
	ctx context.Context,
	stx subscriptionRepository.SubscriptionTx,
	subscription entity.Subscription,
	receipt iap.Receipt,
) error {
	token := ""
	if subscription.ProviderSubID != nil {
		token = strings.TrimSpace(*subscription.ProviderSubID)
	}
	if token == "" {
		// Without a store identity there is no stable event id; skip rather than
		// invent one that a retry would duplicate.
		return nil
	}

	productType := 1
	if receipt.OneTime {
		productType = 2
	}

	payload, err := json.Marshal(map[string]any{
		"productId":     subscription.ProductID,
		"providerSubId": token,
		"productType":   productType,
	})
	if err != nil {
		return err
	}

	eventID := "purchase:" + token
	inserted, err := stx.InsertEvent(ctx, entity.SubscriptionEvent{
		EventID:   eventID,
		Provider:  subscription.Provider,
		EventType: "purchase",
		Payload:   payload,
		UserID:    subscription.UserID,
		ProductID: subscription.ProductID,
	})
	if err != nil {
		return err
	}
	if !inserted {
		// The webhook already recorded this canonical purchase, possibly before
		// the subscription existed and therefore without a reader. Claim that
		// row for this user instead of writing a second purchase entry; when
		// verify's own row is already there, this matches nothing.
		return stx.ClaimPurchaseEventUser(ctx, eventID, subscription.UserID)
	}

	return stx.SetEventState(ctx, eventID, subscription.Status, subscription.ExpiresAt, subscription.Environment)
}

// storeProductType tells the store client which API family reads this SKU.
func storeProductType(productID string) iap.ProductType {
	if entity.IsOneTimeProduct(productID) {
		return iap.ProductTypeOneTime
	}

	return iap.ProductTypeSubscription
}

// mapVerifyError turns a StoreClient failure into the client-facing error. A
// rejected receipt and an unreachable store are deliberately different: one is
// the reader's payload, the other is our deployment.
func (s *Service) mapVerifyError(ctx context.Context, userID, provider string, input VerifyPurchaseInput, err error) *apperror.Error {
	if errors.Is(err, iap.ErrReceiptInvalid) {
		s.logger.WarnContext(ctx, "purchase receipt rejected",
			"provider", provider, "user_id", userID)

		return apperror.ErrPurchaseReceiptInvalid
	}

	// Unreachable store or unconfigured provider: log at error because it is
	// ours to fix.
	s.logger.ErrorContext(ctx, "purchase store unavailable",
		"provider", provider, "user_id", userID, "error", err)

	return apperror.ErrPurchaseProviderUnavailable
}

// stateFromReceipt maps the canonical store state to the internal status/tier.
// A non-expiring verified subscription is active; an already-expired one is
// recorded as expired so the snapshot is honest rather than silently Pro.
func stateFromReceipt(receipt iap.Receipt, now time.Time) (entity.Status, entity.Tier) {
	// A one-time purchase has no period to reason about: it stays Pro until the
	// store reports the purchase canceled or still pending.
	if receipt.OneTime {
		if receipt.State == iap.StateActive {
			return entity.StatusActive, entity.TierPro
		}
		return entity.StatusExpired, entity.TierPro
	}

	expires := receipt.ExpiresAt
	future := expires != nil && expires.After(now)

	switch receipt.State {
	case iap.StateOnHold, iap.StatePaused, iap.StatePending, iap.StateExpired:
		// Play gives no access in these states, even when the stored expiry is
		// still ahead. The status carries that; the expiry is kept for audit.
		return entity.StatusExpired, entity.TierPro

	case iap.StateGrace:
		if future {
			return entity.StatusGrace, entity.TierPro
		}
		return entity.StatusExpired, entity.TierPro

	case iap.StateCanceled:
		// Canceled means auto-renew is off. Access remains until the paid period
		// ends, so the expiry decides.
		if future {
			return entity.StatusActive, entity.TierPro
		}
		return entity.StatusExpired, entity.TierPro

	case iap.StateActive:
		if future {
			return entity.StatusActive, entity.TierPro
		}
		return entity.StatusExpired, entity.TierPro

	default:
		// Stores without a state (App Store historically) keep the expiry rule.
		if expires != nil && !expires.After(now) {
			return entity.StatusExpired, entity.TierPro
		}
		return entity.StatusActive, entity.TierPro
	}
}

func providerSubID(receipt iap.Receipt) *string {
	value := receipt.TransactionID
	if value == "" {
		value = receipt.PurchaseToken
	}
	if value == "" {
		return nil
	}
	return &value
}

func originalTransactionID(receipt iap.Receipt) *string {
	if strings.TrimSpace(receipt.OriginalTransactionID) == "" {
		return nil
	}
	value := receipt.OriginalTransactionID
	return &value
}

func linkedPurchaseToken(receipt iap.Receipt) *string {
	if strings.TrimSpace(receipt.LinkedPurchaseToken) == "" {
		return nil
	}
	value := receipt.LinkedPurchaseToken
	return &value
}

func receiptEnvironment(environment string) string {
	trimmed := strings.TrimSpace(strings.ToLower(environment))
	if trimmed == "" {
		return "production"
	}
	return trimmed
}

// requestHash is a short fingerprint of the request for the audit row. It is a
// hash, not the token itself, so the ledger never stores a usable purchase
// token.
func requestHash(input VerifyPurchaseInput) string {
	sum := sha256.Sum256([]byte(input.Provider + "|" + input.ProductID + "|" + input.PurchaseToken + "|" + input.TransactionID))
	return hex.EncodeToString(sum[:])
}

// expireLinkedSubscription retires the previous Play token when a purchase is an
// upgrade/downgrade. The new row already carries Pro; leaving the old token
// active would keep a second entitlement alive until its own expiry.
func (s *Service) expireLinkedSubscription(
	ctx context.Context,
	stx subscriptionRepository.SubscriptionTx,
	provider entity.Provider,
	linkedToken string,
	now time.Time,
) error {
	linkedToken = strings.TrimSpace(linkedToken)
	if linkedToken == "" || s.subscriptions == nil {
		return nil
	}

	old, found, err := s.subscriptions.FindByProviderSubID(ctx, provider, linkedToken)
	if err != nil || !found {
		return err
	}

	old.Status = entity.StatusExpired
	old.ExpiresAt = &now
	old.LastVerifiedAt = &now

	_, err = stx.UpsertByProviderSubID(ctx, old)
	return err
}

// verifyAccountBinding compares the store-bound account id with the SHA-256
// prefix the app sends at purchase time (Play obfuscatedAccountId, and the UUID
// form of the same 32 hex chars for Apple appAccountToken). An empty store value
// means an older purchase without binding and is left to the ledger guard.
func verifyAccountBinding(userID, provider, storeAccountID string) error {
	trimmed := strings.TrimSpace(storeAccountID)
	if trimmed == "" {
		return nil
	}
	if normalizeAccountID(trimmed) != expectedAccountID(userID) {
		return apperror.ErrPurchaseAccountMismatch
	}
	return nil
}

func expectedAccountID(userID string) string {
	sum := sha256.Sum256([]byte(userID))
	return hex.EncodeToString(sum[:])[:32]
}

func normalizeAccountID(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	return strings.ReplaceAll(normalized, "-", "")
}
