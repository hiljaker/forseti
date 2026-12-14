-- name: LockBankEntry :one
SELECT * FROM bank_entries
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: LockFinancialEntry :one
SELECT * FROM financial_entries
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: ListBankCreditsForMatching :many
SELECT b.*,
       COALESCE(SUM(m.amount_minor) FILTER (WHERE m.status = 'active'), 0)::bigint AS matched_minor
FROM bank_entries b
LEFT JOIN bank_matches m
  ON m.organization_id = b.organization_id
 AND m.bank_entry_id = b.id
WHERE b.organization_id = $1
  AND b.bank_account_id = $2
  AND b.entry_type = 'bank_credit'
  AND b.direction = 'in'
  AND b.status = 'active'
  AND b.effective_date >= $3
  AND b.effective_date <= $4
GROUP BY b.id
ORDER BY b.effective_date, b.id
LIMIT 5001;

-- name: ListPayoutDebitsForMatching :many
SELECT f.*,
       COALESCE(SUM(m.amount_minor) FILTER (WHERE m.status = 'active'), 0)::bigint AS matched_minor
FROM financial_entries f
LEFT JOIN payouts p
  ON p.organization_id = f.organization_id
 AND p.financial_entry_id = f.id
LEFT JOIN bank_matches m
  ON m.organization_id = f.organization_id
 AND m.status = 'active'
 AND (m.financial_entry_id = f.id OR m.payout_id = p.id)
WHERE f.organization_id = $1
  AND f.provider_account_id = $2
  AND f.entry_type = 'payout_debit'
  AND f.direction = 'out'
  AND f.status = 'active'
  AND f.effective_date >= $3
  AND f.effective_date <= $4
GROUP BY f.id, p.id
ORDER BY f.effective_date, f.id
LIMIT 5001;

-- name: SumActiveBankMatchesForBankEntry :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM bank_matches
WHERE organization_id = $1 AND bank_entry_id = $2 AND status = 'active';

-- name: SumActiveBankMatchesForFinancialEntry :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM bank_matches
WHERE organization_id = $1 AND financial_entry_id = $2 AND status = 'active';

-- name: SumActiveBankMatchesForPayout :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM bank_matches
WHERE organization_id = $1 AND payout_id = $2 AND status = 'active';

-- name: CreateBankMatch :one
INSERT INTO bank_matches (
    id, organization_id, bank_entry_id, financial_entry_id, payout_id,
    amount_minor, run_id, match_group_id, rule_id, rule_version,
    actor_type, actor_id, status, evidence
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: UpdateBankStatementEntryStatus :exec
UPDATE bank_statement_entries
SET status = $3
WHERE id = $1 AND organization_id = $2;

-- name: ListBankMatchesByRun :many
SELECT * FROM bank_matches
WHERE organization_id = $1 AND run_id = $2
ORDER BY created_at, id;

-- name: CountBankMatchesForRun :one
SELECT COUNT(*)::int AS total
FROM bank_matches
WHERE organization_id = $1 AND run_id = $2 AND status = 'active';
