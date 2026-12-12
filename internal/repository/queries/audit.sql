-- name: CreateAuditEvent :exec
INSERT INTO audit_events (
    id, organization_id, actor_type, actor_id, action, entity_type, entity_id,
    "before", "after", reason, request_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: ListAuditEventsByEntity :many
SELECT * FROM audit_events
WHERE organization_id = $1
  AND entity_type = $2
  AND entity_id = $3
ORDER BY created_at, id;
