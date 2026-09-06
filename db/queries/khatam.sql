-- name: CreateKhatamPlan :one
INSERT INTO khatam_plans (id, user_id, name, start_position, start_source, start_date, target_date, status, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
RETURNING id, user_id, name, start_position, start_source, start_date, target_date, status, created_at, updated_at;

-- name: FindActiveKhatamPlanByUserID :one
SELECT id, user_id, name, start_position, start_source, start_date, target_date, status, created_at, updated_at
FROM khatam_plans
WHERE user_id = $1 AND status = 'active'
LIMIT 1;

-- name: FindKhatamPlanByID :one
SELECT id, user_id, name, start_position, start_source, start_date, target_date, status, created_at, updated_at
FROM khatam_plans
WHERE id = $1
LIMIT 1;

-- name: FindKhatamSchedulesByPlanID :many
SELECT id, plan_id, day_number, scheduled_date, start_position, end_position, status, created_at, updated_at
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
