-- name: CreateJoinRequest :one
INSERT INTO organization_join_requests (id, organization_id, email, name, password_hash, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetPendingJoinRequestByEmail :one
SELECT * FROM organization_join_requests
WHERE organization_id = $1
  AND email = $2
  AND status = 'pending';

-- name: ListPendingJoinRequests :many
SELECT * FROM organization_join_requests
WHERE organization_id = $1
  AND status = 'pending'
ORDER BY requested_at, id
LIMIT $2;

-- name: GetJoinRequestForUpdate :one
SELECT * FROM organization_join_requests
WHERE id = $1
  AND organization_id = $2
FOR UPDATE;

-- name: ApproveJoinRequest :one
UPDATE organization_join_requests
SET status = 'approved',
    assigned_role = $3,
    reviewed_by = $4,
    reviewed_at = now()
WHERE id = $1
  AND organization_id = $2
  AND status = 'pending'
RETURNING *;

-- name: RejectJoinRequest :one
UPDATE organization_join_requests
SET status = 'rejected',
    reviewed_by = $3,
    reviewed_at = now()
WHERE id = $1
  AND organization_id = $2
  AND status = 'pending'
RETURNING *;
