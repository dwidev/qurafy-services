-- name: ListMenstrualCycles :many
SELECT id, user_id, started_on, ended_on, note, created_at, updated_at
FROM menstrual_cycles
WHERE user_id = $1
ORDER BY started_on DESC;

-- name: FindMenstrualCycleByIDForUser :one
SELECT id, user_id, started_on, ended_on, note, created_at, updated_at
FROM menstrual_cycles
WHERE id = $1
  AND user_id = $2;

-- name: FindOpenMenstrualCycle :one
SELECT id, user_id, started_on, ended_on, note, created_at, updated_at
FROM menstrual_cycles
WHERE user_id = $1
  AND ended_on IS NULL
ORDER BY started_on DESC
LIMIT 1;

-- name: FindMenstrualCycleByStartedOn :one
SELECT id, user_id, started_on, ended_on, note, created_at, updated_at
FROM menstrual_cycles
WHERE user_id = $1
  AND started_on = $2;

-- name: CreateMenstrualCycle :one
INSERT INTO menstrual_cycles (user_id, started_on, ended_on, note)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, started_on, ended_on, note, created_at, updated_at;

-- name: UpdateMenstrualCycle :one
UPDATE menstrual_cycles
SET started_on = $2,
    ended_on = $3,
    note = $4,
    updated_at = now()
WHERE id = $1
  AND user_id = $5
RETURNING id, user_id, started_on, ended_on, note, created_at, updated_at;

-- name: DeleteMenstrualCycle :execrows
DELETE FROM menstrual_cycles
WHERE id = $1
  AND user_id = $2;
