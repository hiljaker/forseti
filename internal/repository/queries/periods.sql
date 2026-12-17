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

-- name: ClosePeriod :one
UPDATE periods
SET status = 'closed',
    closed_at = $3,
    closed_by = $4,
    version = version + 1
WHERE id = $1 AND organization_id = $2 AND status IN ('open', 'closing')
RETURNING *;

-- name: SummarizePeriodExceptions :one
SELECT
    COUNT(*) FILTER (
        WHERE ec.status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
          AND ec.severity = 'critical'
    )::int AS open_critical,
    COUNT(*) FILTER (
        WHERE ec.status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
          AND ec.severity = 'high'
    )::int AS open_high,
    COUNT(*) FILTER (
        WHERE ec.status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
          AND ec.severity = 'medium'
    )::int AS open_medium,
    COUNT(*) FILTER (
        WHERE ec.status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
          AND ec.severity = 'low'
    )::int AS open_low,
    COUNT(*) FILTER (
        WHERE ec.status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
    )::int AS open_total,
    COUNT(*) FILTER (WHERE ec.status IN ('resolved', 'closed'))::int AS resolved_total
FROM exception_cases ec
LEFT JOIN reconciliation_runs r
  ON r.organization_id = ec.organization_id
 AND r.id = ec.run_id
WHERE ec.organization_id = $1
  AND (
      (r.period_id IS NOT NULL AND r.period_id = $2)
      OR (r.period_id IS NULL AND ec.opened_at >= $3 AND ec.opened_at < $4)
  );

-- name: CountPeriodRuns :one
SELECT COUNT(*)::int AS total
FROM reconciliation_runs
WHERE organization_id = $1 AND period_id = $2;

-- name: LatestPeriodRunID :one
SELECT id
FROM reconciliation_runs
WHERE organization_id = $1 AND period_id = $2
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: GetOpenPeriodForLateData :one
SELECT * FROM periods
WHERE organization_id = $1 AND status = 'open'
ORDER BY start_date DESC, id DESC
LIMIT 1
FOR UPDATE;

-- name: SumPeriodGrossMinor :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM financial_entries
WHERE organization_id = $1
  AND currency = $2
  AND status = 'active'
  AND entry_type = 'payment_credit'
  AND effective_date >= $3
  AND effective_date <= $4;

-- name: CreatePriorPeriodAdjustment :one
INSERT INTO prior_period_adjustments (
    id, organization_id, original_period_id, target_period_id,
    original_financial_entry_id, financial_entry_id, provider_account_id,
    amount_minor, currency, direction, reason, evidence, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;
