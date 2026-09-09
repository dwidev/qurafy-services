package repository

import (
	"context"

	"qurafy-services/internal/settings/entity"
)

type SettingsRepository interface {
	FindByUserID(ctx context.Context, userID string) (entity.UserSettings, bool, error)
	Upsert(ctx context.Context, settings entity.UserSettings) (entity.UserSettings, error)
}
