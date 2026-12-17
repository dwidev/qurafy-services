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
	// Gender/DailyTargetMinutes set a value; Clear* removes it (PATCH null).
	Gender                     *string
	ClearGender                bool
	DailyTargetMinutes         *int
	ClearDailyTargetMinutes    bool
	HaidEnabled                *bool
	HaidQuranNotice            *bool
	PeriodLengthDays           *int
	ClearPeriodLengthDays      bool
	ProfileOnboardingCompleted *bool
}

func (s *Service) UpdateSettings(ctx context.Context, input UpdateSettingsInput) (entity.UserSettings, error) {
	if input.UserID == "" {
		return entity.UserSettings{}, apperror.ErrInvalidRequest
	}

	current, err := s.getRawSettings(ctx, input.UserID)
	if err != nil {
		return entity.UserSettings{}, err
	}

	var tier *entitlement.Tier
	resolveTier := func() (entitlement.Tier, error) {
		if tier != nil {
			return *tier, nil
		}
		resolved, err := s.tiers.Tier(ctx, input.UserID)
		if err != nil {
			return "", err
		}
		tier = &resolved
		return resolved, nil
	}

	// Downgraded reader: bring the stored Pro theme back to the Free default so
	// it does not poison the rest of the settings (and later PATCHes) with 422.
	previousProTheme := ""
	if entity.IsProMushafTheme(current.MushafTheme) {
		resolved, err := resolveTier()
		if err != nil {
			return entity.UserSettings{}, err
		}
		if resolved != entitlement.TierPro {
			previousProTheme = current.MushafTheme
			current.MushafTheme = entity.MushafThemeClassic
		}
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

	if input.Gender != nil {
		if !entity.IsValidGender(*input.Gender) {
			return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "gender must be male or female")
		}
	}

	if input.DailyTargetMinutes != nil && !entity.IsValidDailyTargetMinutes(*input.DailyTargetMinutes) {
		return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "dailyTargetMinutes must be between 5 and 240")
	}

	if input.ClearGender {
		current.Gender = nil
	} else if input.Gender != nil {
		value := *input.Gender
		current.Gender = &value
	}

	if input.ClearDailyTargetMinutes {
		current.DailyTargetMinutes = nil
	} else if input.DailyTargetMinutes != nil {
		value := *input.DailyTargetMinutes
		current.DailyTargetMinutes = &value
	}

	if input.HaidEnabled != nil {
		current.HaidEnabled = *input.HaidEnabled
	}

	if input.HaidQuranNotice != nil {
		current.HaidQuranNotice = *input.HaidQuranNotice
	}

	if input.ProfileOnboardingCompleted != nil {
		current.ProfileOnboardingCompleted = *input.ProfileOnboardingCompleted
	}

	if input.PeriodLengthDays != nil && !entity.IsValidPeriodLengthDays(*input.PeriodLengthDays) {
		return entity.UserSettings{}, apperror.WithMessage(apperror.ErrInvalidRequest, "periodLengthDays must be between 3 and 10")
	}

	if input.ClearPeriodLengthDays {
		current.PeriodLengthDays = nil
	} else if input.PeriodLengthDays != nil {
		value := *input.PeriodLengthDays
		current.PeriodLengthDays = &value
	}

	if input.MushafTheme != nil {
		if !entity.IsValidMushafTheme(*input.MushafTheme) {
			return entity.UserSettings{}, apperror.WithMessage(
				apperror.ErrInvalidRequest,
				"mushafTheme must be classic, zaitun, krem, gading, sutra, zamrud, marun, or nila",
			)
		}

		if entity.IsProMushafTheme(*input.MushafTheme) {
			resolved, err := resolveTier()
			if err != nil {
				return entity.UserSettings{}, err
			}

			if resolved != entitlement.TierPro {
				// A stale client sending back the Pro theme it had before the
				// downgrade is treated as "keep the Free default", not a new
				// Pro request. Picking another Pro theme still fails with 422.
				if previousProTheme == "" || *input.MushafTheme != previousProTheme {
					return entity.UserSettings{}, apperror.ErrMushafThemeProRequired
				}
			} else {
				current.MushafTheme = *input.MushafTheme
			}
		} else {
			current.MushafTheme = *input.MushafTheme
		}
	}

	updated, err := s.repo.Upsert(ctx, current)
	if err != nil {
		return entity.UserSettings{}, err
	}

	// The analytics snapshot caches the daily target, so a settings change must
	// drop it or the chart line would stay put for up to an hour.
	if s.analyticsCache != nil {
		_ = s.analyticsCache.InvalidateAnalytics(ctx, input.UserID)
	}

	return updated, nil
}
