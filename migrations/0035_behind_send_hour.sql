-- +goose Up
-- +goose StatementBegin
ALTER TABLE user_reminder_settings
ADD COLUMN IF NOT EXISTS behind_send_hour SMALLINT NULL;

ALTER TABLE user_reminder_settings
ADD CONSTRAINT ck_urs_behind_send_hour
CHECK (behind_send_hour IS NULL OR (behind_send_hour BETWEEN 0 AND 23));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE user_reminder_settings
DROP CONSTRAINT IF EXISTS ck_urs_behind_send_hour;

ALTER TABLE user_reminder_settings
DROP COLUMN IF EXISTS behind_send_hour;
-- +goose StatementEnd
