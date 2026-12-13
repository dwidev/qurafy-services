package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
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

func (r *subscriptionRepository) HasUsedTrial(ctx context.Context, userID string) (bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	return generated.New(r.pool).HasSubscriptionTrialStarted(ctx, parsed)
}

func (r *subscriptionRepository) HasPurchases(ctx context.Context, userID string) (bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return false, err
	}

	found, err := generated.New(r.pool).HasUserPurchases(ctx, parsed)
	if err != nil {
		return false, err
	}

	return found.Bool, nil
}

func (r *subscriptionRepository) InsertEvent(ctx context.Context, event entity.SubscriptionEvent) (bool, error) {
	userID, err := optionalUUID(event.UserID)
	if err != nil {
		return false, err
	}

	row, err := generated.New(r.pool).InsertSubscriptionEvent(ctx, generated.InsertSubscriptionEventParams{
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

func (r *subscriptionRepository) ListEventsByUserID(ctx context.Context, userID string, limit int) ([]entity.SubscriptionEvent, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	rows, err := generated.New(r.pool).ListSubscriptionEventsByUserID(ctx, generated.ListSubscriptionEventsByUserIDParams{
		UserID:   parsed,
		RowLimit: int64(limit),
	})
	if err != nil {
		return nil, err
	}

	events := make([]entity.SubscriptionEvent, 0, len(rows))
	for _, row := range rows {
		event := entity.SubscriptionEvent{
			EventID:     row.EventID,
			Provider:    entity.Provider(row.Provider),
			EventType:   row.EventType,
			ProcessedAt: row.ProcessedAt.Time,
		}
		if row.ProductID.Valid {
			event.ProductID = row.ProductID.String
		}
		if row.Status.Valid {
			event.Status = entity.Status(row.Status.String)
		}
		if row.ExpiresAt.Valid {
			expiresAt := row.ExpiresAt.Time
			event.ExpiresAt = &expiresAt
		}
		if row.Environment.Valid {
			event.Environment = row.Environment.String
		}
		events = append(events, event)
	}

	return events, nil
}

func (r *subscriptionRepository) UpsertSupportContribution(ctx context.Context, contribution entity.SupportContribution) (entity.SupportContribution, error) {
	parsed, err := parseUUID(contribution.UserID)
	if err != nil {
		return entity.SupportContribution{}, err
	}

	row, err := generated.New(r.pool).UpsertSupportContribution(ctx, generated.UpsertSupportContributionParams{
		UserID:        parsed,
		Provider:      string(contribution.Provider),
		ProviderSubID: contribution.ProviderSubID,
		ProductID:     contribution.ProductID,
	})
	if err != nil {
		if isNoRows(err) {
			return entity.SupportContribution{}, entity.ErrSupportOwnedByOther
		}

		return entity.SupportContribution{}, err
	}

	return mapSupportContribution(row), nil
}

func (r *subscriptionRepository) FindSupportContribution(ctx context.Context, provider entity.Provider, providerSubID string) (entity.SupportContribution, bool, error) {
	row, err := generated.New(r.pool).FindSupportContribution(ctx, generated.FindSupportContributionParams{
		Provider:      string(provider),
		ProviderSubID: providerSubID,
	})
	if err != nil {
		if isNoRows(err) {
			return entity.SupportContribution{}, false, nil
		}

		return entity.SupportContribution{}, false, err
	}

	return mapSupportContribution(row), true, nil
}

func (r *subscriptionRepository) MarkSupportContributionConsumed(ctx context.Context, provider entity.Provider, providerSubID string) error {
	return generated.New(r.pool).MarkSupportContributionConsumed(ctx, generated.MarkSupportContributionConsumedParams{
		Provider:      string(provider),
		ProviderSubID: providerSubID,
	})
}

func (r *subscriptionRepository) RecordSupportConsumeAttempt(ctx context.Context, provider entity.Provider, providerSubID string) (int, error) {
	attempts, err := generated.New(r.pool).RecordSupportConsumeAttempt(ctx, generated.RecordSupportConsumeAttemptParams{
		Provider:      string(provider),
		ProviderSubID: providerSubID,
	})
	if err != nil {
		if isNoRows(err) {
			// The row moved on (consumed/refunded): there is no attempt to count.
			return 0, nil
		}

		return 0, err
	}

	return int(attempts), nil
}

func (r *subscriptionRepository) MarkSupportContributionRefunded(ctx context.Context, provider entity.Provider, providerSubID string) error {
	return generated.New(r.pool).MarkSupportContributionRefunded(ctx, generated.MarkSupportContributionRefundedParams{
		Provider:      string(provider),
		ProviderSubID: providerSubID,
	})
}

func mapSupportContribution(row generated.SupportContribution) entity.SupportContribution {
	return entity.SupportContribution{
		ID:              uuid.UUID(row.ID.Bytes).String(),
		UserID:          uuid.UUID(row.UserID.Bytes).String(),
		Provider:        entity.Provider(row.Provider),
		ProviderSubID:   row.ProviderSubID,
		ProductID:       row.ProductID,
		State:           entity.SupportState(row.State),
		ConsumeAttempts: int(row.ConsumeAttempts),
		CreatedAt:       row.CreatedAt.Time,
		UpdatedAt:       row.UpdatedAt.Time,
	}
}

func (r *subscriptionRepository) CountActiveSupportContributions(ctx context.Context, userID string) (int, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, err
	}

	count, err := generated.New(r.pool).CountActiveSupportContributions(ctx, parsed)
	if err != nil {
		return 0, err
	}

	return int(count), nil
}
