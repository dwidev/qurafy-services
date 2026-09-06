package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"qurafy-services/internal/settings/entity"
	"qurafy-services/internal/settings/repository"
	"qurafy-services/pkg/apperror"
)

type Service struct {
	repo repository.SettingsRepository
}

func New(repo repository.SettingsRepository) *Service {
	return &Service{repo: repo}
}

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

type UpdateSettingsInput struct {
	UserID              string
	Theme               *string
	ReaderMode          *string
	ArabicFontSize      *int
	ShowTranslation     *bool
	ShowTransliteration *bool
}

func (s *Service) UpdateSettings(ctx context.Context, input UpdateSettingsInput) (entity.UserSettings, error) {
	if input.UserID == "" {
		return entity.UserSettings{}, apperror.ErrInvalidRequest
	}

	current, err := s.GetSettings(ctx, input.UserID)
	if err != nil {
		return entity.UserSettings{}, err
	}

	if input.Theme != nil {
		if *input.Theme != "light" && *input.Theme != "dark" && *input.Theme != "system" {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "theme must be light, dark, or system")
		}
		current.Theme = *input.Theme
	}

	if input.ReaderMode != nil {
		if *input.ReaderMode != "verse" && *input.ReaderMode != "mushaf" {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reader_mode must be verse or mushaf")
		}
		current.ReaderMode = *input.ReaderMode
	}

	if input.ArabicFontSize != nil {
		if *input.ArabicFontSize <= 0 || *input.ArabicFontSize > 10 {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "arabic_font_size must be between 1 and 10")
		}
		current.ArabicFontSize = *input.ArabicFontSize
	}

	if input.ShowTranslation != nil {
		current.ShowTranslation = *input.ShowTranslation
	}

	if input.ShowTransliteration != nil {
		current.ShowTransliteration = *input.ShowTransliteration
	}

	return s.repo.Upsert(ctx, current)
}
