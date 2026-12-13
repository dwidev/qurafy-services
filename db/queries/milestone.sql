-- name: CreateMilestoneRollupIfMissing :exec
INSERT INTO user_milestone_rollups (user_id)
VALUES ($1)
ON CONFLICT (user_id) DO NOTHING;

-- name: FindMilestoneRollup :one
SELECT
    user_id,
    completed_juz,
    schedules_completed,
    khatam_count,
    longest_streak_days,
    backfilled_at,
    updated_at
FROM user_milestone_rollups
WHERE user_id = $1;

-- name: LockMilestoneRollup :one
SELECT
    user_id,
    completed_juz,
    schedules_completed,
    khatam_count,
    longest_streak_days,
    backfilled_at,
    updated_at
FROM user_milestone_rollups
WHERE user_id = $1
FOR UPDATE;

-- name: UpsertMilestoneRollup :exec
INSERT INTO user_milestone_rollups (
    user_id,
    completed_juz,
    schedules_completed,
    khatam_count,
    longest_streak_days,
    backfilled_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
ON CONFLICT (user_id) DO UPDATE SET
    completed_juz = EXCLUDED.completed_juz,
    schedules_completed = EXCLUDED.schedules_completed,
    khatam_count = EXCLUDED.khatam_count,
    longest_streak_days = EXCLUDED.longest_streak_days,
    -- Backfill hanya sekali; event sesudahnya tidak boleh menghapus penandanya.
    backfilled_at = COALESCE(user_milestone_rollups.backfilled_at, EXCLUDED.backfilled_at),
    updated_at = now();

-- name: ListCompletedScheduleRanges :many
SELECT
    ps.plan_id,
    kp.status AS plan_status,
    ps.start_position,
    ps.end_position
FROM plan_schedules ps
JOIN khatam_plans kp ON kp.id = ps.plan_id
WHERE kp.user_id = $1
  AND ps.status = 'completed';

-- name: GetUserReadingLongestStreak :one
SELECT longest_streak
FROM user_reading_streaks
WHERE user_id = $1;

-- name: GetUserCreatedAt :one
SELECT created_at
FROM users
WHERE id = $1;

-- name: ListPersonalSessionStartTimes :many
SELECT rs.started_at
FROM reading_sessions rs
JOIN plan_schedules ps ON ps.id = rs.schedule_id
JOIN khatam_plans kp ON kp.id = ps.plan_id
WHERE kp.user_id = $1
  AND rs.scope = 'personal'
ORDER BY rs.started_at ASC;

-- name: ListCompletedPersonalPlanTimes :many
SELECT id, completed_at
FROM khatam_plans
WHERE user_id = $1
  AND status = 'completed'
  AND completed_at IS NOT NULL
ORDER BY completed_at ASC;

-- name: ListMilestoneTrophies :many
SELECT code, unlocked_at
FROM user_special_trophies
WHERE user_id = $1
ORDER BY unlocked_at ASC, code ASC;

-- name: InsertMilestoneTrophy :execrows
INSERT INTO user_special_trophies (user_id, code, unlocked_at)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, code) DO NOTHING;

-- name: ListPendingMilestoneTrophies :many
SELECT code
FROM user_special_trophies
WHERE user_id = $1
  AND notified_at IS NULL
ORDER BY unlocked_at ASC, code ASC;

-- name: MarkMilestoneTrophiesNotified :execrows
UPDATE user_special_trophies
SET notified_at = sqlc.arg(notified_at)
WHERE user_id = sqlc.arg(user_id)
  AND code = ANY(sqlc.arg(codes)::text[])
  AND notified_at IS NULL;

-- name: DeleteMilestoneTrophy :execrows
DELETE FROM user_special_trophies
WHERE user_id = $1
  AND code = $2;
