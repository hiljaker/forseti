-- name: GetBankStatementByImport :one
SELECT * FROM bank_statements
WHERE organization_id = $1 AND import_batch_id = $2;

-- name: GetBankStatement :one
SELECT * FROM bank_statements
WHERE id = $1 AND organization_id = $2;

-- name: GetBankStatementEntry :one
SELECT * FROM bank_statement_entries
WHERE id = $1 AND organization_id = $2;

-- name: ListBankStatementEntries :many
SELECT * FROM bank_statement_entries
WHERE organization_id = $1 AND bank_statement_id = $2
ORDER BY row_number;

-- name: ListBankEntriesByStatement :many
SELECT be.* FROM bank_entries be
JOIN bank_statement_entries bse
  ON bse.organization_id = be.organization_id
 AND bse.id = be.statement_entry_id
WHERE be.organization_id = $1 AND bse.bank_statement_id = $2
ORDER BY bse.row_number, be.id;

-- name: CreateBankStatementIfAbsent :one
INSERT INTO bank_statements (
    id, organization_id, bank_account_id, statement_ref, period_start, period_end,
    checksum, raw_source_id, import_batch_id, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (import_batch_id) DO NOTHING
RETURNING *;

-- name: UpdateBankStatementStatus :one
UPDATE bank_statements
SET status = $3
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: CreateBankStatementEntryIfAbsent :one
INSERT INTO bank_statement_entries (
    id, organization_id, bank_statement_id, row_number, value_date, booking_date,
    effective_date, direction, amount_minor, currency, reference, description,
    balance_minor, row_hash, raw_source_id, import_batch_id, raw_row_id, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
ON CONFLICT (bank_statement_id, row_number) DO NOTHING
RETURNING *;

-- name: GetBankStatementEntryByRow :one
SELECT * FROM bank_statement_entries
WHERE organization_id = $1 AND bank_statement_id = $2 AND row_number = $3;

-- name: CreateBankEntryIfAbsent :one
INSERT INTO bank_entries (
    id, organization_id, bank_account_id, statement_entry_id, entry_type, direction,
    amount_minor, currency, effective_date, reference, raw_source_id, import_batch_id,
    raw_row_id, provenance, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
ON CONFLICT (statement_entry_id) DO NOTHING
RETURNING *;

-- name: GetBankEntryByStatementEntry :one
SELECT * FROM bank_entries
WHERE organization_id = $1 AND statement_entry_id = $2;

-- name: GetBankEntry :one
SELECT * FROM bank_entries
WHERE id = $1 AND organization_id = $2;

-- name: ListBankEntries :many
SELECT * FROM bank_entries
WHERE organization_id = $1
  AND (sqlc.narg('bank_account_id')::uuid IS NULL OR bank_account_id = sqlc.narg('bank_account_id')::uuid)
  AND (sqlc.narg('entry_type')::text IS NULL OR entry_type = sqlc.narg('entry_type')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('from_date')::date IS NULL OR effective_date >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR effective_date <= sqlc.narg('to_date')::date)
ORDER BY effective_date DESC, created_at DESC, id DESC
LIMIT $2;

-- name: SumBankEntriesByType :many
SELECT entry_type, direction, COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM bank_entries
WHERE organization_id = $1
  AND bank_account_id = $2
  AND status = 'active'
  AND effective_date >= $3
  AND effective_date <= $4
GROUP BY entry_type, direction;

-- name: UpdateBankEntryType :one
UPDATE bank_entries
SET entry_type = $3
WHERE id = $1 AND organization_id = $2 AND status = 'active'
RETURNING *;

-- name: GetPayoutReturnByBankEntry :one
SELECT * FROM payout_returns
WHERE organization_id = $1 AND bank_entry_id = $2;

-- name: ListBankStatementEntriesWithBalance :many
SELECT * FROM bank_statement_entries
WHERE organization_id = $1
  AND bank_statement_id = $2
  AND balance_minor IS NOT NULL
ORDER BY row_number;

-- name: GetOpenBankStatementException :one
SELECT * FROM exception_cases
WHERE organization_id = $1
  AND type = 'bank_balance_mismatch'
  AND entity_type = 'bank_statement'
  AND entity_id = $2
  AND currency = $3
  AND status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
ORDER BY opened_at DESC
LIMIT 1;

-- name: UpdateBankStatementException :one
UPDATE exception_cases
SET amount_minor = $3,
    evidence = $4
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: ResolveBankStatementException :one
UPDATE exception_cases
SET status = 'resolved',
    resolved_at = now(),
    resolution_type = $3,
    resolution_note = $4
WHERE id = $1 AND organization_id = $2
RETURNING *;
