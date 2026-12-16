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

// UserLanguage exposes the stored language for push rendering and for the
// response fallback when Accept-Language is absent. It never creates a settings
// row; a reader without one simply has no stored preference yet.
func (s *Service) UserLanguage(ctx context.Context, userID string) (string, bool) {
	language, found, err := s.repo.FindLanguage(ctx, userID)
	if err != nil || !found {
		return "", false
	}

	return language, true
}

// UserLanguages is the batch form used by a group fan-out. It returns only
// readers that have a settings row; the rest fall back to the default.
func (s *Service) UserLanguages(ctx context.Context, userIDs []string) (map[string]string, error) {
	return s.repo.FindLanguages(ctx, userIDs)
}

// PeriodLengthDays exposes the stored haid length without creating a settings
// row. The bool is false when the reader has not chosen one.
func (s *Service) PeriodLengthDays(ctx context.Context, userID string) (int, bool, error) {
	return s.repo.FindPeriodLengthDays(ctx, userID)
}
