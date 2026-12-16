-- +goose Up
-- +goose StatementBegin
-- Data siklus haid disimpan di server mulai rilis ini. Hanya tanggal, status
-- selesai, dan catatan opsional; tidak ada data kesehatan turunan.
CREATE TABLE IF NOT EXISTS menstrual_cycles (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    started_on DATE NOT NULL,
    ended_on   DATE NULL,
    note       TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_menstrual_cycles_range CHECK (ended_on IS NULL OR ended_on >= started_on),
    CONSTRAINT uq_menstrual_cycles_user_start UNIQUE (user_id, started_on)
);

CREATE INDEX IF NOT EXISTS idx_menstrual_cycles_user_start
    ON menstrual_cycles(user_id, started_on DESC);

-- Tautan ke hari dikecualikan agar mulai/selesai haid bisa menggeser jadwal
-- khatam tanpa mencampur rentang yang dibuat manual.
ALTER TABLE plan_excluded_days
    ADD COLUMN IF NOT EXISTS haid_cycle_id UUID NULL REFERENCES menstrual_cycles(id) ON DELETE SET NULL;

ALTER TABLE user_settings
    ADD COLUMN IF NOT EXISTS haid_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS haid_quran_notice BOOLEAN NOT NULL DEFAULT true;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE user_settings
    DROP COLUMN IF EXISTS haid_quran_notice,
    DROP COLUMN IF EXISTS haid_enabled;

ALTER TABLE plan_excluded_days
    DROP COLUMN IF EXISTS haid_cycle_id;

DROP INDEX IF EXISTS idx_menstrual_cycles_user_start;
DROP TABLE IF EXISTS menstrual_cycles;
-- +goose StatementEnd
