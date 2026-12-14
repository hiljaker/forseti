-- name: CreateSettlementBatch :one
INSERT INTO settlement_batches (
    id, organization_id, provider_account_id, batch_ref, period_start, period_end,
    currency, gross_minor, fee_minor, tax_minor, net_minor, carry_forward_minor,
    status, occurred_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: GetSettlementBatch :one
SELECT * FROM settlement_batches
WHERE id = $1 AND organization_id = $2;

-- name: ListSettlementBatches :many
SELECT * FROM settlement_batches
WHERE organization_id = $1
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('from_date')::date IS NULL OR period_end >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR period_start <= sqlc.narg('to_date')::date)
ORDER BY period_start, id
LIMIT $2;

-- name: CreateSettlementLine :one
INSERT INTO settlement_lines (
    id, organization_id, settlement_batch_id, financial_entry_id, amount_minor, type, direction
) VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListSettlementLines :many
SELECT * FROM settlement_lines
WHERE organization_id = $1 AND settlement_batch_id = $2
ORDER BY created_at, id;

-- name: SumSettlementLinesByType :many
SELECT type, SUM(amount_minor)::bigint AS total
FROM settlement_lines
WHERE organization_id = $1 AND settlement_batch_id = $2
GROUP BY type;
