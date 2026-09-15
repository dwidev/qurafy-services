package usecase

import (
	"context"

	"qurafy-services/internal/settings/entity"
	"qurafy-services/pkg/apperror"
)

type UpdateSettingsInput struct {
	UserID              string
	Theme               *string
	ReaderMode          *string
	ArabicFontSize      *int
	ArabicFontFamily    *string
	RecitationID        *int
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

	if input.ArabicFontFamily != nil {
		if *input.ArabicFontFamily != "scheherazade" &&
			*input.ArabicFontFamily != "uthmanic" &&
			*input.ArabicFontFamily != "indopak" &&
			*input.ArabicFontFamily != "amiri" {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "arabic_font_family must be scheherazade, uthmanic, indopak, or amiri")
		}
		current.ArabicFontFamily = *input.ArabicFontFamily
	}

	if input.RecitationID != nil {
		if *input.RecitationID <= 0 {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "recitation_id must be a positive integer")
		}
		current.RecitationID = *input.RecitationID
	}

	if input.ShowTranslation != nil {
		current.ShowTranslation = *input.ShowTranslation
	}

	if input.ShowTransliteration != nil {
		current.ShowTransliteration = *input.ShowTransliteration
	}

	return s.repo.Upsert(ctx, current)
}
