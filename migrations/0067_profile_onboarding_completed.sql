-- +goose Up
-- +goose StatementBegin
-- Flag onboarding profil disimpan di server per akun, bukan per perangkat.
-- Default false untuk semua akun (termasuk akun lama; tidak ada backfill).
ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS profile_onboarding_completed BOOLEAN NOT NULL DEFAULT false;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE user_settings
    DROP COLUMN IF EXISTS profile_onboarding_completed;
-- +goose StatementEnd
