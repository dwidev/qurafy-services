-- name: FindUserByFirebaseUID :one
SELECT id, firebase_uid, name, email, image, timezone, created_at, updated_at
FROM users WHERE firebase_uid = $1 LIMIT 1;

-- name: FindUserByID :one
SELECT id, firebase_uid, name, email, image, timezone, created_at, updated_at
FROM users WHERE id = $1 LIMIT 1;

-- name: CreateUser :one
INSERT INTO users (id, firebase_uid, name, email, image, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, now(), now())
RETURNING id, firebase_uid, name, email, image, timezone, created_at, updated_at;

-- name: DeleteUserByID :execrows
DELETE FROM users WHERE id = $1;

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (id, user_id, token_hash, expires_at, family_id)
VALUES ($1, $2, $3, $4, $5);

-- name: FindRefreshTokenForUpdate :one
SELECT id, user_id, token_hash, expires_at, revoked_at, family_id, created_at
FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE;

-- name: FindRefreshTokenByIDForUpdate :one
SELECT id, user_id, token_hash, expires_at, revoked_at, family_id, created_at
FROM refresh_tokens WHERE id = $1 FOR UPDATE;

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeRefreshTokenByUserAndHash :exec
UPDATE refresh_tokens
SET revoked_at = now()
WHERE token_hash = $1 AND user_id = $2 AND revoked_at IS NULL;

-- name: RevokeRefreshTokensByUserID :exec
UPDATE refresh_tokens
SET revoked_at = now()
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = now()
WHERE family_id = $1 AND revoked_at IS NULL;
