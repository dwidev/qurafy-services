package repository

import (
	"context"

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

	// InsertEvent records an external event id exactly once and reports whether
	// it was new. A duplicate is not an error: it is how webhook replay is
	// absorbed.
	InsertEvent(ctx context.Context, event entity.SubscriptionEvent) (bool, error)
}
