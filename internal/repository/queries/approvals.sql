-- name: CreateApproval :one
INSERT INTO approvals (
    id, organization_id, entity_type, entity_id,
    requested_by_type, requested_by, payload, status, note
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetApproval :one
SELECT * FROM approvals
WHERE id = $1 AND organization_id = $2;

-- name: LockApproval :one
SELECT * FROM approvals
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: DecideApproval :one
UPDATE approvals
SET status = $3,
    approved_by_type = $4,
    approved_by = $5,
    note = $6,
    decided_at = now()
WHERE id = $1 AND organization_id = $2 AND status = 'pending'
RETURNING *;

-- name: ListApprovals :many
SELECT * FROM approvals
WHERE organization_id = $1
  AND (sqlc.narg('entity_type')::text IS NULL OR entity_type = sqlc.narg('entity_type')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
ORDER BY created_at DESC, id DESC
LIMIT $2;
