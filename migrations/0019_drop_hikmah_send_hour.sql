-- +goose Up
-- +goose StatementBegin
ALTER TABLE notification_preferences DROP COLUMN IF EXISTS hikmah_send_hour;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE notification_preferences
ADD COLUMN IF NOT EXISTS hikmah_send_hour SMALLINT NULL;

ALTER TABLE notification_preferences
DROP CONSTRAINT IF EXISTS ck_np_send_hour;

ALTER TABLE notification_preferences
ADD CONSTRAINT ck_np_send_hour
CHECK (hikmah_send_hour IS NULL OR hikmah_send_hour BETWEEN 0 AND 23);
-- +goose StatementEnd
