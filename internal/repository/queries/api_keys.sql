-- name: CreateAPIKey :one
INSERT INTO api_keys (id, organization_id, name, key_hash, role, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetAPIKey :one
SELECT * FROM api_keys WHERE id = $1 AND organization_id = $2;

-- name: GetAPIKeyByHash :one
SELECT * FROM api_keys WHERE key_hash = $1;

-- name: ListAPIKeys :many
SELECT * FROM api_keys WHERE organization_id = $1 ORDER BY created_at DESC, id DESC;

-- name: RevokeAPIKey :one
UPDATE api_keys
SET status = 'revoked',
    revoked_at = COALESCE(revoked_at, now())
WHERE id = $1 AND organization_id = $2
RETURNING *;
