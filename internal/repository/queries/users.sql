-- name: CreateUser :one
INSERT INTO users (id, organization_id, email, password_hash, name, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1 AND organization_id = $2;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE organization_id = $1 AND email = $2;

-- name: CompleteUserOnboarding :one
UPDATE users
SET onboarding_completed_at = now(),
    onboarding_version = $3
WHERE id = $1 AND organization_id = $2
RETURNING *;
