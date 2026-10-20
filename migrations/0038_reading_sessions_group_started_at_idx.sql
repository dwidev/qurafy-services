-- +goose Up
-- Analitik grup (prayer distribution, aktivitas mingguan, calendar) membaca
-- sesi baca grup per rentang waktu:
--   WHERE group_id = $1 AND started_at >= $2 AND started_at < $3
-- Indeks komposit ini mempersempit ke satu slice (group_id, started_at) tanpa
-- harus menyaring seluruh sesi grup yang lama berjalan.
CREATE INDEX IF NOT EXISTS idx_reading_sessions_group_started_at
    ON reading_sessions(group_id, started_at)
    WHERE group_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_reading_sessions_group_started_at;
