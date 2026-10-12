-- name: GetUserTimezone :one
SELECT timezone
FROM users
WHERE id = $1
LIMIT 1;

-- name: UpdateUserTimezone :one
UPDATE users
SET timezone = $2, updated_at = now()
WHERE id = $1
RETURNING timezone;
