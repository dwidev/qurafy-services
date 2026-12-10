package repository

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/subscription/entity"
)

// isNoRows reports whether an error is pgx's "no rows" sentinel. It is shared so
// the pool-backed and transaction-backed writers agree on how an absorbed
// ON CONFLICT DO NOTHING is recognised.
func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

// optionalUUID lets a nullable owner column stay NULL instead of failing the
// write: an event the ledger could not match to a reader is still recorded.
func optionalUUID(value string) (pgtype.UUID, error) {
	if value == "" {
		return pgtype.UUID{}, nil
	}
	return parseUUID(value)
}

func mapSubscription(row generated.Subscription) entity.Subscription {
	var providerSubID *string
	if row.ProviderSubID.Valid {
		providerSubID = &row.ProviderSubID.String
	}

	var originalTransactionID *string
	if row.OriginalTransactionID.Valid {
		originalTransactionID = &row.OriginalTransactionID.String
	}

	var linkedPurchaseToken *string
	if row.LinkedPurchaseToken.Valid {
		linkedPurchaseToken = &row.LinkedPurchaseToken.String
	}

	var lastVerifiedAt *time.Time
	if row.LastVerifiedAt.Valid {
		value := row.LastVerifiedAt.Time
		lastVerifiedAt = &value
	}

	var expiresAt *time.Time
	if row.ExpiresAt.Valid {
		value := row.ExpiresAt.Time
		expiresAt = &value
	}

	productID := ""
	if row.ProductID.Valid {
		productID = row.ProductID.String
	}

	var trialStartedAt *time.Time
	if row.TrialStartedAt.Valid {
		value := row.TrialStartedAt.Time
		trialStartedAt = &value
	}

	return entity.Subscription{
		ID:                    uuid.UUID(row.ID.Bytes).String(),
		UserID:                uuid.UUID(row.UserID.Bytes).String(),
		Tier:                  entity.Tier(row.Tier),
		Status:                entity.Status(row.Status),
		Provider:              entity.Provider(row.Provider),
		ProviderSubID:         providerSubID,
		OriginalTransactionID: originalTransactionID,
		LinkedPurchaseToken:   linkedPurchaseToken,
		LastVerifiedAt:        lastVerifiedAt,
		StartedAt:             row.StartedAt.Time,
		ExpiresAt:             expiresAt,
		CancelAtPeriodEnd:     row.CancelAtPeriodEnd,
		Environment:           row.Environment,
		ProductID:             productID,
		TrialStartedAt:        trialStartedAt,
		CreatedAt:             row.CreatedAt.Time,
		UpdatedAt:             row.UpdatedAt.Time,
	}
}

func text(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func timestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

// nullableText stores "" as SQL NULL, so an unknown SKU is absent rather than an
// empty string the client would have to special-case.
func nullableText(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}
