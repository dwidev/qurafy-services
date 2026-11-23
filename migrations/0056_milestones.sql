-- +goose Up
-- +goose StatementBegin
-- Rollup milik domain milestone, terpisah dari analytics (yang Pro). Nilai di
-- sini adalah cache dari riwayat personal; `backfilled_at` menandai pengguna
-- lama yang riwayatnya sudah dihitung sekali.
CREATE TABLE user_milestone_rollups (
    user_id              UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    completed_juz        INTEGER[] NOT NULL DEFAULT '{}',
    schedules_completed  INTEGER NOT NULL DEFAULT 0 CHECK (schedules_completed >= 0),
    khatam_count         INTEGER NOT NULL DEFAULT 0 CHECK (khatam_count >= 0),
    longest_streak_days  INTEGER NOT NULL DEFAULT 0 CHECK (longest_streak_days >= 0),
    backfilled_at        TIMESTAMPTZ NULL,
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_special_trophies (
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code         TEXT NOT NULL,
    unlocked_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, code)
);

-- Query rollup hanya menyentuh jadwal completed milik satu pengguna. Partial
-- index menjaga biaya tetap kecil saat riwayat khatam bertambah panjang.
CREATE INDEX idx_plan_schedules_completed_by_plan
    ON plan_schedules(plan_id) WHERE status = 'completed';

CREATE INDEX idx_khatam_plans_completed_by_user
    ON khatam_plans(user_id) WHERE status = 'completed';

CREATE INDEX idx_reading_sessions_personal_schedule
    ON reading_sessions(schedule_id) WHERE scope = 'personal';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_reading_sessions_personal_schedule;
DROP INDEX IF EXISTS idx_khatam_plans_completed_by_user;
DROP INDEX IF EXISTS idx_plan_schedules_completed_by_plan;
DROP TABLE IF EXISTS user_special_trophies;
DROP TABLE IF EXISTS user_milestone_rollups;
-- +goose StatementEnd
