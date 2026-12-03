package usecase

import (
	"context"

	"qurafy-services/internal/settings/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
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
	ShowTajweed         *bool
	MushafTheme         *string
	Language            *string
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
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "readerMode must be verse or mushaf")
		}
		current.ReaderMode = *input.ReaderMode
	}

	if input.ArabicFontSize != nil {
		if *input.ArabicFontSize < 24 || *input.ArabicFontSize > 52 {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "arabicFontSize must be between 24 and 52")
		}
		current.ArabicFontSize = *input.ArabicFontSize
	}

	if input.ArabicFontFamily != nil {
		if *input.ArabicFontFamily != "scheherazade" &&
			*input.ArabicFontFamily != "uthmanic" &&
			*input.ArabicFontFamily != "indopak" &&
			*input.ArabicFontFamily != "amiri" {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "arabicFontFamily must be scheherazade, uthmanic, indopak, or amiri")
		}
		current.ArabicFontFamily = *input.ArabicFontFamily
	}

	if input.RecitationID != nil {
		if *input.RecitationID <= 0 {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "recitationId must be a positive integer")
		}
		current.RecitationID = *input.RecitationID
	}

	if input.ShowTranslation != nil {
		current.ShowTranslation = *input.ShowTranslation
	}

	if input.ShowTransliteration != nil {
		current.ShowTransliteration = *input.ShowTransliteration
	}

	if input.ShowTajweed != nil {
		current.ShowTajweed = *input.ShowTajweed
	}

	if input.Language != nil {
		if !entity.IsValidLanguage(*input.Language) {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "language must be id or en")
		}
		current.Language = *input.Language
	}

	if input.MushafTheme != nil {
		if !entity.IsValidMushafTheme(*input.MushafTheme) {
			return entity.UserSettings{}, apperror.WithMessage(
				apperror.ErrInvalidRequest,
				"mushafTheme must be classic, zaitun, krem, gading, sutra, zamrud, marun, or nila",
			)
		}

		if entity.IsProMushafTheme(*input.MushafTheme) {
			tier, err := s.tiers.Tier(ctx, input.UserID)
			if err != nil {
				return entity.UserSettings{}, err
			}

			if tier != entitlement.TierPro {
				return entity.UserSettings{}, apperror.ErrMushafThemeProRequired
			}
		}

		current.MushafTheme = *input.MushafTheme
	}

	return s.repo.Upsert(ctx, current)
}
