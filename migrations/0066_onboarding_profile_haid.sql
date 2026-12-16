-- +goose Up
-- +goose StatementBegin
-- Profil onboarding: gender (penanda Jumat) dan target harian; preferensi
-- tracker haid. Semua nullable atau berdefault sehingga baris lama aman tanpa
-- backfill.
ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS gender TEXT NULL
        CHECK (gender IN ('male', 'female')),
    ADD COLUMN IF NOT EXISTS daily_target_minutes SMALLINT NULL
        CHECK (daily_target_minutes BETWEEN 5 AND 240),
    ADD COLUMN IF NOT EXISTS haid_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS haid_quran_notice BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS period_length_days SMALLINT NULL
        CHECK (period_length_days BETWEEN 3 AND 10);
-- +goose StatementEnd

-- +goose StatementBegin
-- Data siklus haid: hanya tanggal, status selesai, dan catatan opsional.
-- h_reminder_sent_at menandai push hari H (08.00 waktu user) sudah dikirim
-- sekali, supaya job idempoten dan tidak mengirim ulang.
CREATE TABLE IF NOT EXISTS menstrual_cycles (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    started_on         DATE NOT NULL,
    ended_on           DATE NULL,
    note               TEXT NULL,
    plan_choice_applied TEXT NULL
        CHECK (plan_choice_applied IN ('keep', 'shift')),
    h_reminder_sent_at TIMESTAMPTZ NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_menstrual_cycles_range CHECK (ended_on IS NULL OR ended_on >= started_on),
    CONSTRAINT uq_menstrual_cycles_user_start UNIQUE (user_id, started_on)
);

CREATE INDEX IF NOT EXISTS idx_menstrual_cycles_user_start
    ON menstrual_cycles(user_id, started_on DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS menstrual_cycles;
ALTER TABLE user_settings
    DROP COLUMN IF EXISTS period_length_days,
    DROP COLUMN IF EXISTS haid_quran_notice,
    DROP COLUMN IF EXISTS haid_enabled,
    DROP COLUMN IF EXISTS daily_target_minutes,
    DROP COLUMN IF EXISTS gender;
-- +goose StatementEnd
