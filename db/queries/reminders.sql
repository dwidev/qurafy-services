-- name: FindReminderSettingsByUserID :one
SELECT * FROM user_reminder_settings WHERE user_id = $1;

-- name: ListReminderSettingsByUserIDs :many
SELECT * FROM user_reminder_settings WHERE user_id = ANY($1::uuid[]);

-- name: UpsertReminderSettings :one
INSERT INTO user_reminder_settings (
    user_id,
    timezone,
    send_hour,
    behind_send_hour,
    quiet_hours_enabled,
    quiet_hours_start_minutes,
    quiet_hours_end_minutes
) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (user_id) DO UPDATE SET
    timezone = EXCLUDED.timezone,
    send_hour = EXCLUDED.send_hour,
    behind_send_hour = EXCLUDED.behind_send_hour,
    quiet_hours_enabled = EXCLUDED.quiet_hours_enabled,
    quiet_hours_start_minutes = EXCLUDED.quiet_hours_start_minutes,
    quiet_hours_end_minutes = EXCLUDED.quiet_hours_end_minutes,
    updated_at = NOW()
RETURNING *;

-- name: ListUserReminders :many
SELECT * FROM user_reminders WHERE user_id = $1 ORDER BY kind;

-- name: UpsertUserReminder :one
INSERT INTO user_reminders (user_id, kind, is_active, next_send_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id, kind) DO UPDATE SET
    is_active = EXCLUDED.is_active,
    next_send_at = EXCLUDED.next_send_at,
    updated_at = NOW()
RETURNING *;

-- name: DeactivateUserReminderKinds :execrows
UPDATE user_reminders
SET is_active = FALSE, next_send_at = NULL, updated_at = NOW()
WHERE user_id = $1
  AND is_active
  AND kind = ANY($2::text[]);

-- name: UpdateUserReminderNextSendAt :exec
UPDATE user_reminders
SET next_send_at = $2, updated_at = NOW()
WHERE id = $1;

-- name: ListDueUserReminders :many
SELECT
    r.id,
    r.user_id,
    r.kind,
    r.is_active,
    r.next_send_at,
    r.last_reconciled_at,
    s.timezone,
    s.send_hour,
    s.behind_send_hour,
    s.quiet_hours_enabled,
    s.quiet_hours_start_minutes,
    s.quiet_hours_end_minutes
FROM user_reminders r
JOIN user_reminder_settings s ON s.user_id = r.user_id
WHERE r.is_active
  AND r.next_send_at IS NOT NULL
  AND r.next_send_at <= $1
ORDER BY r.next_send_at
LIMIT $2;

-- name: ListDormantUserReminders :many
SELECT
    r.id,
    r.user_id,
    r.kind,
    r.is_active,
    r.next_send_at,
    r.last_reconciled_at,
    s.timezone,
    s.send_hour,
    s.behind_send_hour,
    s.quiet_hours_enabled,
    s.quiet_hours_start_minutes,
    s.quiet_hours_end_minutes
FROM user_reminders r
JOIN user_reminder_settings s ON s.user_id = r.user_id
WHERE r.is_active
  AND r.next_send_at IS NULL
ORDER BY r.last_reconciled_at ASC NULLS FIRST
LIMIT $1;

-- name: TouchUserRemindersReconciled :exec
UPDATE user_reminders
SET last_reconciled_at = $2
WHERE id = ANY($1::uuid[]);

-- name: UpsertUserDevice :one
INSERT INTO user_devices (user_id, token, platform, device_id, is_active, last_seen_at, invalidated_at)
VALUES ($1, $2, $3, $4, TRUE, NOW(), NULL)
ON CONFLICT (token) DO UPDATE SET
    user_id = EXCLUDED.user_id,
    platform = EXCLUDED.platform,
    device_id = EXCLUDED.device_id,
    is_active = TRUE,
    last_seen_at = NOW(),
    invalidated_at = NULL,
    updated_at = NOW()
RETURNING *;

-- name: DeactivateUserDevice :execrows
UPDATE user_devices
SET is_active = FALSE, invalidated_at = NOW(), updated_at = NOW()
WHERE user_id = $1
  AND token = $2
  AND is_active;

-- name: FindActiveUserDevices :many
SELECT * FROM user_devices WHERE user_id = $1 AND is_active ORDER BY created_at;

-- name: ListActiveUserDevicesByUserIDs :many
SELECT * FROM user_devices
WHERE is_active AND user_id = ANY($1::uuid[])
ORDER BY user_id, created_at;

-- name: MarkUserDevicesInvalid :execrows
UPDATE user_devices
SET is_active = FALSE, invalidated_at = NOW(), updated_at = NOW()
WHERE token = ANY($1::text[])
  AND is_active;

-- name: ClaimReminderLogSlot :one
INSERT INTO reminder_logs (
    user_id,
    plan_id,
    kind,
    local_date,
    pause_ended_on,
    scheduled_at,
    status,
    skip_reason
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id, local_date, kind) DO NOTHING
RETURNING *;

-- name: MarkReminderLogSent :exec
UPDATE reminder_logs
SET status = 'sent',
    sent_at = $2,
    provider_message_id = $3,
    device_count = $4,
    attempt_count = attempt_count + 1,
    updated_at = NOW()
WHERE id = $1;

-- name: MarkReminderLogFailed :exec
UPDATE reminder_logs
SET status = 'failed',
    attempt_count = attempt_count + 1,
    updated_at = NOW()
WHERE id = $1;

-- name: MarkReminderLogTerminal :exec
UPDATE reminder_logs
SET status = $2, skip_reason = $3, updated_at = NOW()
WHERE id = $1;

-- name: RecordReminderLogOpen :execrows
UPDATE reminder_logs
SET opened_at = $3, open_source = $4, updated_at = NOW()
WHERE id = $1
  AND user_id = $2
  AND opened_at IS NULL
  AND sent_at IS NOT NULL
  AND $3 >= sent_at
  AND $3 <= sent_at + ($5::int * INTERVAL '1 second');

-- name: CountSentReminderLogsOnDate :one
SELECT count(*)
FROM reminder_logs
WHERE user_id = $1
  AND local_date = $2
  AND status = 'sent';

-- name: HasResumeReminderLogForPause :one
SELECT EXISTS(
    SELECT 1 FROM reminder_logs
    WHERE user_id = $1 AND kind = 'resume' AND pause_ended_on = $2
);

-- name: ReclaimStalePendingReminderLogs :execrows
UPDATE reminder_logs
SET status = 'failed', updated_at = NOW()
WHERE status = 'pending'
  AND created_at < $1;
