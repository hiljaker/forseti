-- name: CreateExceptionCaseWithDue :one
INSERT INTO exception_cases (
    id, organization_id, layer, type, reason_code, severity, status,
    entity_type, entity_id, amount_minor, currency, run_id, assignee_id,
    evidence, opened_at, due_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
)
RETURNING *;

-- name: GetOpenExceptionByReason :one
SELECT * FROM exception_cases
WHERE organization_id = $1
  AND reason_code = $2
  AND entity_type = $3
  AND entity_id = $4
  AND currency = $5
  AND status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
ORDER BY opened_at DESC
LIMIT 1;

-- name: GetExceptionByReason :one
SELECT * FROM exception_cases
WHERE organization_id = $1
  AND reason_code = $2
  AND entity_type = $3
  AND entity_id = $4
  AND currency = $5
ORDER BY opened_at DESC
LIMIT 1;

-- name: CreateExceptionAction :one
INSERT INTO exception_actions (
    id, organization_id, exception_id, action, actor_type, actor_id,
    note, before, after
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: ListExceptionActions :many
SELECT * FROM exception_actions
WHERE organization_id = $1 AND exception_id = $2
ORDER BY created_at, id;

-- name: ListExceptions :many
SELECT * FROM exception_cases
WHERE organization_id = $1
  AND (sqlc.narg('layer')::text IS NULL OR layer = sqlc.narg('layer')::text)
  AND (sqlc.narg('type')::text IS NULL OR type = sqlc.narg('type')::text)
  AND (sqlc.narg('severity')::text IS NULL OR severity = sqlc.narg('severity')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('assignee_id')::uuid IS NULL OR assignee_id = sqlc.narg('assignee_id')::uuid)
  AND (
      NOT sqlc.arg('restrict_to_assignee')::boolean
      OR assignee_id IS NULL
      OR assignee_id = sqlc.narg('viewer_user_id')::uuid
  )
  AND (
      sqlc.narg('before_opened_at')::timestamptz IS NULL
      OR (opened_at, id) < (sqlc.narg('before_opened_at')::timestamptz, sqlc.narg('before_id')::uuid)
  )
ORDER BY opened_at DESC, id DESC
LIMIT $2;

-- name: LockExceptionCase :one
SELECT * FROM exception_cases
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: AssignExceptionCase :one
UPDATE exception_cases
SET assignee_id = $3,
    status = $4
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: UpdateExceptionCaseStatus :one
UPDATE exception_cases
SET status = $3
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: ResolveExceptionCase :one
UPDATE exception_cases
SET status = $3,
    resolved_at = $4,
    closed_at = $5,
    resolution_type = $6,
    resolution_note = $7,
    resolution_reason_code = $8,
    resolution_evidence = $9
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: ReopenExceptionCase :one
UPDATE exception_cases
SET status = $3,
    resolved_at = NULL,
    closed_at = NULL,
    resolution_type = NULL,
    resolution_note = NULL,
    resolution_reason_code = NULL,
    resolution_evidence = '{}'::jsonb
WHERE id = $1 AND organization_id = $2
RETURNING *;
