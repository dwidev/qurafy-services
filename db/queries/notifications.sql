-- name: CreateNotificationItem :one
INSERT INTO notification_items (
    user_id,
    category,
    kind,
    local_date,
    title,
    body,
    payload,
    source_id,
    dedup_key,
    push_status,
    pushed_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (user_id, dedup_key) DO NOTHING
RETURNING *;

-- name: CreateDailyVerseRows :execrows
INSERT INTO notification_items (
    user_id,
    category,
    kind,
    local_date,
    title,
    body,
    payload,
    dedup_key,
    push_status
)
SELECT
    uid,
    sqlc.arg('category'),
    sqlc.arg('kind'),
    sqlc.arg('local_date'),
    sqlc.arg('title'),
    sqlc.arg('body'),
    sqlc.arg('payload'),
    sqlc.arg('dedup_key'),
    'pending'
FROM unnest(sqlc.arg('user_ids')::uuid[]) AS uid
ON CONFLICT (user_id, dedup_key) DO NOTHING;

-- name: CreateGroupTurnRows :execrows
INSERT INTO notification_items (
    user_id,
    category,
    kind,
    local_date,
    title,
    body,
    payload,
    source_id,
    dedup_key,
    push_status
)
SELECT
    u.user_id,
    sqlc.arg('category'),
    sqlc.arg('kind'),
    d.local_date,
    sqlc.arg('title'),
    sqlc.arg('body'),
    sqlc.arg('payload'),
    sqlc.arg('source_id'),
    k.dedup_key,
    'pending'
FROM unnest(sqlc.arg('user_ids')::uuid[]) WITH ORDINALITY AS u(user_id, ord)
JOIN unnest(sqlc.arg('local_dates')::date[]) WITH ORDINALITY AS d(local_date, ord) USING (ord)
JOIN unnest(sqlc.arg('dedup_keys')::text[]) WITH ORDINALITY AS k(dedup_key, ord) USING (ord)
ON CONFLICT (user_id, dedup_key) DO NOTHING;

-- name: ListNotificationItems :many
SELECT *
FROM notification_items
WHERE user_id = $1
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
  AND (NOT sqlc.arg('unread_only')::boolean OR read_at IS NULL)
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountNotificationItems :one
SELECT count(*)
FROM notification_items
WHERE user_id = $1
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text)
  AND (NOT sqlc.arg('unread_only')::boolean OR read_at IS NULL);

-- name: MarkNotificationRead :execrows
UPDATE notification_items
SET read_at = $3, updated_at = NOW()
WHERE id = $1
  AND user_id = $2
  AND read_at IS NULL;

-- name: MarkNotificationUnread :execrows
UPDATE notification_items
SET read_at = NULL, updated_at = NOW()
WHERE id = $1
  AND user_id = $2
  AND read_at IS NOT NULL;

-- name: MarkAllNotificationsRead :execrows
UPDATE notification_items
SET read_at = sqlc.arg('read_at'), updated_at = NOW()
WHERE user_id = sqlc.arg('user_id')
  AND read_at IS NULL
  AND (sqlc.narg('category')::text IS NULL OR category = sqlc.narg('category')::text);

-- name: CountUnreadNotifications :one
SELECT count(*)
FROM notification_items
WHERE user_id = $1
  AND read_at IS NULL;

-- name: CountUnreadNotificationsByCategory :many
SELECT category, count(*) AS unread
FROM notification_items
WHERE user_id = $1
  AND read_at IS NULL
GROUP BY category;

-- name: ListPendingPushItems :many
SELECT *
FROM notification_items
WHERE push_status = 'pending'
ORDER BY created_at
LIMIT $1;

-- name: CountSystemPushesByUserAndDate :many
SELECT user_id, local_date, count(*) AS sent
FROM notification_items
WHERE push_status = 'sent'
  AND category <> 'kelompok'
  AND user_id = ANY($1::uuid[])
  AND local_date >= $2
GROUP BY user_id, local_date;

-- name: CountGroupPushesByUserAndDate :many
SELECT user_id, local_date, count(*) AS sent
FROM notification_items
WHERE push_status = 'sent'
  AND category = 'kelompok'
  AND user_id = ANY($1::uuid[])
  AND local_date >= $2
GROUP BY user_id, local_date;

-- name: MarkNotificationPushed :exec
UPDATE notification_items
SET push_status = 'sent',
    pushed_at = $2,
    provider_message_id = $3,
    device_count = $4,
    attempt_count = attempt_count + 1,
    updated_at = NOW()
WHERE id = $1;

-- name: MarkNotificationPushFailed :exec
UPDATE notification_items
SET push_status = 'failed',
    attempt_count = attempt_count + 1,
    updated_at = NOW()
WHERE id = $1;

-- name: MarkNotificationPushTerminal :exec
UPDATE notification_items
SET push_status = $2, updated_at = NOW()
WHERE id = $1;

-- name: DeleteNotificationItemsOlderThan :execrows
DELETE FROM notification_items
WHERE id IN (
    SELECT n.id FROM notification_items n
    WHERE n.created_at < $1
    ORDER BY n.created_at
    LIMIT $2
);

-- name: FindDailyVerse :one
SELECT * FROM daily_verses WHERE verse_date = $1;

-- name: ClaimDailyVerse :one
INSERT INTO daily_verses (verse_date, verse_id, selection_algo, push_title, push_body)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (verse_date) DO NOTHING
RETURNING *;

-- name: FindNotificationPreferences :one
SELECT * FROM notification_preferences WHERE user_id = $1;

-- name: FindManyNotificationPreferences :many
SELECT * FROM notification_preferences WHERE user_id = ANY($1::uuid[]);

-- name: UpsertNotificationPreferences :one
INSERT INTO notification_preferences (
    user_id,
    hikmah_enabled,
    pencapaian_enabled,
    group_enabled
) VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE SET
    hikmah_enabled = EXCLUDED.hikmah_enabled,
    pencapaian_enabled = EXCLUDED.pencapaian_enabled,
    group_enabled = EXCLUDED.group_enabled,
    updated_at = NOW()
RETURNING *;

-- name: ListDueHikmahPreferences :many
SELECT p.*, s.timezone, s.quiet_hours_enabled,
       s.quiet_hours_start_minutes, s.quiet_hours_end_minutes
FROM notification_preferences p
LEFT JOIN user_reminder_settings s ON s.user_id = p.user_id
WHERE p.hikmah_enabled
  AND p.hikmah_next_send_at IS NOT NULL
  AND p.hikmah_next_send_at <= $1
ORDER BY p.hikmah_next_send_at
LIMIT $2;

-- name: BackfillMissingNotificationPreferences :execrows
INSERT INTO notification_preferences (user_id)
SELECT u.id
FROM users u
WHERE NOT EXISTS (
    SELECT 1 FROM notification_preferences p WHERE p.user_id = u.id
)
ORDER BY u.created_at DESC
LIMIT $1
ON CONFLICT (user_id) DO NOTHING;

-- name: ListDormantHikmahPreferences :many
SELECT p.*, s.timezone, s.quiet_hours_enabled,
       s.quiet_hours_start_minutes, s.quiet_hours_end_minutes
FROM notification_preferences p
LEFT JOIN user_reminder_settings s ON s.user_id = p.user_id
WHERE p.hikmah_enabled
  AND p.hikmah_next_send_at IS NULL
ORDER BY p.last_reconciled_at ASC NULLS FIRST
LIMIT $1;

-- name: UpdateHikmahNextSendAt :exec
UPDATE notification_preferences
SET hikmah_next_send_at = $2, updated_at = NOW()
WHERE user_id = $1;

-- name: UpdateHikmahNextSendAtBatch :exec
UPDATE notification_preferences p
SET hikmah_next_send_at = n.next_send_at, updated_at = NOW()
FROM unnest(sqlc.arg('user_ids')::uuid[]) WITH ORDINALITY AS u(user_id, ord)
JOIN unnest(sqlc.arg('next_send_at')::timestamptz[]) WITH ORDINALITY AS n(next_send_at, ord) USING (ord)
WHERE p.user_id = u.user_id;

-- name: TouchHikmahReconciled :exec
UPDATE notification_preferences
SET last_reconciled_at = $2
WHERE user_id = ANY($1::uuid[]);

-- name: ListDueRecapPreferences :many
SELECT p.*, s.timezone, s.quiet_hours_enabled,
       s.quiet_hours_start_minutes, s.quiet_hours_end_minutes
FROM notification_preferences p
LEFT JOIN user_reminder_settings s ON s.user_id = p.user_id
WHERE p.pencapaian_enabled
  AND p.recap_next_send_at IS NOT NULL
  AND p.recap_next_send_at <= $1
ORDER BY p.recap_next_send_at
LIMIT $2;

-- name: ListDormantRecapPreferences :many
SELECT p.*, s.timezone, s.quiet_hours_enabled,
       s.quiet_hours_start_minutes, s.quiet_hours_end_minutes
FROM notification_preferences p
LEFT JOIN user_reminder_settings s ON s.user_id = p.user_id
WHERE p.pencapaian_enabled
  AND p.recap_next_send_at IS NULL
ORDER BY p.last_reconciled_at ASC NULLS FIRST
LIMIT $1;

-- name: UpdateRecapNextSendAt :exec
UPDATE notification_preferences
SET recap_next_send_at = $2, updated_at = NOW()
WHERE user_id = $1;

-- name: UpdateRecapNextSendAtBatch :exec
UPDATE notification_preferences p
SET recap_next_send_at = n.next_send_at, updated_at = NOW()
FROM unnest(sqlc.arg('user_ids')::uuid[]) WITH ORDINALITY AS u(user_id, ord)
JOIN unnest(sqlc.arg('next_send_at')::timestamptz[]) WITH ORDINALITY AS n(next_send_at, ord) USING (ord)
WHERE p.user_id = u.user_id;
