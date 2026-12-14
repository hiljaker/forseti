-- name: GetBankStatementByImport :one
SELECT * FROM bank_statements
WHERE organization_id = $1 AND import_batch_id = $2;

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
