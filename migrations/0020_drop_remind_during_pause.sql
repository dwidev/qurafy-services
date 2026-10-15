-- +goose Up
-- +goose StatementBegin
ALTER TABLE user_reminder_settings DROP COLUMN IF EXISTS remind_during_pause;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE user_reminder_settings
ADD COLUMN IF NOT EXISTS remind_during_pause BOOLEAN NOT NULL DEFAULT FALSE;
-- +goose StatementEnd
