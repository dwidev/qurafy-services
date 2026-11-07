-- +goose Up
ALTER TABLE user_settings
ADD COLUMN show_tajweed BOOLEAN NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE user_settings
DROP COLUMN show_tajweed;
