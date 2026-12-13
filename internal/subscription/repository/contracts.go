package repository

import (
	"context"
	"time"

	"qurafy-services/internal/subscription/entity"
)

// Repository is the storage seam the subscription usecase depends on. The
// concrete Postgres implementation lives in this package; tests supply their own.
type Repository interface {
	// FindActiveByUserID returns the newest subscription that still grants Pro
	// (status active or grace, and not past expiry). found is false when the
	// user has never had one or it has lapsed.
	FindActiveByUserID(ctx context.Context, userID string) (entity.Subscription, bool, error)

	// FindLatestByUserID returns the most recently created subscription
	// whatever its status, so the snapshot can report an expired or refunded
	// state instead of pretending the user never subscribed.
	FindLatestByUserID(ctx context.Context, userID string) (entity.Subscription, bool, error)

	// UpsertByProviderSubID inserts or refreshes the row a provider
	// subscription id maps to, keyed on (provider, provider_sub_id).
	UpsertByProviderSubID(ctx context.Context, subscription entity.Subscription) (entity.Subscription, error)

	// FindByProviderSubID looks up the row a store transaction maps to, so a
	// webhook can resolve the reader from the ledger instead of trusting a
	// userId in the payload (SEC-WHK-1).
	FindByProviderSubID(ctx context.Context, provider entity.Provider, providerSubID string) (entity.Subscription, bool, error)

	// FindByOriginalTransactionID looks up the row by the store's stable
	// subscription identity, which survives renewals even when Play rotates the
	// purchase token.
	FindByOriginalTransactionID(ctx context.Context, provider entity.Provider, originalTransactionID string) (entity.Subscription, bool, error)

	// HasUsedTrial reports whether any of the reader's subscriptions ever
	// started a free trial. The fact is sticky on the row, so a renewal cannot
	// make the reader eligible again.
	HasUsedTrial(ctx context.Context, userID string) (bool, error)

	// HasPurchases reports whether the reader has any subscription row or
	// receipt check, whatever its status. The app uses it to decide whether a
	// restore call is worth making.
	HasPurchases(ctx context.Context, userID string) (bool, error)

	// UpsertSupportContribution records a Dukungan Qurafy purchase once. It
	// refuses to move the purchase to another reader.
	UpsertSupportContribution(ctx context.Context, contribution entity.SupportContribution) (entity.SupportContribution, error)

	// FindSupportContribution looks up a support purchase by its store identity.
	FindSupportContribution(ctx context.Context, provider entity.Provider, providerSubID string) (entity.SupportContribution, bool, error)

	// MarkSupportContributionConsumed records a successful store consume.
	MarkSupportContributionConsumed(ctx context.Context, provider entity.Provider, providerSubID string) error

	// RecordSupportConsumeAttempt counts a failed consume and returns the new
	// attempt count, so the log line can show how many retries already happened.
	RecordSupportConsumeAttempt(ctx context.Context, provider entity.Provider, providerSubID string) (int, error)

	// CountActiveSupportContributions counts the reader's contributions that were
	// not refunded. Zero means a revoked supporter badge must not be re-awarded.
	CountActiveSupportContributions(ctx context.Context, userID string) (int, error)

	// MarkSupportContributionRefunded records a voided support purchase.
	MarkSupportContributionRefunded(ctx context.Context, provider entity.Provider, providerSubID string) error

	// InsertEvent records an external event id exactly once and reports whether
	// it was new. A duplicate is not an error: it is how webhook replay is
	// absorbed.
	InsertEvent(ctx context.Context, event entity.SubscriptionEvent) (bool, error)

	// ListEventsByUserID returns the reader's billing timeline newest first.
	// Rows without a user (events the ledger could not match) are never
	// returned, so one reader's history cannot leak into another's.
	ListEventsByUserID(ctx context.Context, userID string, limit int) ([]entity.SubscriptionEvent, error)
}

// SubscriptionTx is the transaction-scoped view of the same writes. The webhook
// path runs through it so the event row and the subscription row commit
// together; a partial write would strand a paid reader on the free tier,
// because the replay would be absorbed as a duplicate event.
//
// The client-verify path also runs through it: the verification row and the
// entitlement row must land together, or a repeated verify would look new.
type SubscriptionTx interface {
	InsertEvent(ctx context.Context, event entity.SubscriptionEvent) (bool, error)
	// SetEventState records the state an event left behind. It runs in the same
	// transaction as the event row, so the timeline cannot show an event whose
	// subscription write rolled back.
	SetEventState(ctx context.Context, eventID string, status entity.Status, expiresAt *time.Time, environment string) error
	// ClaimPurchaseEventUser fills the reader on a canonical purchase event that
	// a webhook recorded before the subscription existed. It only touches a
	// purchase row that still has no owner.
	ClaimPurchaseEventUser(ctx context.Context, eventID, userID string) error
	UpsertByProviderSubID(ctx context.Context, subscription entity.Subscription) (entity.Subscription, error)
	// Insert writes a brand-new subscription row. It is used by an operator
	// grant, which carries no provider subscription id and so cannot key on
	// (provider, provider_sub_id).
	Insert(ctx context.Context, subscription entity.Subscription) (entity.Subscription, error)
	// InsertVerification records one client receipt check. inserted is false
	// when the same (provider, transaction_id, environment) was already seen,
	// which is how a repeated verify is absorbed rather than paid twice.
	InsertVerification(ctx context.Context, verification entity.IAPVerification) (bool, error)
}
