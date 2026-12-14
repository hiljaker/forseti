-- name: CreateMatchGroup :one
INSERT INTO match_groups (
    id, organization_id, run_id, layer, status, rule_version, evidence
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetMatchGroup :one
SELECT * FROM match_groups
WHERE id = $1 AND organization_id = $2;

-- name: ListMatchGroupsByRun :many
SELECT * FROM match_groups
WHERE organization_id = $1 AND run_id = $2
ORDER BY created_at, id;
