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
    ADD COLUMN IF NOT EXISTS haid_quran_notice BOOLEAN NOT NULL DEFAULT true;
-- +goose StatementEnd

-- +goose StatementBegin
-- Data siklus haid: hanya tanggal, status selesai, dan catatan opsional.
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
-- +goose StatementEnd

-- +goose StatementBegin
-- Hari dikecualikan (mis. haid): hari yang tidak ditagih dan menggeser target.
-- Sengaja tanpa kolom alasan; server tidak perlu tahu sebabnya. haid_cycle_id
-- menautkan rentang yang berasal dari tracker haid, dan TIDAK pernah
-- diserialisasi ke payload rencana.
CREATE TABLE IF NOT EXISTS plan_excluded_days (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id       UUID NOT NULL REFERENCES khatam_plans(id) ON DELETE CASCADE,
    start_date    DATE NOT NULL,
    end_date      DATE NOT NULL,
    haid_cycle_id UUID NULL REFERENCES menstrual_cycles(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_plan_excluded_range CHECK (end_date >= start_date),
    CONSTRAINT ck_plan_excluded_length CHECK (end_date - start_date <= 13)
);

CREATE INDEX IF NOT EXISTS idx_plan_excluded_plan_id
    ON plan_excluded_days(plan_id, start_date);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS plan_excluded_days;
DROP TABLE IF EXISTS menstrual_cycles;
ALTER TABLE user_settings
    DROP COLUMN IF EXISTS haid_quran_notice,
    DROP COLUMN IF EXISTS haid_enabled,
    DROP COLUMN IF EXISTS daily_target_minutes,
    DROP COLUMN IF EXISTS gender;
-- +goose StatementEnd
