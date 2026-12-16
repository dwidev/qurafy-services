-- name: ListMenstrualCycles :many
SELECT id, user_id, started_on, ended_on, note, plan_choice_applied, h_reminder_sent_at, created_at, updated_at
FROM menstrual_cycles
WHERE user_id = $1
ORDER BY started_on DESC;

-- name: FindMenstrualCycleByIDForUser :one
SELECT id, user_id, started_on, ended_on, note, plan_choice_applied, h_reminder_sent_at, created_at, updated_at
FROM menstrual_cycles
WHERE id = $1
  AND user_id = $2;

-- name: FindOpenMenstrualCycle :one
SELECT id, user_id, started_on, ended_on, note, plan_choice_applied, h_reminder_sent_at, created_at, updated_at
FROM menstrual_cycles
WHERE user_id = $1
  AND ended_on IS NULL
ORDER BY started_on DESC
LIMIT 1;

-- name: FindMenstrualCycleByStartedOn :one
SELECT id, user_id, started_on, ended_on, note, plan_choice_applied, h_reminder_sent_at, created_at, updated_at
FROM menstrual_cycles
WHERE user_id = $1
  AND started_on = $2;

-- name: CreateMenstrualCycle :one
INSERT INTO menstrual_cycles (user_id, started_on, ended_on, note)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, started_on, ended_on, note, plan_choice_applied, h_reminder_sent_at, created_at, updated_at;

-- name: UpdateMenstrualCycle :one
UPDATE menstrual_cycles
SET started_on = $2,
    ended_on = $3,
    note = $4,
    updated_at = now()
WHERE id = $1
  AND user_id = $5
RETURNING id, user_id, started_on, ended_on, note, plan_choice_applied, h_reminder_sent_at, created_at, updated_at;

-- name: FinishMenstrualCycle :one
-- Atomic finish claim: only an open cycle that has never applied a plan choice
-- can be claimed once, so a retried PATCH cannot shift the plan twice.
UPDATE menstrual_cycles
SET started_on = $2,
    ended_on = $3,
    note = $4,
    plan_choice_applied = $5,
    updated_at = now()
WHERE id = $1
  AND user_id = $6
  AND ended_on IS NULL
  AND plan_choice_applied IS NULL
RETURNING id, user_id, started_on, ended_on, note, plan_choice_applied, h_reminder_sent_at, created_at, updated_at;

-- name: DeleteMenstrualCycle :execrows
DELETE FROM menstrual_cycles
WHERE id = $1
  AND user_id = $2;

-- name: ListOpenMenstrualCyclesForReminder :many
SELECT mc.id, mc.user_id, mc.started_on, u.timezone,
       COALESCE(us.period_length_days, 7)::int AS period_length_days
FROM menstrual_cycles mc
JOIN users u ON u.id = mc.user_id
LEFT JOIN user_settings us ON us.user_id = mc.user_id
WHERE mc.ended_on IS NULL
  AND mc.h_reminder_sent_at IS NULL;

-- name: ClaimMenstrualCycleHReminder :execrows
UPDATE menstrual_cycles
SET h_reminder_sent_at = now(),
    updated_at = now()
WHERE id = $1
  AND ended_on IS NULL
  AND h_reminder_sent_at IS NULL;
