-- +goose Up
-- +goose StatementBegin
-- Profil pembaca untuk onboarding: gender (penanda Jumat) dan target harian
-- dalam menit. NULL adalah nilai sah: belum dijawab / memakai default 20 menit.
ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS gender TEXT NULL
        CHECK (gender IN ('male', 'female')),
    ADD COLUMN IF NOT EXISTS daily_target_minutes SMALLINT NULL
        CHECK (daily_target_minutes BETWEEN 5 AND 240);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE user_settings
    DROP COLUMN IF EXISTS gender,
    DROP COLUMN IF EXISTS daily_target_minutes;
-- +goose StatementEnd
