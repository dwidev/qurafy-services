package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
)

type timezoneRepository struct {
	pool *pgxpool.Pool
}

func NewTimezoneRepository(pool *pgxpool.Pool) TimezoneRepository {
	return &timezoneRepository{pool: pool}
}

func (r *timezoneRepository) GetTimezone(ctx context.Context, userID string) (string, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return "", err
	}

	tz, err := generated.New(r.pool).GetUserTimezone(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}

	return tz, nil
}

func (r *timezoneRepository) UpdateTimezone(ctx context.Context, userID, timezone string) (string, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return "", err
	}

	return generated.New(r.pool).UpdateUserTimezone(ctx, generated.UpdateUserTimezoneParams{
		ID:       parsed,
		Timezone: timezone,
	})
}

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

// ErrNotFound is returned when the user row does not exist.
var ErrNotFound = errors.New("user not found")
