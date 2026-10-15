package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/subscription/entity"
)

type subscriptionRepository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) Repository {
	return &subscriptionRepository{pool: pool}
}

func (r *subscriptionRepository) FindActiveByUserID(ctx context.Context, userID string) (entity.Subscription, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.Subscription{}, false, err
	}

	row, err := generated.New(r.pool).FindActiveSubscriptionByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Subscription{}, false, nil
		}
		return entity.Subscription{}, false, err
	}

	return mapSubscription(row), true, nil
}

func (r *subscriptionRepository) FindLatestByUserID(ctx context.Context, userID string) (entity.Subscription, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.Subscription{}, false, err
	}

	row, err := generated.New(r.pool).FindLatestSubscriptionByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Subscription{}, false, nil
		}
		return entity.Subscription{}, false, err
	}

	return mapSubscription(row), true, nil
}

func (r *subscriptionRepository) UpsertByProviderSubID(ctx context.Context, subscription entity.Subscription) (entity.Subscription, error) {
	parsed, err := parseUUID(subscription.UserID)
	if err != nil {
		return entity.Subscription{}, err
	}

	row, err := generated.New(r.pool).UpsertSubscriptionByProviderSubID(ctx, generated.UpsertSubscriptionByProviderSubIDParams{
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
	})
	if err != nil {
		return entity.Subscription{}, err
	}

	return mapSubscription(row), nil
}

func (r *subscriptionRepository) FindByProviderSubID(ctx context.Context, provider entity.Provider, providerSubID string) (entity.Subscription, bool, error) {
	row, err := generated.New(r.pool).FindSubscriptionByProviderSubID(ctx, generated.FindSubscriptionByProviderSubIDParams{
		Provider:      string(provider),
		ProviderSubID: text(&providerSubID),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Subscription{}, false, nil
		}
		return entity.Subscription{}, false, err
	}

	return mapSubscription(row), true, nil
}

func (r *subscriptionRepository) FindByOriginalTransactionID(ctx context.Context, provider entity.Provider, originalTransactionID string) (entity.Subscription, bool, error) {
	row, err := generated.New(r.pool).FindSubscriptionByOriginalTransactionID(ctx, generated.FindSubscriptionByOriginalTransactionIDParams{
		Provider:              string(provider),
		OriginalTransactionID: pgtype.Text{String: originalTransactionID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Subscription{}, false, nil
		}
		return entity.Subscription{}, false, err
	}

	return mapSubscription(row), true, nil
}

func (r *subscriptionRepository) InsertEvent(ctx context.Context, event entity.SubscriptionEvent) (bool, error) {
	row, err := generated.New(r.pool).InsertSubscriptionEvent(ctx, generated.InsertSubscriptionEventParams{
		EventID:   event.EventID,
		Provider:  string(event.Provider),
		EventType: event.EventType,
		Payload:   event.Payload,
	})
	if err != nil {
		if isNoRows(err) {
			return false, nil
		}

		return false, err
	}

	return row.ID.Valid, nil
}
