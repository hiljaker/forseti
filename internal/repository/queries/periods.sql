-- name: CreatePeriod :one
INSERT INTO periods (
    id, organization_id, start_date, end_date, timezone, status, version
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetPeriod :one
SELECT * FROM periods
WHERE id = $1 AND organization_id = $2;

-- name: ListPeriods :many
SELECT * FROM periods
WHERE organization_id = $1
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
ORDER BY start_date DESC, id DESC
LIMIT $2;
