-- +goose Up
-- Habit reminders are local device alarms. The server only stores the
-- configuration; it never schedules or sends a push for these.

ALTER TABLE habits
    ADD COLUMN IF NOT EXISTS reminder_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS reminder_time TEXT;

ALTER TABLE habits DROP CONSTRAINT IF EXISTS chk_habit_reminder_time;
ALTER TABLE habits ADD CONSTRAINT chk_habit_reminder_time
    CHECK (reminder_time IS NULL OR reminder_time ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$');

ALTER TABLE habits DROP CONSTRAINT IF EXISTS chk_habit_reminder_enabled;
ALTER TABLE habits ADD CONSTRAINT chk_habit_reminder_enabled
    CHECK (NOT reminder_enabled OR reminder_time IS NOT NULL);

-- +goose Down
ALTER TABLE habits DROP CONSTRAINT IF EXISTS chk_habit_reminder_enabled;
ALTER TABLE habits DROP CONSTRAINT IF EXISTS chk_habit_reminder_time;
ALTER TABLE habits DROP COLUMN IF EXISTS reminder_time;
ALTER TABLE habits DROP COLUMN IF EXISTS reminder_enabled;
