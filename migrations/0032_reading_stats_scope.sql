-- +goose Up
-- +goose StatementBegin
-- Rollup harian ber-scope: satu baris per (user, tanggal, scope) agar
-- personal & grup hidup berdampingan pada hari yang sama. Bar analitik
-- (weekly/monthly) memakai dua segmen ini untuk tampilan stacked.
ALTER TABLE user_daily_reading_stats
    ADD COLUMN IF NOT EXISTS scope TEXT NOT NULL DEFAULT 'personal'
        CHECK (scope IN ('personal', 'group'));

-- Ganti UNIQUE lama (user_id, activity_date) → + scope.
ALTER TABLE user_daily_reading_stats
    DROP CONSTRAINT IF EXISTS uq_user_activity_date;

ALTER TABLE user_daily_reading_stats
    ADD CONSTRAINT uq_user_activity_date_scope UNIQUE (user_id, activity_date, scope);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE user_daily_reading_stats DROP CONSTRAINT IF EXISTS uq_user_activity_date_scope;
-- Baris grup digabung dulu agar UNIQUE (user_id, activity_date) bisa dipasang
-- kembali tanpa pelanggaran. Nilainya dijumlahkan ke baris personal hari itu.
UPDATE user_daily_reading_stats p
SET total_duration_seconds = p.total_duration_seconds + g.total_duration_seconds,
    total_pages_read = p.total_pages_read + g.total_pages_read,
    total_verses_read = p.total_verses_read + g.total_verses_read,
    session_count = p.session_count + g.session_count,
    is_target_met = p.is_target_met OR g.is_target_met,
    updated_at = now()
FROM user_daily_reading_stats g
WHERE g.user_id = p.user_id
  AND g.activity_date = p.activity_date
  AND g.scope = 'group'
  AND p.scope = 'personal';

DELETE FROM user_daily_reading_stats WHERE scope = 'group';

ALTER TABLE user_daily_reading_stats
    ADD CONSTRAINT uq_user_activity_date UNIQUE (user_id, activity_date);
ALTER TABLE user_daily_reading_stats DROP COLUMN IF EXISTS scope;
-- +goose StatementEnd
