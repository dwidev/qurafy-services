package repository

import (
	"context"

	"qurafy-services/internal/settings/entity"
)

type SettingsRepository interface {
	FindByUserID(ctx context.Context, userID string) (entity.UserSettings, bool, error)
	Upsert(ctx context.Context, settings entity.UserSettings) (entity.UserSettings, error)
	// FindLanguage reads only the stored language, creating nothing. Push and
	// the response fallback need it without loading the whole settings row.
	FindLanguage(ctx context.Context, userID string) (string, bool, error)
	// FindLanguages is the batch form for a group fan-out: one query for every
	// recipient, never one per recipient.
	FindLanguages(ctx context.Context, userIDs []string) (map[string]string, error)
	// FindPeriodLengthDays reads the stored haid length (3-10) without creating a
	// row; false means unset, so the caller falls back to its default.
	FindPeriodLengthDays(ctx context.Context, userID string) (int, bool, error)
}
