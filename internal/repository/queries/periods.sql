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

-- name: LockPeriod :one
SELECT * FROM periods
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: SetPeriodPendingReopen :one
UPDATE periods
SET status = 'pending_reopen',
    version = version + 1
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: DecidePeriodReopen :one
UPDATE periods
SET status = $3,
    closed_at = $4,
    closed_by = $5,
    reopened_at = $6,
    reopened_by = $7,
    version = version + 1
WHERE id = $1 AND organization_id = $2
RETURNING *;
