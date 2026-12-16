package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"qurafy-services/db/generated"
	"qurafy-services/internal/settings/entity"
)

type settingsRepository struct {
	pool *pgxpool.Pool
}

func NewSettingsRepository(pool *pgxpool.Pool) SettingsRepository {
	return &settingsRepository{pool: pool}
}

func (r *settingsRepository) FindByUserID(ctx context.Context, userID string) (entity.UserSettings, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return entity.UserSettings{}, false, err
	}

	row, err := generated.New(r.pool).FindUserSettingsByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.UserSettings{}, false, nil
		}
		return entity.UserSettings{}, false, err
	}

	return mapSettings(row), true, nil
}

func (r *settingsRepository) Upsert(ctx context.Context, settings entity.UserSettings) (entity.UserSettings, error) {
	parsed, err := parseUUID(settings.UserID)
	if err != nil {
		return entity.UserSettings{}, err
	}

	row, err := generated.New(r.pool).UpsertUserSettings(ctx, generated.UpsertUserSettingsParams{
		UserID:                     parsed,
		Theme:                      settings.Theme,
		ReaderMode:                 settings.ReaderMode,
		ArabicFontSize:             int32(settings.ArabicFontSize),
		ArabicFontFamily:           settings.ArabicFontFamily,
		RecitationID:               int32(settings.RecitationID),
		ShowTranslation:            settings.ShowTranslation,
		ShowTransliteration:        settings.ShowTransliteration,
		ShowTajweed:                settings.ShowTajweed,
		MushafTheme:                settings.MushafTheme,
		Language:                   settings.Language,
		Gender:                     nullableText(settings.Gender),
		DailyTargetMinutes:         nullableInt2(settings.DailyTargetMinutes),
		HaidEnabled:                settings.HaidEnabled,
		HaidQuranNotice:            settings.HaidQuranNotice,
		PeriodLengthDays:           nullableInt2(settings.PeriodLengthDays),
		ProfileOnboardingCompleted: settings.ProfileOnboardingCompleted,
	})
	if err != nil {
		return entity.UserSettings{}, err
	}

	return mapSettings(row), nil
}

func parseUUID(value string) (pgtype.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func nullableText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func nullableInt2(value *int) pgtype.Int2 {
	if value == nil {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: int16(*value), Valid: true}
}

func mapSettings(row generated.UserSetting) entity.UserSettings {
	var gender *string
	if row.Gender.Valid {
		value := row.Gender.String
		gender = &value
	}

	var dailyTargetMinutes *int
	if row.DailyTargetMinutes.Valid {
		value := int(row.DailyTargetMinutes.Int16)
		dailyTargetMinutes = &value
	}

	var periodLengthDays *int
	if row.PeriodLengthDays.Valid {
		value := int(row.PeriodLengthDays.Int16)
		periodLengthDays = &value
	}

	return entity.UserSettings{
		UserID:                     uuid.UUID(row.UserID.Bytes).String(),
		Theme:                      row.Theme,
		ReaderMode:                 row.ReaderMode,
		ArabicFontSize:             int(row.ArabicFontSize),
		ArabicFontFamily:           row.ArabicFontFamily,
		RecitationID:               int(row.RecitationID),
		ShowTranslation:            row.ShowTranslation,
		ShowTransliteration:        row.ShowTransliteration,
		ShowTajweed:                row.ShowTajweed,
		MushafTheme:                row.MushafTheme,
		Language:                   row.Language,
		Gender:                     gender,
		DailyTargetMinutes:         dailyTargetMinutes,
		HaidEnabled:                row.HaidEnabled,
		HaidQuranNotice:            row.HaidQuranNotice,
		PeriodLengthDays:           periodLengthDays,
		ProfileOnboardingCompleted: row.ProfileOnboardingCompleted,
		UpdatedAt:                  row.UpdatedAt.Time,
	}
}

func (r *settingsRepository) FindPeriodLengthDays(ctx context.Context, userID string) (int, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, false, err
	}

	value, err := generated.New(r.pool).FindPeriodLengthDaysByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	if !value.Valid {
		return 0, false, nil
	}
	return int(value.Int16), true, nil
}

func (r *settingsRepository) FindLanguage(ctx context.Context, userID string) (string, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return "", false, err
	}

	language, err := generated.New(r.pool).FindUserLanguageByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}

	return language, true, nil
}

func (r *settingsRepository) FindLanguages(ctx context.Context, userIDs []string) (map[string]string, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}

	parsed := make([]pgtype.UUID, 0, len(userIDs))
	for _, userID := range userIDs {
		id, err := parseUUID(userID)
		if err != nil {
			continue
		}
		parsed = append(parsed, id)
	}

	rows, err := generated.New(r.pool).FindUserLanguagesByUserIDs(ctx, parsed)
	if err != nil {
		return nil, err
	}

	languages := make(map[string]string, len(rows))
	for _, row := range rows {
		languages[uuid.UUID(row.UserID.Bytes).String()] = row.Language
	}

	return languages, nil
}
