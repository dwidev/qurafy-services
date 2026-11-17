-- name: ListHabits :many
SELECT
    id,
    user_id,
    request_id,
    title,
    icon_key,
    category,
    mode,
    schedule_label,
    target,
    target_unit,
    is_pinned,
    source,
    status,
    start_date,
    reminder_enabled,
    reminder_time,
    created_at,
    updated_at
FROM habits
WHERE user_id = $1 AND status = $2
ORDER BY is_pinned DESC, created_at ASC;

-- name: GetHabit :one
SELECT
    id,
    user_id,
    request_id,
    title,
    icon_key,
    category,
    mode,
    schedule_label,
    target,
    target_unit,
    is_pinned,
    source,
    status,
    start_date,
    reminder_enabled,
    reminder_time,
    created_at,
    updated_at
FROM habits
WHERE id = $1 AND user_id = $2;

-- name: InsertHabit :one
INSERT INTO habits (
    user_id,
    request_id,
    title,
    icon_key,
    category,
    mode,
    schedule_label,
    target,
    target_unit,
    is_pinned,
    source,
    status,
    start_date,
    reminder_enabled,
    reminder_time
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'active', $12, $13, $14
)
ON CONFLICT DO NOTHING
RETURNING
    id,
    user_id,
    request_id,
    title,
    icon_key,
    category,
    mode,
    schedule_label,
    target,
    target_unit,
    is_pinned,
    source,
    status,
    start_date,
    reminder_enabled,
    reminder_time,
    created_at,
    updated_at;

-- name: UpdateHabit :one
UPDATE habits
SET
    title = $3,
    icon_key = $4,
    target = $5,
    target_unit = $6,
    is_pinned = $7,
    status = $8,
    start_date = $9,
    reminder_enabled = $10,
    reminder_time = $11,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING
    id,
    user_id,
    request_id,
    title,
    icon_key,
    category,
    mode,
    schedule_label,
    target,
    target_unit,
    is_pinned,
    source,
    status,
    start_date,
    reminder_enabled,
    reminder_time,
    created_at,
    updated_at;

-- name: GetHabitByRequestID :one
SELECT
    id,
    user_id,
    request_id,
    title,
    icon_key,
    category,
    mode,
    schedule_label,
    target,
    target_unit,
    is_pinned,
    source,
    status,
    start_date,
    reminder_enabled,
    reminder_time,
    created_at,
    updated_at
FROM habits
WHERE user_id = $1 AND request_id = $2;

-- name: HabitTitleExists :one
-- Case-insensitive duplicate check among active habits. The id exclusion keeps
-- PATCH allowed to keep its own title; request_id exclusion keeps create retries
-- idempotent. Zero UUID and empty request_id exclude nothing.
SELECT EXISTS (
    SELECT 1
    FROM habits
    WHERE user_id = sqlc.arg(user_id)
      AND status = 'active'
      AND lower(btrim(title)) = lower(btrim(sqlc.arg(title)::text))
      AND id IS DISTINCT FROM sqlc.arg(exclude_id)::uuid
      AND (
        sqlc.arg(request_id)::text = ''
        OR request_id IS DISTINCT FROM sqlc.arg(request_id)::text
      )
);

-- name: ListEntriesForUser :many
SELECT
    e.habit_id,
    e.entry_date,
    e.value
FROM habit_entries e
JOIN habits h ON h.id = e.habit_id
WHERE h.user_id = $1
  AND h.status = $2
  AND e.entry_date BETWEEN $3 AND $4
ORDER BY e.entry_date DESC
LIMIT $5 OFFSET $6;

-- name: ListEntries :many
SELECT
    id,
    habit_id,
    entry_date,
    value,
    created_at,
    updated_at
FROM habit_entries
WHERE habit_id = $1 AND entry_date BETWEEN $2 AND $3
ORDER BY entry_date DESC
LIMIT $4 OFFSET $5;

-- name: CountEntries :one
SELECT COUNT(*)
FROM habit_entries
WHERE habit_id = $1 AND entry_date BETWEEN $2 AND $3;

-- name: UpsertEntry :exec
INSERT INTO habit_entries (habit_id, entry_date, value)
VALUES ($1, $2, $3)
ON CONFLICT (habit_id, entry_date)
DO UPDATE SET value = EXCLUDED.value, updated_at = NOW();

-- name: DeleteEntry :exec
DELETE FROM habit_entries
WHERE habit_id = $1 AND entry_date = $2;

-- name: ListHabitStreaks :many
-- Per-habit streak and today's done flag, computed in SQL. An island of
-- consecutive done dates is grouped by (entry_date - row_number). The current
-- streak is the island ending today, or yesterday when today is not done yet.
-- Derived-tilawah habits are excluded: their streak comes from ReadingStreak.
WITH done AS (
    SELECT e.habit_id, e.entry_date
    FROM habit_entries e
    JOIN habits h ON h.id = e.habit_id
    WHERE h.user_id = $1
      AND h.status = $2
      AND h.source = 'manual'
      AND e.entry_date <= $3
      AND (
        (h.mode = 'done' AND e.value >= 1)
        OR (h.mode = 'increment' AND (
            (h.target IS NOT NULL AND e.value >= h.target)
            OR (h.target IS NULL AND e.value > 0)
        ))
      )
),
numbered AS (
    SELECT
        habit_id,
        entry_date,
        (entry_date - (ROW_NUMBER() OVER (PARTITION BY habit_id ORDER BY entry_date))::int) AS grp
    FROM done
),
islands AS (
    SELECT habit_id, grp, MAX(entry_date) AS last_date, COUNT(*) AS len
    FROM numbered
    GROUP BY habit_id, grp
)
SELECT
    habit_id,
    COALESCE(MAX(CASE WHEN last_date >= $3::date - 1 THEN len ELSE 0 END), 0)::int AS streak,
    COALESCE(BOOL_OR(last_date = $3::date), false)::boolean AS done_today
FROM islands
GROUP BY habit_id;

-- name: ReadingStreak :one
-- Streak for derived-tilawah habits: a date counts as done when the user has
-- any reading activity that day.
WITH done AS (
    -- One row per date: the stats table has one row per (date, scope).
    SELECT DISTINCT activity_date AS entry_date
    FROM user_daily_reading_stats
    WHERE user_id = $1
      AND session_count > 0
      AND activity_date <= $2
),
numbered AS (
    SELECT
        entry_date,
        (entry_date - (ROW_NUMBER() OVER (ORDER BY entry_date))::int) AS grp
    FROM done
),
islands AS (
    SELECT grp, MAX(entry_date) AS last_date, COUNT(*) AS len
    FROM numbered
    GROUP BY grp
)
SELECT
    COALESCE(MAX(CASE WHEN last_date >= $2::date - 1 THEN len ELSE 0 END), 0)::int AS streak,
    COALESCE(BOOL_OR(last_date = $2::date), false)::boolean AS done_today;

-- name: HabitHasEntryBefore :one
-- Guards moving start_date later than progress the user already has.
SELECT EXISTS (
    SELECT 1
    FROM habit_entries
    WHERE habit_id = $1 AND entry_date < $2
);

-- name: DeleteHabit :execrows
-- Hard delete; habit_entries cascade. Returns rows affected so the usecase can
-- answer 404 without a separate ownership read.
DELETE FROM habits
WHERE id = $1 AND user_id = $2;

-- name: ListPrayerLogsByDate :many
SELECT prayer_key
FROM prayer_logs
WHERE user_id = $1 AND prayer_date = $2;

-- name: CountPrayerLogs :one
SELECT COUNT(*)
FROM prayer_logs
WHERE user_id = $1 AND prayer_date = $2;

-- name: InsertPrayerLog :exec
INSERT INTO prayer_logs (user_id, prayer_date, prayer_key)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, prayer_date, prayer_key) DO NOTHING;

-- name: DeletePrayerLog :exec
DELETE FROM prayer_logs
WHERE user_id = $1 AND prayer_date = $2 AND prayer_key = $3;

-- name: ListReadingActivityDates :many
SELECT activity_date
FROM user_daily_reading_stats
WHERE user_id = $1
  AND session_count > 0
  AND activity_date BETWEEN $2 AND $3
GROUP BY activity_date
ORDER BY activity_date DESC
LIMIT $4 OFFSET $5;

-- name: CountReadingActivityDates :one
SELECT COUNT(*)
FROM (
    SELECT activity_date
    FROM user_daily_reading_stats
    WHERE user_id = $1
      AND session_count > 0
      AND activity_date BETWEEN $2 AND $3
    GROUP BY activity_date
) activity;
