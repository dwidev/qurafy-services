-- name: FindUserSettingsByUserID :one
SELECT user_id, theme, reader_mode, arabic_font_size, arabic_font_family, recitation_id, show_translation, show_transliteration, show_tajweed, mushaf_theme, language, gender, daily_target_minutes, haid_enabled, haid_quran_notice, period_length_days, profile_onboarding_completed, updated_at
FROM user_settings
WHERE user_id = $1
LIMIT 1;

-- name: FindUserLanguageByUserID :one
-- Read-only lookup for the locale of a push or a response without
-- Accept-Language. It never creates a settings row.
SELECT language
FROM user_settings
WHERE user_id = $1
LIMIT 1;

-- name: UpsertUserSettings :one
INSERT INTO user_settings (user_id, theme, reader_mode, arabic_font_size, arabic_font_family, recitation_id, show_translation, show_transliteration, show_tajweed, mushaf_theme, language, gender, daily_target_minutes, haid_enabled, haid_quran_notice, period_length_days, profile_onboarding_completed, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, now())
ON CONFLICT (user_id) DO UPDATE SET
    theme = EXCLUDED.theme,
    reader_mode = EXCLUDED.reader_mode,
    arabic_font_size = EXCLUDED.arabic_font_size,
    arabic_font_family = EXCLUDED.arabic_font_family,
    recitation_id = EXCLUDED.recitation_id,
    show_translation = EXCLUDED.show_translation,
    show_transliteration = EXCLUDED.show_transliteration,
    show_tajweed = EXCLUDED.show_tajweed,
    mushaf_theme = EXCLUDED.mushaf_theme,
    language = EXCLUDED.language,
    gender = EXCLUDED.gender,
    daily_target_minutes = EXCLUDED.daily_target_minutes,
    haid_enabled = EXCLUDED.haid_enabled,
    haid_quran_notice = EXCLUDED.haid_quran_notice,
    period_length_days = EXCLUDED.period_length_days,
    profile_onboarding_completed = EXCLUDED.profile_onboarding_completed,
    updated_at = now()
RETURNING user_id, theme, reader_mode, arabic_font_size, arabic_font_family, recitation_id, show_translation, show_transliteration, show_tajweed, mushaf_theme, language, gender, daily_target_minutes, haid_enabled, haid_quran_notice, period_length_days, profile_onboarding_completed, updated_at;

-- name: FindUserLanguagesByUserIDs :many
-- Batch read for a group fan-out: one query for every recipient instead of one
-- per recipient.
SELECT user_id, language
FROM user_settings
WHERE user_id = ANY($1::uuid[]);

-- name: FindDailyTargetMinutesByUserID :one
-- Target harian pembaca; NULL means the caller falls back to the default. Read
-- only, never creates a settings row.
SELECT daily_target_minutes
FROM user_settings
WHERE user_id = $1
LIMIT 1;

-- name: FindPeriodLengthDaysByUserID :one
-- Read-only lookup of the stored haid length for computing H; creates nothing.
SELECT period_length_days
FROM user_settings
WHERE user_id = $1
LIMIT 1;
