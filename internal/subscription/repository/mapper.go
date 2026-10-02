package repository

import (
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/subscription/entity"
)

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func mapSubscription(row generated.Subscription) entity.Subscription {
	var providerSubID *string
	if row.ProviderSubID.Valid {
		providerSubID = &row.ProviderSubID.String
	}

	var expiresAt *time.Time
	if row.ExpiresAt.Valid {
		value := row.ExpiresAt.Time
		expiresAt = &value
	}

	return entity.Subscription{
		ID:                uuid.UUID(row.ID.Bytes).String(),
		UserID:            uuid.UUID(row.UserID.Bytes).String(),
		Tier:              entity.Tier(row.Tier),
		Status:            entity.Status(row.Status),
		Provider:          entity.Provider(row.Provider),
		ProviderSubID:     providerSubID,
		StartedAt:         row.StartedAt.Time,
		ExpiresAt:         expiresAt,
		CancelAtPeriodEnd: row.CancelAtPeriodEnd,
		Environment:       row.Environment,
		CreatedAt:         row.CreatedAt.Time,
		UpdatedAt:         row.UpdatedAt.Time,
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
