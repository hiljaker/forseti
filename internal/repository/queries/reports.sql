-- name: ReportPaymentSummary :one
SELECT
    COALESCE(SUM(expected_amount_minor) FILTER (WHERE status <> 'void'), 0)::bigint AS expected_minor,
    COALESCE(SUM(amount_allocated_minor) FILTER (WHERE status <> 'void'), 0)::bigint AS matched_minor,
    COALESCE(SUM(amount_unallocated_minor) FILTER (WHERE status IN ('open', 'partially_paid')), 0)::bigint AS pending_minor
FROM expected_payments
WHERE organization_id = $1
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('from_time')::timestamptz IS NULL OR due_at >= sqlc.narg('from_time')::timestamptz)
  AND (sqlc.narg('to_time')::timestamptz IS NULL OR due_at < sqlc.narg('to_time')::timestamptz);

-- name: ReportSettlementSummary :one
SELECT
    COALESCE(SUM(gross_minor), 0)::bigint AS gross_minor,
    COALESCE(SUM(fee_minor), 0)::bigint AS fee_minor,
    COALESCE(SUM(tax_minor), 0)::bigint AS tax_minor,
    COALESCE(SUM(net_minor), 0)::bigint AS net_minor,
    COUNT(*)::int AS batch_count
FROM settlement_batches
WHERE organization_id = $1
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('from_time')::timestamptz IS NULL OR occurred_at >= sqlc.narg('from_time')::timestamptz)
  AND (sqlc.narg('to_time')::timestamptz IS NULL OR occurred_at < sqlc.narg('to_time')::timestamptz);

-- name: ReportBankSummary :one
WITH credits AS (
    SELECT b.amount_minor
    FROM bank_entries b
    WHERE b.organization_id = $1
      AND b.entry_type = 'bank_credit'
      AND b.direction = 'in'
      AND b.status = 'active'
      AND (sqlc.narg('from_date')::date IS NULL OR b.effective_date >= sqlc.narg('from_date')::date)
      AND (sqlc.narg('to_date')::date IS NULL OR b.effective_date <= sqlc.narg('to_date')::date)
),
matched AS (
    SELECT COALESCE(SUM(bm.amount_minor), 0)::bigint AS matched_minor
    FROM bank_matches bm
    JOIN bank_entries b
      ON b.organization_id = bm.organization_id
     AND b.id = bm.bank_entry_id
    WHERE bm.organization_id = $1
      AND bm.status = 'active'
      AND b.entry_type = 'bank_credit'
      AND (sqlc.narg('from_date')::date IS NULL OR b.effective_date >= sqlc.narg('from_date')::date)
      AND (sqlc.narg('to_date')::date IS NULL OR b.effective_date <= sqlc.narg('to_date')::date)
)
SELECT
    COALESCE((SELECT SUM(amount_minor) FROM credits), 0)::bigint AS credit_minor,
    COALESCE((SELECT matched_minor FROM matched), 0)::bigint AS matched_minor;

-- name: ReportExceptionSummaryByLayer :many
SELECT
    ec.layer,
    COUNT(*) FILTER (
        WHERE ec.status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
    )::int AS open_count,
    COALESCE(SUM(ec.amount_minor) FILTER (
        WHERE ec.status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
    ), 0)::bigint AS open_amount_minor
FROM exception_cases ec
LEFT JOIN reconciliation_runs r
  ON r.organization_id = ec.organization_id
 AND r.id = ec.run_id
LEFT JOIN expected_payments ep
  ON ec.entity_type = 'expected_payment'
 AND ep.organization_id = ec.organization_id
 AND ep.id = ec.entity_id
WHERE ec.organization_id = $1
  AND (sqlc.narg('layer')::text IS NULL OR ec.layer = sqlc.narg('layer')::text)
  AND (
      sqlc.narg('provider_account_id')::uuid IS NULL
      OR COALESCE(r.provider_account_id, ep.provider_account_id) = sqlc.narg('provider_account_id')::uuid
  )
  AND (
      sqlc.narg('period_id')::uuid IS NULL
      OR (r.period_id IS NOT NULL AND r.period_id = sqlc.narg('period_id')::uuid)
      OR (r.period_id IS NULL AND ec.opened_at >= sqlc.narg('from_time')::timestamptz AND ec.opened_at < sqlc.narg('to_time')::timestamptz)
  )
GROUP BY ec.layer
ORDER BY ec.layer;

-- name: ListOpenExceptionsForReport :many
SELECT ec.id, ec.layer, ec.severity, ec.status, ec.opened_at, ec.due_at, ec.assignee_id
FROM exception_cases ec
LEFT JOIN reconciliation_runs r
  ON r.organization_id = ec.organization_id
 AND r.id = ec.run_id
LEFT JOIN expected_payments ep
  ON ec.entity_type = 'expected_payment'
 AND ep.organization_id = ec.organization_id
 AND ep.id = ec.entity_id
WHERE ec.organization_id = $1
  AND ec.status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
  AND (sqlc.narg('layer')::text IS NULL OR ec.layer = sqlc.narg('layer')::text)
  AND (
      sqlc.narg('provider_account_id')::uuid IS NULL
      OR COALESCE(r.provider_account_id, ep.provider_account_id) = sqlc.narg('provider_account_id')::uuid
  )
  AND (
      sqlc.narg('period_id')::uuid IS NULL
      OR (r.period_id IS NOT NULL AND r.period_id = sqlc.narg('period_id')::uuid)
      OR (r.period_id IS NULL AND ec.opened_at >= sqlc.narg('from_time')::timestamptz AND ec.opened_at < sqlc.narg('to_time')::timestamptz)
  )
ORDER BY ec.opened_at, ec.id;

-- name: ReportLatestRun :one
SELECT * FROM reconciliation_runs
WHERE organization_id = $1
  AND (sqlc.narg('period_id')::uuid IS NULL OR period_id = sqlc.narg('period_id')::uuid)
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('layer')::text IS NULL OR layer = sqlc.narg('layer')::text)
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: ListSettlementVarianceRows :many
SELECT
    b.id,
    b.provider_account_id,
    b.batch_ref,
    b.period_start,
    b.period_end,
    b.currency,
    b.gross_minor,
    b.fee_minor,
    b.tax_minor,
    b.net_minor,
    b.status,
    b.occurred_at,
    COALESCE(e.evidence, '{}'::jsonb) AS discrepancy_evidence
FROM settlement_batches b
LEFT JOIN LATERAL (
    SELECT ec.evidence
    FROM exception_cases ec
    WHERE ec.organization_id = b.organization_id
      AND ec.entity_type = 'settlement_batch'
      AND ec.entity_id = b.id
      AND ec.reason_code = 'FEE_DISCREPANCY'
    ORDER BY ec.opened_at DESC, ec.id DESC
    LIMIT 1
) e ON true
WHERE b.organization_id = $1
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR b.provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('from_time')::timestamptz IS NULL OR b.occurred_at >= sqlc.narg('from_time')::timestamptz)
  AND (sqlc.narg('to_time')::timestamptz IS NULL OR b.occurred_at < sqlc.narg('to_time')::timestamptz)
ORDER BY b.occurred_at DESC, b.id DESC
LIMIT 500;

-- name: ListExceptionsForReportExport :many
SELECT ec.*
FROM exception_cases ec
LEFT JOIN reconciliation_runs r
  ON r.organization_id = ec.organization_id
 AND r.id = ec.run_id
LEFT JOIN expected_payments ep
  ON ec.entity_type = 'expected_payment'
 AND ep.organization_id = ec.organization_id
 AND ep.id = ec.entity_id
WHERE ec.organization_id = $1
  AND (sqlc.narg('layer')::text IS NULL OR ec.layer = sqlc.narg('layer')::text)
  AND (sqlc.narg('status')::text IS NULL OR ec.status = sqlc.narg('status')::text)
  AND (sqlc.narg('severity')::text IS NULL OR ec.severity = sqlc.narg('severity')::text)
  AND (sqlc.narg('assignee_id')::uuid IS NULL OR ec.assignee_id = sqlc.narg('assignee_id')::uuid)
  AND (
      sqlc.narg('provider_account_id')::uuid IS NULL
      OR COALESCE(r.provider_account_id, ep.provider_account_id) = sqlc.narg('provider_account_id')::uuid
  )
  AND (
      sqlc.narg('period_id')::uuid IS NULL
      OR (r.period_id IS NOT NULL AND r.period_id = sqlc.narg('period_id')::uuid)
      OR (r.period_id IS NULL AND ec.opened_at >= sqlc.narg('from_time')::timestamptz AND ec.opened_at < sqlc.narg('to_time')::timestamptz)
  )
ORDER BY ec.opened_at DESC, ec.id DESC
LIMIT 10000;

-- name: ListBankAccountStatusRows :many
WITH provider_accounts AS (
    SELECT DISTINCT bank_account_id
    FROM payouts
    WHERE organization_id = $1
      AND sqlc.narg('provider_account_id')::uuid IS NOT NULL
      AND provider_account_id = sqlc.narg('provider_account_id')::uuid
),
entry_sums AS (
    SELECT bank_account_id,
           COALESCE(SUM(amount_minor) FILTER (WHERE entry_type = 'bank_credit' AND status = 'active'), 0)::bigint AS bank_credit_minor,
           COALESCE(SUM(amount_minor) FILTER (WHERE entry_type = 'bank_fee_debit' AND status = 'active'), 0)::bigint AS bank_fee_minor,
           COALESCE(SUM(amount_minor) FILTER (WHERE entry_type = 'bank_return_debit' AND status = 'active'), 0)::bigint AS bank_return_minor,
           COALESCE(SUM(amount_minor) FILTER (WHERE entry_type = 'bank_adjustment_credit' AND status = 'active'), 0)::bigint AS adjustment_credit_minor,
           COALESCE(SUM(amount_minor) FILTER (WHERE entry_type = 'bank_adjustment_debit' AND status = 'active'), 0)::bigint AS adjustment_debit_minor
    FROM bank_entries
    WHERE organization_id = $1
      AND (sqlc.narg('from_date')::date IS NULL OR effective_date >= sqlc.narg('from_date')::date)
      AND (sqlc.narg('to_date')::date IS NULL OR effective_date <= sqlc.narg('to_date')::date)
    GROUP BY bank_account_id
),
match_sums AS (
    SELECT be.bank_account_id,
           COALESCE(SUM(bm.amount_minor), 0)::bigint AS matched_minor
    FROM bank_matches bm
    JOIN bank_entries be
      ON be.organization_id = bm.organization_id
     AND be.id = bm.bank_entry_id
    WHERE bm.organization_id = $1
      AND bm.status = 'active'
      AND (sqlc.narg('from_date')::date IS NULL OR be.effective_date >= sqlc.narg('from_date')::date)
      AND (sqlc.narg('to_date')::date IS NULL OR be.effective_date <= sqlc.narg('to_date')::date)
    GROUP BY be.bank_account_id
)
SELECT
    ba.id AS bank_account_id,
    ba.bank_name,
    ba.currency,
    COALESCE(es.bank_credit_minor, 0)::bigint AS bank_credit_minor,
    COALESCE(es.bank_fee_minor, 0)::bigint AS bank_fee_minor,
    COALESCE(es.bank_return_minor, 0)::bigint AS bank_return_minor,
    COALESCE(es.adjustment_credit_minor, 0)::bigint AS adjustment_credit_minor,
    COALESCE(es.adjustment_debit_minor, 0)::bigint AS adjustment_debit_minor,
    COALESCE(ms.matched_minor, 0)::bigint AS matched_minor
FROM bank_accounts ba
LEFT JOIN entry_sums es ON es.bank_account_id = ba.id
LEFT JOIN match_sums ms ON ms.bank_account_id = ba.id
WHERE ba.organization_id = $1
  AND (sqlc.narg('bank_account_id')::uuid IS NULL OR ba.id = sqlc.narg('bank_account_id')::uuid)
  AND (
      sqlc.narg('provider_account_id')::uuid IS NULL
      OR ba.id IN (SELECT bank_account_id FROM provider_accounts)
  )
ORDER BY ba.bank_name, ba.id;
