-- name: CreatePayout :one
INSERT INTO payouts (
    id, organization_id, provider_account_id, bank_account_id,
    settlement_batch_id, financial_entry_id, payout_ref, amount_minor,
    carry_forward_minor, currency, status, allocation_status, paid_at,
    allocated_amount_minor, unallocated_amount_minor, raw_source_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
)
RETURNING *;

-- name: GetPayout :one
SELECT * FROM payouts
WHERE id = $1 AND organization_id = $2;

-- name: LockPayout :one
SELECT * FROM payouts
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: GetPayoutByRef :one
SELECT * FROM payouts
WHERE organization_id = $1 AND provider_account_id = $2 AND payout_ref = $3;

-- name: GetPayoutByFinancialEntry :one
SELECT * FROM payouts
WHERE organization_id = $1 AND financial_entry_id = $2;

-- name: ListPayouts :many
SELECT * FROM payouts
WHERE organization_id = $1
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('bank_account_id')::uuid IS NULL OR bank_account_id = sqlc.narg('bank_account_id')::uuid)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('allocation_status')::text IS NULL OR allocation_status = sqlc.narg('allocation_status')::text)
  AND (sqlc.narg('from_date')::date IS NULL OR created_at >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR created_at < (sqlc.narg('to_date')::date + 1))
ORDER BY created_at DESC, id DESC
LIMIT $2;

-- name: UpdatePayoutStatus :one
UPDATE payouts
SET status = $3,
    paid_at = $4
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: SumReserveMovementsForSettlementBatch :one
WITH batch_holds AS (
    SELECT id
    FROM reserve_movements
    WHERE organization_id = $1
      AND movement_type = 'hold'
      AND source_key = 'reserve:hold:settlement:' || $2::text
)
SELECT
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'hold' AND status <> 'reversed'), 0)::bigint AS holds_minor,
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'release' AND status <> 'reversed'), 0)::bigint AS releases_minor,
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'application' AND status <> 'reversed'), 0)::bigint AS applications_minor
FROM reserve_movements rm
WHERE rm.organization_id = $1
  AND (
      rm.id IN (SELECT id FROM batch_holds)
      OR rm.source_movement_id IN (SELECT id FROM batch_holds)
  );

-- name: LinkSettlementBatchReserveMovements :execrows
WITH batch_holds AS (
    SELECT id
    FROM reserve_movements
    WHERE organization_id = $2
      AND movement_type = 'hold'
      AND source_key = 'reserve:hold:settlement:' || $3::text
)
UPDATE reserve_movements rm
SET payout_id = $1
WHERE rm.organization_id = $2
  AND rm.payout_id IS NULL
  AND (
      rm.id IN (SELECT id FROM batch_holds)
      OR rm.source_movement_id IN (SELECT id FROM batch_holds)
  );
