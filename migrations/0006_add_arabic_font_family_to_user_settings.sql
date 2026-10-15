-- +goose Up
ALTER TABLE user_settings
ADD COLUMN IF NOT EXISTS arabic_font_family TEXT NOT NULL DEFAULT 'indopak'
CHECK (arabic_font_family IN ('scheherazade', 'uthmanic', 'indopak', 'amiri'));

-- +goose Down
ALTER TABLE user_settings
DROP COLUMN IF EXISTS arabic_font_family;
