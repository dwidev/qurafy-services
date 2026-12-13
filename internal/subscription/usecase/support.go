package usecase

import (
	"context"
	"errors"
	"strings"

	"qurafy-services/internal/subscription/entity"
	"qurafy-services/internal/subscription/iap"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
)

// supporterBadgeCode is the permanent badge for a reader's first Dukungan
// Qurafy purchase. The app already knows this code.
const supporterBadgeCode = "supporter_qurafy"

// verifySupport records a support purchase and, when it is not refunded, awards
// the badge and consumes the product at the store. It never writes a
// subscription: support does not change the reader's tier.
func (s *Service) verifySupport(ctx context.Context, userID, provider string, receipt iap.Receipt) (entity.EntitlementsView, error) {
	// One support purchase is identified by the Play purchase token: consume,
	// RTDN, and the retry path all use it. The order id (TransactionID) is
	// optional in the client request, so using it here would split one purchase
	// into two rows when a later verify carries it.
	token := strings.TrimSpace(receipt.PurchaseToken)
	if token == "" {
		token = strings.TrimSpace(receipt.TransactionID)
	}
	if token == "" {
		return freeEntitlements(), apperror.WithMessage(apperror.ErrInvalidRequest, "purchase token is required")
	}

	// Knowing whether this token was already recorded distinguishes a normal
	// replay from an operator reset that removed the badge row.
	_, existed, err := s.subscriptions.FindSupportContribution(ctx, entity.Provider(receipt.Provider), token)
	if err != nil {
		return freeEntitlements(), err
	}

	contribution, err := s.subscriptions.UpsertSupportContribution(ctx, entity.SupportContribution{
		UserID:        userID,
		Provider:      entity.Provider(receipt.Provider),
		ProviderSubID: token,
		ProductID:     receipt.ProductID,
	})
	if err != nil {
		if errors.Is(err, entity.ErrSupportOwnedByOther) {
			s.logger.WarnContext(ctx, "support verification rejected: purchase belongs to another user",
				"provider", provider, "user_id", userID)

			return freeEntitlements(), apperror.ErrPurchaseAlreadyLinked
		}

		return freeEntitlements(), err
	}

	s.logger.InfoContext(ctx, "support contribution recorded",
		"provider", provider,
		"user_id", userID,
		"product_id", contribution.ProductID,
		"state", string(contribution.State),
		"consume_attempts", contribution.ConsumeAttempts,
		"existed", existed,
	)

	if contribution.State != entity.SupportRefunded {
		// The badge comes before the consume: the reader paid either way, and a
		// failed consume must not hide the thank-you.
		if awarded := s.awardSupporterBadge(ctx, userID); awarded && existed {
			// The reader already had a contribution, so the badge should have
			// existed too. Seeing it inserted means a trophy row went missing
			// outside this flow (an operator reset), which is worth surfacing.
			s.logger.WarnContext(ctx, "supporter badge re-awarded for an existing contribution",
				"user_id", userID, "provider", provider, "product_id", contribution.ProductID)
		}
	}

	if contribution.State == entity.SupportVerified {
		s.consumeSupport(ctx, entity.Provider(receipt.Provider), receipt.ProductID, token)
	}

	view, err := s.GetEntitlements(ctx, userID)
	if err != nil {
		return view, err
	}

	return view, nil
}

func (s *Service) awardSupporterBadge(ctx context.Context, userID string) bool {
	if s.trophies == nil || userID == "" {
		return false
	}

	inserted, err := s.trophies.AwardSpecial(ctx, userID, supporterBadgeCode)
	if err != nil {
		s.logger.WarnContext(ctx, "could not award supporter badge", "user_id", userID, "error", err)

		return false
	}

	s.logger.InfoContext(ctx, "supporter badge award", "user_id", userID, "inserted", inserted)

	return inserted
}

// consumeSupport consumes the purchase at the store. A failure is not fatal: the
// contribution stays verified and the next verify or RTDN retries, so the reader
// can buy the same SKU again later.
func (s *Service) consumeSupport(ctx context.Context, provider entity.Provider, productID, token string) {
	client := s.storeClients[string(provider)]
	if client == nil || token == "" {
		return
	}

	err := client.ConsumeProduct(ctx, iap.ReceiptQuery{
		Provider:      string(provider),
		ProductID:     productID,
		PurchaseToken: token,
		ProductType:   iap.ProductTypeOneTime,
	})
	if err == nil {
		if err := s.subscriptions.MarkSupportContributionConsumed(ctx, provider, token); err != nil {
			s.logger.WarnContext(ctx, "could not mark support contribution consumed", "provider", provider, "error", err)
		}
		s.logger.InfoContext(ctx, "support contribution consumed at store", "provider", provider, "product_id", productID)

		return
	}

	if errors.Is(err, iap.ErrAlreadyConsumed) {
		// The client SDK consumed it first; the product is in the state we want.
		if markErr := s.subscriptions.MarkSupportContributionConsumed(ctx, provider, token); markErr != nil {
			s.logger.WarnContext(ctx, "could not mark support contribution consumed", "provider", provider, "error", markErr)
		}
		s.logger.InfoContext(ctx, "support contribution was already consumed at store", "provider", provider, "product_id", productID)

		return
	}

	attempts, recordErr := s.subscriptions.RecordSupportConsumeAttempt(ctx, provider, token)
	if recordErr != nil {
		s.logger.WarnContext(ctx, "could not record support consume attempt", "provider", provider, "error", recordErr)
	}

	attrs := []any{
		"provider", provider,
		"product_id", productID,
		"error", err,
		"consume_attempts", attempts,
	}
	// The store's status and body are what tell a transient outage from a token
	// the store rejects; without them the retry line is blind.
	if status, body, ok := iap.PlayErrorDetails(err); ok {
		attrs = append(attrs, "http_status", status, "response_body", truncateStoreBody(body))
	}

	s.logger.WarnContext(ctx, "support consume failed; will retry", attrs...)
}

// truncateStoreBody keeps a store response short enough for a log line without
// cutting a UTF-8 rune in half.
func truncateStoreBody(body string) string {
	const max = 256

	body = strings.TrimSpace(body)
	runes := []rune(body)
	if len(runes) <= max {
		return body
	}

	return string(runes[:max]) + "..."
}

// isSupportNotification reports whether a delivery concerns a support purchase.
// A voided notification carries no SKU, so the token's contribution row decides.
func (s *Service) isSupportNotification(ctx context.Context, provider entity.Provider, payload WebhookPayload) (bool, error) {
	if payload.ProductID != nil && entity.IsSupportProduct(*payload.ProductID) {
		return true, nil
	}

	// A subscription notification is never a support purchase, so only one-time
	// deliveries pay for the extra lookup.
	if payload.ProductType == nil || *payload.ProductType != 2 {
		return false, nil
	}

	token := webhookProviderSubID(payload)
	if token == "" {
		return false, nil
	}

	_, found, err := s.subscriptions.FindSupportContribution(ctx, provider, token)
	if err != nil {
		return false, err
	}

	return found, nil
}

// applySupportEvent keeps support out of the subscription ledger: it records a
// refund, or retries a pending consume. A refund revokes the supporter badge
// once the reader has no contribution left that was not refunded; a later valid
// support awards it again.
func (s *Service) applySupportEvent(ctx context.Context, txn database.Tx, provider entity.Provider, payload WebhookPayload, eventType string) error {
	token := webhookProviderSubID(payload)
	refundedUserID := ""

	if token != "" {
		contribution, found, err := s.subscriptions.FindSupportContribution(ctx, provider, token)
		if err != nil {
			return err
		}

		if found {
			if isSupportRefundEvent(eventType) {
				if err := s.subscriptions.MarkSupportContributionRefunded(ctx, provider, token); err != nil {
					return err
				}

				refundedUserID = contribution.UserID
			} else if contribution.State == entity.SupportVerified {
				productID := contribution.ProductID
				if payload.ProductID != nil && strings.TrimSpace(*payload.ProductID) != "" {
					productID = strings.TrimSpace(*payload.ProductID)
				}

				s.consumeSupport(ctx, provider, productID, token)
			}
		}
	}

	if err := txn.Commit(ctx); err != nil {
		return err
	}

	// The refund is committed before the badge is touched: the trophy store runs
	// its own transaction, and a failed revoke must never undo the refund. This
	// mirrors the award, which also runs after its commit.
	if refundedUserID != "" {
		s.revokeSupporterBadgeIfUnsupported(ctx, refundedUserID)
	}

	return nil
}

// revokeSupporterBadgeIfUnsupported removes the supporter badge once the reader
// has no contribution left that was not refunded. It never fails the caller: a
// missed revoke is logged, and a later valid support awards the badge again.
func (s *Service) revokeSupporterBadgeIfUnsupported(ctx context.Context, userID string) {
	if s.trophies == nil || userID == "" {
		return
	}

	active, err := s.subscriptions.CountActiveSupportContributions(ctx, userID)
	if err != nil {
		s.logger.WarnContext(ctx, "could not count support contributions for badge revoke",
			"user_id", userID, "error", err)

		return
	}
	if active > 0 {
		return
	}

	removed, err := s.trophies.RevokeSpecial(ctx, userID, supporterBadgeCode)
	if err != nil {
		s.logger.WarnContext(ctx, "could not revoke supporter badge", "user_id", userID, "error", err)

		return
	}

	s.logger.InfoContext(ctx, "supporter badge revoked", "user_id", userID, "removed", removed)
}

func isSupportRefundEvent(eventType string) bool {
	switch strings.ToLower(strings.TrimSpace(eventType)) {
	case "refund", "refunded", "revoked", "revoke", "expired":
		return true
	default:
		return false
	}
}

// webhookProviderSubID reads the store identity from a normalised webhook
// payload, accepting either name a delivery may use.
func webhookProviderSubID(payload WebhookPayload) string {
	if payload.ProviderSubID != nil {
		if token := strings.TrimSpace(*payload.ProviderSubID); token != "" {
			return token
		}
	}

	if payload.PurchaseToken != nil {
		return strings.TrimSpace(*payload.PurchaseToken)
	}

	return ""
}
