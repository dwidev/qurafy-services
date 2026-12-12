package repository

import (
	"context"
	"time"

	"qurafy-services/db/generated"
	"qurafy-services/internal/subscription/entity"
)

// subscriptionTx runs the webhook's two writes on a single connection so they
// commit or roll back together. Without this, an event row could be recorded
// while its subscription row never landed, and the retry would be swallowed as
// a duplicate — leaving a paying reader on the free tier forever.
type subscriptionTx struct {
	tx generated.DBTX
}

func NewSubscriptionTx(tx generated.DBTX) SubscriptionTx {
	return &subscriptionTx{tx: tx}
}

func (t *subscriptionTx) InsertEvent(ctx context.Context, event entity.SubscriptionEvent) (bool, error) {
	userID, err := optionalUUID(event.UserID)
	if err != nil {
		return false, err
	}

	row, err := generated.New(t.tx).InsertSubscriptionEvent(ctx, generated.InsertSubscriptionEventParams{
		EventID:   event.EventID,
		Provider:  string(event.Provider),
		EventType: event.EventType,
		Payload:   event.Payload,
		UserID:    userID,
		ProductID: nullableText(event.ProductID),
	})
	if err != nil {
		if isNoRows(err) {
			return false, nil
		}

		return false, err
	}

	return row.ID.Valid, nil
}

func (t *subscriptionTx) SetEventState(ctx context.Context, eventID string, status entity.Status, expiresAt *time.Time, environment string) error {
	return generated.New(t.tx).SetSubscriptionEventState(ctx, generated.SetSubscriptionEventStateParams{
		EventID:     eventID,
		Status:      nullableText(string(status)),
		ExpiresAt:   timestamptz(expiresAt),
		Environment: nullableText(environment),
	})
}

func (t *subscriptionTx) ClaimPurchaseEventUser(ctx context.Context, eventID, userID string) error {
	parsed, err := parseUUID(userID)
	if err != nil {
		return err
	}

	return generated.New(t.tx).ClaimPurchaseEventUser(ctx, generated.ClaimPurchaseEventUserParams{
		EventID: eventID,
		UserID:  parsed,
	})
}

func (t *subscriptionTx) UpsertByProviderSubID(ctx context.Context, subscription entity.Subscription) (entity.Subscription, error) {
	parsed, err := parseUUID(subscription.UserID)
	if err != nil {
		return entity.Subscription{}, err
	}

	row, err := generated.New(t.tx).UpsertSubscriptionByProviderSubID(ctx, generated.UpsertSubscriptionByProviderSubIDParams{
		UserID:                parsed,
		Tier:                  string(subscription.Tier),
		Status:                string(subscription.Status),
		Provider:              string(subscription.Provider),
		ProviderSubID:         text(subscription.ProviderSubID),
		OriginalTransactionID: text(subscription.OriginalTransactionID),
		LinkedPurchaseToken:   text(subscription.LinkedPurchaseToken),
		LastVerifiedAt:        timestamptz(subscription.LastVerifiedAt),
		StartedAt:             timestamptz(&subscription.StartedAt),
		ExpiresAt:             timestamptz(subscription.ExpiresAt),
		CancelAtPeriodEnd:     subscription.CancelAtPeriodEnd,
		Environment:           subscription.Environment,
		ProductID:             nullableText(subscription.ProductID),
		TrialStartedAt:        timestamptz(subscription.TrialStartedAt),
	})
	if err != nil {
		if isNoRows(err) {
			return entity.Subscription{}, entity.ErrSubscriptionOwnedByOther
		}

		return entity.Subscription{}, err
	}

	return mapSubscription(row), nil
}

func (t *subscriptionTx) Insert(ctx context.Context, subscription entity.Subscription) (entity.Subscription, error) {
	parsed, err := parseUUID(subscription.UserID)
	if err != nil {
		return entity.Subscription{}, err
	}

	row, err := generated.New(t.tx).InsertSubscription(ctx, generated.InsertSubscriptionParams{
		UserID:                parsed,
		Tier:                  string(subscription.Tier),
		Status:                string(subscription.Status),
		Provider:              string(subscription.Provider),
		ProviderSubID:         text(subscription.ProviderSubID),
		OriginalTransactionID: text(subscription.OriginalTransactionID),
		LinkedPurchaseToken:   text(subscription.LinkedPurchaseToken),
		LastVerifiedAt:        timestamptz(subscription.LastVerifiedAt),
		StartedAt:             timestamptz(&subscription.StartedAt),
		ExpiresAt:             timestamptz(subscription.ExpiresAt),
		CancelAtPeriodEnd:     subscription.CancelAtPeriodEnd,
		Environment:           subscription.Environment,
		ProductID:             nullableText(subscription.ProductID),
		TrialStartedAt:        timestamptz(subscription.TrialStartedAt),
	})
	if err != nil {
		return entity.Subscription{}, err
	}

	return mapSubscription(row), nil
}

func (t *subscriptionTx) InsertVerification(ctx context.Context, verification entity.IAPVerification) (bool, error) {
	parsed, err := parseUUID(verification.UserID)
	if err != nil {
		return false, err
	}

	row, err := generated.New(t.tx).InsertIAPVerification(ctx, generated.InsertIAPVerificationParams{
		UserID:        parsed,
		Provider:      string(verification.Provider),
		ProviderSubID: text(verification.ProviderSubID),
		TransactionID: verification.TransactionID,
		Environment:   verification.Environment,
		Status:        string(verification.Status),
		RequestHash:   verification.RequestHash,
	})
	if err != nil {
		if isNoRows(err) {
			return false, nil
		}

		return false, err
	}

	return row.ID.Valid, nil
}
