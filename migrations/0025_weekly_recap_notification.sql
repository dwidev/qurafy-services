-- +goose Up
-- +goose StatementBegin
-- Weekly recap notification: the Monday-morning summary of the preceding week,
-- for Pro readers only. It is a new category so the notification centre can
-- offer its own filter, and a new kind so the copy catalogue stays one entry per
-- shape (BR-NOTIF-1, BR-NOTIF-7).
ALTER TABLE notification_items
    DROP CONSTRAINT IF EXISTS ck_notification_items_category;
ALTER TABLE notification_items
    ADD CONSTRAINT ck_notification_items_category
        CHECK (category IN ('reminder', 'pencapaian', 'hikmah', 'recap'));

ALTER TABLE notification_items
    DROP CONSTRAINT IF EXISTS ck_notification_items_kind;
ALTER TABLE notification_items
    ADD CONSTRAINT ck_notification_items_kind CHECK (kind IN (
        'daily', 'weekend', 'behind', 'resume',
        'first_plan', 'khatam_completed',
        'streak_7', 'streak_30', 'streak_100',
        'juz_5', 'juz_10', 'juz_15',
        'daily_verse',
        'weekly_recap'
    ));
-- +goose StatementEnd

-- +goose StatementBegin
-- The recap has its own send cursor, kept apart from the daily verse's so the two
-- schedules cannot interfere: the verse runs every day, the recap only on Monday.
ALTER TABLE notification_preferences
    ADD COLUMN IF NOT EXISTS recap_next_send_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_notification_preferences_recap_due
    ON notification_preferences (recap_next_send_at)
    WHERE pencapaian_enabled AND recap_next_send_at IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
-- Backfill the cursor for every existing row. The recap is gated on the same
-- switch as achievements (pencapaian_enabled), following the decision that the
-- recap is an achievement-class message rather than a third independent switch.
-- Readers whose switch is off are still given a cursor: the flag is re-checked at
-- fan-out time, so turning the switch on does not require a reconcile to catch up.
UPDATE notification_preferences
SET recap_next_send_at = date_trunc('week', NOW()) + INTERVAL '7 days' + INTERVAL '6 hours'
WHERE recap_next_send_at IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_notification_preferences_recap_due;
ALTER TABLE notification_preferences DROP COLUMN IF EXISTS recap_next_send_at;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE notification_items
    DROP CONSTRAINT IF EXISTS ck_notification_items_kind;
ALTER TABLE notification_items
    ADD CONSTRAINT ck_notification_items_kind CHECK (kind IN (
        'daily', 'weekend', 'behind', 'resume',
        'first_plan', 'khatam_completed',
        'streak_7', 'streak_30', 'streak_100',
        'juz_5', 'juz_10', 'juz_15',
        'daily_verse'
    ));

ALTER TABLE notification_items
    DROP CONSTRAINT IF EXISTS ck_notification_items_category;
ALTER TABLE notification_items
    ADD CONSTRAINT ck_notification_items_category
        CHECK (category IN ('reminder', 'pencapaian', 'hikmah'));
-- +goose StatementEnd
