-- name: CreateReconciliationRun :one
INSERT INTO reconciliation_runs (
    id, organization_id, provider_account_id, bank_account_id, period_id, layer,
    range_from, range_to, status, rule_set_hash, expected_total_minor, triggered_by,
    run_number, input_snapshot_hash
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: NextRunNumber :one
SELECT (COALESCE(MAX(run_number), 0) + 1)::int AS next_number
FROM reconciliation_runs
WHERE organization_id = $1
  AND provider_account_id = $2
  AND layer = $3
  AND (
      (sqlc.narg('period_id')::uuid IS NULL AND period_id IS NULL)
      OR period_id = sqlc.narg('period_id')::uuid
  );

-- name: CreateRunInput :one
INSERT INTO run_inputs (
    id, organization_id, run_id, source_type, source_id, checksum
) VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListRunInputs :many
SELECT * FROM run_inputs
WHERE organization_id = $1 AND run_id = $2
ORDER BY source_type, source_id, id;

-- name: ListRunRuleVersions :many
SELECT * FROM run_rule_versions
WHERE organization_id = $1 AND run_id = $2
ORDER BY rule_id;

-- name: CreateRunRuleVersion :exec
INSERT INTO run_rule_versions (
    id, organization_id, run_id, rule_id, rule_version
) VALUES ($1, $2, $3, $4, $5);

-- name: GetReconciliationRun :one
SELECT * FROM reconciliation_runs
WHERE id = $1 AND organization_id = $2;

-- name: ListReconciliationRuns :many
SELECT * FROM reconciliation_runs
WHERE organization_id = $1
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
ORDER BY created_at DESC, id DESC
LIMIT $2;

-- name: MarkReconciliationRunRunning :one
UPDATE reconciliation_runs
SET status = 'running', started_at = now(), error_message = NULL
WHERE id = $1 AND organization_id = $2 AND status = 'queued'
RETURNING *;

-- name: CompleteReconciliationRun :one
UPDATE reconciliation_runs
SET status = 'completed',
    finished_at = now(),
    exception_count = $3
WHERE id = $1 AND organization_id = $2 AND status = 'running'
RETURNING *;

-- name: FailReconciliationRun :one
UPDATE reconciliation_runs
SET status = 'failed',
    finished_at = now(),
    error_message = $3
WHERE id = $1 AND organization_id = $2 AND status IN ('queued', 'running')
RETURNING *;

-- name: ListRunRules :many
SELECT r.*
FROM matching_rules r
JOIN run_rule_versions rv
  ON rv.organization_id = r.organization_id
 AND rv.rule_id = r.id
 AND rv.rule_version = r.version
WHERE rv.organization_id = $1 AND rv.run_id = $2
ORDER BY r.priority, r.id;

-- name: ListExpectedPaymentsForMatching :many
SELECT e.*,
       COALESCE(SUM(a.amount_minor) FILTER (WHERE a.status IN ('active', 'pending_approval')), 0)::bigint AS allocated_minor
FROM expected_payments e
LEFT JOIN allocations a
  ON a.organization_id = e.organization_id
 AND a.expected_payment_id = e.id
WHERE e.organization_id = $1
  AND e.provider_account_id = $2
  AND e.status IN ('open', 'partially_paid')
  AND e.due_at >= $3
  AND e.due_at < $4
GROUP BY e.id
ORDER BY e.due_at, e.id
LIMIT 5001;

-- name: ListProviderTransactionsForMatching :many
SELECT t.*,
       COALESCE(pa.attempt_ref, '')::text AS attempt_ref,
       COALESCE(pa.provider_intent_ref, '')::text AS provider_intent_ref,
       COALESCE(SUM(a.amount_minor) FILTER (WHERE a.status IN ('active', 'pending_approval')), 0)::bigint AS allocated_minor
FROM provider_transactions t
LEFT JOIN payment_attempts pa
  ON pa.organization_id = t.organization_id
 AND pa.id = t.payment_attempt_id
LEFT JOIN allocations a
  ON a.organization_id = t.organization_id
 AND a.provider_transaction_id = t.id
WHERE t.organization_id = $1
  AND t.provider_account_id = $2
  AND t.reconciliation_status IN ('unmatched', 'partially_matched')
  AND t.occurred_at >= $3
  AND t.occurred_at < $4
GROUP BY t.id, pa.attempt_ref, pa.provider_intent_ref
ORDER BY t.occurred_at, t.id
LIMIT 5001;

-- name: SumExpectedPaymentsForRunRange :one
SELECT COALESCE(SUM(expected_amount_minor), 0)::bigint AS total
FROM expected_payments
WHERE organization_id = $1
  AND provider_account_id = $2
  AND status IN ('open', 'partially_paid')
  AND due_at >= $3
  AND due_at < $4;

-- name: GetRunAllocationSummary :one
SELECT
    COALESCE(SUM(a.amount_minor) FILTER (WHERE a.status = 'active'), 0)::bigint AS allocated_minor,
    COUNT(a.id) FILTER (WHERE a.status = 'active')::int AS allocation_count,
    COUNT(DISTINCT a.expected_payment_id) FILTER (WHERE a.status = 'active')::int AS matched_expected_count
FROM allocations a
JOIN match_groups g
  ON g.organization_id = a.organization_id
 AND g.id = a.match_group_id
WHERE g.organization_id = $1 AND g.run_id = $2;

-- name: CountMatchGroupsForRun :one
SELECT COUNT(*)::int AS total
FROM match_groups
WHERE organization_id = $1 AND run_id = $2;

-- name: CountRunExceptions :one
SELECT COUNT(*)::int AS total
FROM exception_cases
WHERE organization_id = $1 AND run_id = $2;
