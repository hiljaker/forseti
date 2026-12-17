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
