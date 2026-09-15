-- +goose Up
ALTER TABLE user_settings
ADD COLUMN IF NOT EXISTS recitation_id INTEGER NOT NULL DEFAULT 7
CHECK (recitation_id > 0);

-- +goose Down
ALTER TABLE user_settings
DROP COLUMN IF EXISTS recitation_id;
