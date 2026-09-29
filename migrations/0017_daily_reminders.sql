-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS user_reminder_settings (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    send_hour SMALLINT NOT NULL DEFAULT 20,
    quiet_hours_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    quiet_hours_start_minutes SMALLINT NOT NULL DEFAULT 1320,
    quiet_hours_end_minutes SMALLINT NOT NULL DEFAULT 270,
    remind_during_pause BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_urs_send_hour CHECK (send_hour BETWEEN 0 AND 23),
    CONSTRAINT ck_urs_quiet_start CHECK (quiet_hours_start_minutes BETWEEN 0 AND 1439),
    CONSTRAINT ck_urs_quiet_end CHECK (quiet_hours_end_minutes BETWEEN 0 AND 1439),
    CONSTRAINT ck_urs_quiet_nonempty
        CHECK (NOT quiet_hours_enabled OR quiet_hours_start_minutes <> quiet_hours_end_minutes)
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS user_reminders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    next_send_at TIMESTAMPTZ NULL,
    last_reconciled_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_reminders_user_kind UNIQUE (user_id, kind),
    CONSTRAINT ck_user_reminders_kind CHECK (kind IN ('daily', 'weekend', 'behind'))
);

CREATE INDEX IF NOT EXISTS idx_user_reminders_due
    ON user_reminders (next_send_at) WHERE is_active AND next_send_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_user_reminders_dormant
    ON user_reminders (last_reconciled_at NULLS FIRST) WHERE is_active AND next_send_at IS NULL;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS user_devices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token TEXT NOT NULL,
    platform TEXT NOT NULL,
    device_id TEXT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    invalidated_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_devices_token UNIQUE (token),
    CONSTRAINT ck_user_devices_platform CHECK (platform IN ('android', 'ios', 'web'))
);

CREATE INDEX IF NOT EXISTS idx_user_devices_active ON user_devices (user_id) WHERE is_active;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS reminder_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    plan_id UUID NULL REFERENCES khatam_plans(id) ON DELETE SET NULL,
    kind TEXT NOT NULL,
    local_date DATE NOT NULL,
    pause_ended_on DATE NULL,
    scheduled_at TIMESTAMPTZ NULL,
    sent_at TIMESTAMPTZ NULL,
    status TEXT NOT NULL,
    skip_reason TEXT NULL,
    provider_message_id TEXT NULL,
    device_count INTEGER NOT NULL DEFAULT 0,
    attempt_count INTEGER NOT NULL DEFAULT 0,
    opened_at TIMESTAMPTZ NULL,
    open_source TEXT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_reminder_logs_slot UNIQUE (user_id, local_date, kind),
    CONSTRAINT ck_reminder_logs_kind CHECK (kind IN ('daily', 'weekend', 'behind', 'resume')),
    CONSTRAINT ck_reminder_logs_status
        CHECK (status IN ('pending', 'sent', 'failed', 'cancelled', 'skipped')),
    CONSTRAINT ck_reminder_logs_skip_reason
        CHECK (skip_reason IS NULL OR skip_reason IN
            ('quiet_hours', 'no_valid_slot', 'already_read', 'tier_limit',
             'higher_priority_sent', 'missed_window')),
    CONSTRAINT ck_reminder_logs_open_source
        CHECK (open_source IS NULL OR open_source IN ('push_tap', 'app_open')),
    CONSTRAINT ck_reminder_logs_resume CHECK ((kind = 'resume') = (pause_ended_on IS NOT NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_reminder_logs_resume_pause
    ON reminder_logs (user_id, pause_ended_on) WHERE kind = 'resume';

CREATE INDEX IF NOT EXISTS idx_reminder_logs_user_date ON reminder_logs (user_id, local_date DESC);

CREATE INDEX IF NOT EXISTS idx_reminder_logs_pending ON reminder_logs (created_at) WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_reminder_logs_sent ON reminder_logs (sent_at DESC) WHERE status = 'sent';

CREATE INDEX IF NOT EXISTS idx_reminder_logs_plan ON reminder_logs (plan_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS reminder_logs;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE IF EXISTS user_devices;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE IF EXISTS user_reminders;
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE IF EXISTS user_reminder_settings;
-- +goose StatementEnd
