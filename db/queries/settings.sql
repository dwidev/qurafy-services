-- name: FindUserSettingsByUserID :one
SELECT user_id, theme, reader_mode, arabic_font_size, arabic_font_family, recitation_id, show_translation, show_transliteration, show_tajweed, mushaf_theme, updated_at
FROM user_settings
WHERE user_id = $1
LIMIT 1;

-- name: UpsertUserSettings :one
INSERT INTO user_settings (user_id, theme, reader_mode, arabic_font_size, arabic_font_family, recitation_id, show_translation, show_transliteration, show_tajweed, mushaf_theme, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now())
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
    updated_at = now()
RETURNING user_id, theme, reader_mode, arabic_font_size, arabic_font_family, recitation_id, show_translation, show_transliteration, show_tajweed, mushaf_theme, updated_at;
