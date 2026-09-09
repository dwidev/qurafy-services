package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"qurafy-services/internal/settings/entity"
	"qurafy-services/pkg/apperror"
)

func (s *Service) GetSettings(ctx context.Context, userID string) (entity.UserSettings, error) {
	if userID == "" {
		return entity.UserSettings{}, apperror.ErrInvalidRequest
	}

	settings, found, err := s.repo.FindByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			defaults := entity.DefaultSettings(userID)
			saved, createErr := s.repo.Upsert(ctx, defaults)
			if createErr != nil {
				return entity.UserSettings{}, fmt.Errorf("create default settings: %w", createErr)
			}
			return saved, nil
		}
		return entity.UserSettings{}, err
	}

	if !found {
		defaults := entity.DefaultSettings(userID)
		return s.repo.Upsert(ctx, defaults)
	}

	return settings, nil
}
