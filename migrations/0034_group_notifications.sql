-- +goose Up
-- +goose StatementBegin
-- Group notifications (Khatam Bareng) — Tahap 2. Menambah kategori ke-5
-- 'kelompok' dengan 4 kind, me-relax constraint source_id agar kelompok boleh
-- membawa group_id, dan menambah sakelar kategori group_enabled (BR-NOTIF-1,
-- BR-NOTIF-14). Detail keputusan: docs/features/group-notifications.md §5.1.
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_category;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_category
    CHECK (category IN ('reminder', 'pencapaian', 'hikmah', 'recap', 'kelompok'));

ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_kind;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_kind CHECK (kind IN (
    'daily', 'weekend', 'behind', 'resume',
    'first_plan', 'khatam_completed',
    'streak_7', 'streak_30', 'streak_100',
    'juz_5', 'juz_10', 'juz_15',
    'daily_verse',
    'weekly_recap',
    'group_turn_today', 'group_relay_opened',
    'group_member_joined', 'group_completed'
));
-- +goose StatementEnd

-- +goose StatementBegin
-- Kelompok juga membawa source_id (= group_id), bukan hanya kategori reminder
-- (= reminder_log_id). Constraint lama hanya mengizinkan source_id non-null untuk
-- reminder.
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_source;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_source
    CHECK ((category IN ('reminder', 'kelompok')) = (source_id IS NOT NULL));
-- +goose StatementEnd

-- +goose StatementBegin
-- Sakelar kategori kelompok (BR-NOTIF-14): menyala bawaan, semua tier, mematikan
-- seluruh kategori 'kelompok' sekaligus — bukan per jenis event.
ALTER TABLE notification_preferences
    ADD COLUMN IF NOT EXISTS group_enabled BOOLEAN NOT NULL DEFAULT TRUE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE notification_preferences DROP COLUMN IF EXISTS group_enabled;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_source;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_source
    CHECK ((category = 'reminder') = (source_id IS NOT NULL));
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_kind;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_kind CHECK (kind IN (
    'daily', 'weekend', 'behind', 'resume',
    'first_plan', 'khatam_completed',
    'streak_7', 'streak_30', 'streak_100',
    'juz_5', 'juz_10', 'juz_15',
    'daily_verse',
    'weekly_recap'
));
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE notification_items DROP CONSTRAINT IF EXISTS ck_notification_items_category;
ALTER TABLE notification_items ADD CONSTRAINT ck_notification_items_category
    CHECK (category IN ('reminder', 'pencapaian', 'hikmah', 'recap'));
-- +goose StatementEnd
