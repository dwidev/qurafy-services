package usecase

import (
	"context"
	"strings"

	"qurafy-services/pkg/i18n"
	"qurafy-services/pkg/push"
)

// reasonGrace is the one entitlement reason the reader sees. Every other reason
// is data-only: the app refreshes its tier without interrupting anyone.
const reasonGrace = "grace"

// Entitlement payload keys. The app reads these to refresh and dedupe, so they
// are part of the push contract and carry no purchase or account detail.
const (
	entitlementDataType = "entitlement"
)

// RenderSubscriptionGrace is the only visible copy for a billing state. It is
// neutral: it names the payment that is waiting, states that Pro is still open,
// and leaves the decision to the reader without a discount or a nudge.
func RenderSubscriptionGrace(locale i18n.Locale) Message {
	return Message{
		Title: i18n.T(locale, "subscription.grace.title"),
		Body:  i18n.T(locale, "subscription.grace.body"),
	}
}

// NotifyEntitlement tells one reader's devices that their subscription state
// changed. It runs after the webhook transaction has committed and the
// entitlement cache has been dropped, so the app's follow-up read cannot see
// the old tier.
//
// Only grace is shown; the rest are silent refreshes. A missing sender or token
// registry is a deployment without push, not an error. Delivery failures are
// returned for the caller to log: the webhook must not fail because a push did.
func (s *Service) NotifyEntitlement(ctx context.Context, userID, reason, eventID string) error {
	userID = strings.TrimSpace(userID)
	reason = strings.TrimSpace(reason)
	if userID == "" || reason == "" || s.sender == nil || s.devices == nil {
		return nil
	}

	tokensByUser, err := s.devices.ActiveTokensForUsers(ctx, []string{userID})
	if err != nil {
		return err
	}

	tokens := tokensByUser[userID]
	if len(tokens) == 0 {
		return nil
	}

	message := push.Message{
		Data: map[string]string{
			"type":    entitlementDataType,
			"reason":  reason,
			"eventId": strings.TrimSpace(eventID),
		},
		Tokens:    tokens,
		ChannelID: push.ChannelSubscription,
	}

	if reason == reasonGrace {
		copied := RenderSubscriptionGrace(s.localeFor(ctx, userID))
		message.Title = copied.Title
		message.Body = copied.Body
	} else {
		message.Silent = true
	}

	result, err := s.sender.Send(ctx, message)
	if err != nil {
		return err
	}

	if len(result.StaleTokens) > 0 {
		_ = s.devices.InvalidateTokens(ctx, result.StaleTokens)
	}

	return nil
}
