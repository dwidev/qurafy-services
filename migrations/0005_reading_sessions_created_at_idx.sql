-- +goose Up
CREATE INDEX IF NOT EXISTS idx_reading_sessions_created_at ON reading_sessions(created_at ASC);

-- +goose Down
DROP INDEX IF EXISTS idx_reading_sessions_created_at;
