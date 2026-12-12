-- name: CreateIdempotencyKey :one
INSERT INTO idempotency_keys (
    id, organization_id, key, request_hash, response_status, expires_at
) VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (organization_id, key) DO NOTHING
RETURNING *;

-- name: GetIdempotencyKeyForUpdate :one
SELECT * FROM idempotency_keys
WHERE organization_id = $1 AND key = $2
FOR UPDATE;

-- name: UpdateIdempotencyKeyRequest :exec
UPDATE idempotency_keys
SET request_hash = $3,
    response_status = 0,
    response_body = NULL,
    created_at = now(),
    expires_at = $4
WHERE id = $1 AND organization_id = $2;

-- name: UpdateIdempotencyResponse :exec
UPDATE idempotency_keys
SET response_status = $3,
    response_body = $4
WHERE id = $1 AND organization_id = $2;
