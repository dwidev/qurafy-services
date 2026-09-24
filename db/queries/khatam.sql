-- name: CreateKhatamPlan :one
INSERT INTO khatam_plans (id, user_id, name, start_position, start_source, start_date, target_date, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
RETURNING id, user_id, name, start_position, start_source, start_date, target_date, status, completed_at, total_reading_seconds, total_days, last_regenerated_at, created_at, updated_at;

-- name: FindActiveKhatamPlanByUserID :one
SELECT id, user_id, name, start_position, start_source, start_date, target_date, status, completed_at, total_reading_seconds, total_days, last_regenerated_at, created_at, updated_at
FROM khatam_plans
WHERE user_id = $1 AND status = 'active'
LIMIT 1;

-- name: FindKhatamPlanByID :one
SELECT id, user_id, name, start_position, start_source, start_date, target_date, status, completed_at, total_reading_seconds, total_days, last_regenerated_at, created_at, updated_at
FROM khatam_plans
WHERE id = $1
LIMIT 1;

-- name: FindKhatamSchedulesByPlanID :many
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1
ORDER BY day_number;

-- name: FindKhatamSchedulesByPlanIDPaginated :many
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1
  AND (
    sqlc.arg(status)::text = 'all'
    OR (sqlc.arg(status)::text = 'completed' AND status = 'completed')
    OR (sqlc.arg(status)::text = 'upcoming' AND (status IS NULL OR status != 'completed'))
  )
ORDER BY day_number
LIMIT $2 OFFSET $3;

-- name: CountKhatamSchedulesByPlanID :one
SELECT count(*)
FROM plan_schedules
WHERE plan_id = $1
  AND (
    sqlc.arg(status)::text = 'all'
    OR (sqlc.arg(status)::text = 'completed' AND status = 'completed')
    OR (sqlc.arg(status)::text = 'upcoming' AND (status IS NULL OR status != 'completed'))
  );

-- name: GetKhatamPlanSchedulesSummary :one
SELECT
    count(*)::int AS total,
    count(*) FILTER (WHERE status IS NULL OR status != 'completed')::int AS upcoming,
    count(*) FILTER (WHERE status = 'completed')::int AS completed
FROM plan_schedules
WHERE plan_id = $1;

-- name: GetKhatamPlanProgressStats :one
SELECT
    count(*)::int AS total_days,
    count(*) FILTER (WHERE status = 'completed')::int AS completed_days
FROM plan_schedules
WHERE plan_id = $1;

-- name: FindKhatamConsistencyByPlanID :many
SELECT day_number, scheduled_date, status
FROM plan_schedules
WHERE plan_id = $1
ORDER BY day_number;

-- name: FindKhatamScheduleByID :one
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE id = $1
LIMIT 1;

-- name: CreateKhatamSchedule :one
INSERT INTO plan_schedules (id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
RETURNING id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at;

-- name: CreateKhatamSession :one
INSERT INTO reading_sessions (id, schedule_id, start_position, end_position, started_at, ended_at, duration_seconds, request_id, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
RETURNING id, schedule_id, start_position, end_position, started_at, ended_at, duration_seconds, request_id, created_at;

-- name: FindTodayScheduleByPlanID :one
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1 AND scheduled_date = $2
LIMIT 1;

-- name: FindNextUpcomingScheduleByPlanID :one
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1 AND scheduled_date > $2 AND (status IS NULL OR status != 'completed')
ORDER BY day_number ASC
LIMIT 1;

-- name: FindLastCompletedScheduleByPlanID :one
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
FROM plan_schedules
WHERE plan_id = $1 AND status = 'completed'
ORDER BY day_number DESC
LIMIT 1;

-- name: FindKhatamSessionsByScheduleID :many
SELECT id, schedule_id, start_position, end_position, started_at, ended_at, duration_seconds, request_id, created_at
FROM reading_sessions
WHERE schedule_id = $1
ORDER BY started_at ASC, created_at ASC;

-- name: FindKhatamSessionsByScheduleIDs :many
SELECT id, schedule_id, start_position, end_position, started_at, ended_at, duration_seconds, request_id, created_at
FROM reading_sessions
WHERE schedule_id = ANY($1::uuid[])
ORDER BY started_at ASC, created_at ASC;

-- name: FindKhatamSessionsByPlanID :many
SELECT rs.id, rs.schedule_id, rs.start_position, rs.end_position, rs.started_at, rs.ended_at, rs.duration_seconds, rs.request_id, rs.created_at
FROM reading_sessions rs
JOIN plan_schedules ps ON rs.schedule_id = ps.id
WHERE ps.plan_id = $1
ORDER BY rs.started_at ASC, rs.created_at ASC;

-- name: FindKhatamSessionByID :one
SELECT id, schedule_id, start_position, end_position, started_at, ended_at, duration_seconds, request_id, created_at
FROM reading_sessions
WHERE id = $1
LIMIT 1;

-- name: UpdateKhatamPlanStatus :exec
UPDATE khatam_plans SET status = $2, updated_at = now() WHERE id = $1;

-- name: UpdateKhatamPlanTargetDate :exec
UPDATE khatam_plans SET target_date = $2, last_regenerated_at = now(), updated_at = now() WHERE id = $1;

-- name: UpdateKhatamScheduleStatus :exec
UPDATE plan_schedules SET status = $2, updated_at = now() WHERE id = $1;

-- name: DeleteFutureKhatamSchedules :exec
DELETE FROM plan_schedules WHERE plan_id = $1 AND scheduled_date >= $2;

-- name: MarkPastSchedulesAsMissed :exec
UPDATE plan_schedules SET status = 'missed', updated_at = now()
WHERE plan_id = $1 AND scheduled_date < $2 AND status IS NULL;

-- name: CountMissedSchedulesSinceDate :one
SELECT count(*)::int
FROM plan_schedules
WHERE plan_id = $1 AND status = 'missed' AND scheduled_date >= $2;

-- name: CountTotalMissedSchedules :one
SELECT count(*)::int
FROM plan_schedules
WHERE plan_id = $1 AND status = 'missed';

-- name: CreateScheduleReflection :one
INSERT INTO schedule_reflections (
    id, schedule_id, plan_id, user_id, feeling_emoji, feeling_label, encrypted_content, encryption_iv, created_at, updated_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, now(), now()
)
ON CONFLICT (schedule_id) DO UPDATE SET
    feeling_emoji = EXCLUDED.feeling_emoji,
    feeling_label = EXCLUDED.feeling_label,
    encrypted_content = EXCLUDED.encrypted_content,
    encryption_iv = EXCLUDED.encryption_iv,
    updated_at = now()
RETURNING id, schedule_id, plan_id, user_id, feeling_emoji, feeling_label, encrypted_content, encryption_iv, created_at, updated_at;

-- name: FindReflectionByScheduleID :one
SELECT id, schedule_id, plan_id, user_id, feeling_emoji, feeling_label, encrypted_content, encryption_iv, created_at, updated_at
FROM schedule_reflections
WHERE schedule_id = $1
LIMIT 1;

-- name: FindReflectionsByScheduleIDs :many
SELECT id, schedule_id, plan_id, user_id, feeling_emoji, feeling_label, encrypted_content, encryption_iv, created_at, updated_at
FROM schedule_reflections
WHERE schedule_id = ANY($1::uuid[]);
