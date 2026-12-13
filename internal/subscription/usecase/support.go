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
	token := ""
	if storeID := providerSubID(receipt); storeID != nil {
		token = *storeID
	}
	if token == "" {
		return freeEntitlements(), apperror.WithMessage(apperror.ErrInvalidRequest, "purchase token is required")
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

	if contribution.State != entity.SupportRefunded {
		// The badge comes before the consume: the reader paid either way, and a
		// failed consume must not hide the thank-you.
		s.awardSupporterBadge(ctx, userID)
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

func (s *Service) awardSupporterBadge(ctx context.Context, userID string) {
	if s.trophies == nil || userID == "" {
		return
	}

	if _, err := s.trophies.AwardSpecial(ctx, userID, supporterBadgeCode); err != nil {
		s.logger.WarnContext(ctx, "could not award supporter badge", "user_id", userID, "error", err)
	}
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
	if err != nil {
		s.logger.WarnContext(ctx, "support consume failed; will retry", "provider", provider, "product_id", productID)

		if recordErr := s.subscriptions.RecordSupportConsumeAttempt(ctx, provider, token); recordErr != nil {
			s.logger.WarnContext(ctx, "could not record support consume attempt", "provider", provider, "error", recordErr)
		}

		return
	}

	if err := s.subscriptions.MarkSupportContributionConsumed(ctx, provider, token); err != nil {
		s.logger.WarnContext(ctx, "could not mark support contribution consumed", "provider", provider, "error", err)
	}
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
// refund, or retries a pending consume. The badge is never taken back.
func (s *Service) applySupportEvent(ctx context.Context, txn database.Tx, provider entity.Provider, payload WebhookPayload, eventType string) error {
	token := webhookProviderSubID(payload)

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
			} else if contribution.State == entity.SupportVerified {
				productID := contribution.ProductID
				if payload.ProductID != nil && strings.TrimSpace(*payload.ProductID) != "" {
					productID = strings.TrimSpace(*payload.ProductID)
				}

				s.consumeSupport(ctx, provider, productID, token)
			}
		}
	}

	return txn.Commit(ctx)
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
