-- name: CreateFinancialEntry :one
INSERT INTO financial_entries (
    id, organization_id, provider_account_id, provider_transaction_id,
    modification_id, entry_type, direction, amount_minor, currency,
    occurred_at, effective_date, source, provenance, status, source_key
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: CreateFinancialEntryIfAbsent :one
INSERT INTO financial_entries (
    id, organization_id, provider_account_id, provider_transaction_id,
    modification_id, entry_type, direction, amount_minor, currency,
    occurred_at, effective_date, source, provenance, status, source_key
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
ON CONFLICT (organization_id, source_key) DO NOTHING
RETURNING *;

-- name: GetFinancialEntryBySourceKey :one
SELECT * FROM financial_entries
WHERE organization_id = $1 AND source_key = $2;

-- name: GetFinancialEntry :one
SELECT * FROM financial_entries
WHERE id = $1 AND organization_id = $2;

-- name: ListFinancialEntriesByRange :many
SELECT * FROM financial_entries
WHERE organization_id = $1
  AND currency = $2
  AND effective_date >= $3
  AND effective_date < $4
ORDER BY effective_date, created_at, id;
