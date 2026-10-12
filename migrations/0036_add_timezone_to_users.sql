-- +goose Up
ALTER TABLE users
ADD COLUMN IF NOT EXISTS timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta';

-- +goose Down
ALTER TABLE users
DROP COLUMN IF EXISTS timezone;
