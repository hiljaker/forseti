-- name: ReservePolicyAtDate :one
SELECT * FROM reserve_policies rp
WHERE rp.organization_id = $1
  AND rp.provider_account_id = $2
  AND rp.effective_from <= $3
  AND (
      rp.status = 'active'
      OR EXISTS (
          SELECT 1 FROM reserve_policies newer
          WHERE newer.organization_id = rp.organization_id
            AND newer.provider_account_id = rp.provider_account_id
            AND newer.effective_from > $3
            AND newer.status = 'active'
      )
  )
ORDER BY rp.effective_from DESC, rp.version DESC
LIMIT 1;

-- name: AcquireReserveLock :exec
SELECT pg_advisory_xact_lock(hashtextextended($1, 0));

-- name: CreateReserveMovement :one
INSERT INTO reserve_movements (
    id, organization_id, provider_account_id, reserve_policy_id,
    movement_type, direction, amount_minor, currency, effective_date,
    release_eligible_at, status, payout_id, financial_entry_id,
    source_financial_entry_id, source_movement_id, source_key,
    actor_type, actor_id, evidence
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13,
    $14, $15, $16, $17, $18, $19
)
RETURNING *;

-- name: GetReserveMovement :one
SELECT * FROM reserve_movements
WHERE id = $1 AND organization_id = $2;

-- name: GetReserveMovementBySourceKey :one
SELECT * FROM reserve_movements
WHERE organization_id = $1 AND source_key = $2;

-- name: LockReserveMovement :one
SELECT * FROM reserve_movements
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: ListReserveMovements :many
SELECT * FROM reserve_movements
WHERE organization_id = $1
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('movement_type')::text IS NULL OR movement_type = sqlc.narg('movement_type')::text)
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
  AND (sqlc.narg('from_date')::date IS NULL OR effective_date >= sqlc.narg('from_date')::date)
  AND (sqlc.narg('to_date')::date IS NULL OR effective_date <= sqlc.narg('to_date')::date)
ORDER BY effective_date DESC, created_at DESC, id DESC
LIMIT $2;

-- name: GetReserveBalance :one
SELECT
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'hold' AND status <> 'reversed'), 0)::bigint AS holds_minor,
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'release' AND status <> 'reversed'), 0)::bigint AS releases_minor,
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'application' AND status <> 'reversed'), 0)::bigint AS applications_minor,
    COALESCE(SUM(CASE
        WHEN movement_type = 'adjustment' AND status <> 'reversed' AND direction = 'out' THEN amount_minor
        WHEN movement_type = 'adjustment' AND status <> 'reversed' AND direction = 'in' THEN -amount_minor
        ELSE 0
    END), 0)::bigint AS adjustments_minor
FROM reserve_movements
WHERE organization_id = $1
  AND provider_account_id = $2
  AND currency = $3
  AND effective_date <= $4;

-- name: ListReserveBalances :many
SELECT
    provider_account_id,
    currency,
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'hold' AND status <> 'reversed'), 0)::bigint AS holds_minor,
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'release' AND status <> 'reversed'), 0)::bigint AS releases_minor,
    COALESCE(SUM(amount_minor) FILTER (WHERE movement_type = 'application' AND status <> 'reversed'), 0)::bigint AS applications_minor,
    COALESCE(SUM(CASE
        WHEN movement_type = 'adjustment' AND status <> 'reversed' AND direction = 'out' THEN amount_minor
        WHEN movement_type = 'adjustment' AND status <> 'reversed' AND direction = 'in' THEN -amount_minor
        ELSE 0
    END), 0)::bigint AS adjustments_minor
FROM reserve_movements
WHERE organization_id = $1
  AND effective_date <= $2
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('currency')::text IS NULL OR currency = sqlc.narg('currency')::text)
GROUP BY provider_account_id, currency
ORDER BY provider_account_id, currency;

-- name: ListReserveHoldsForUpdate :many
SELECT
    h.*,
    COALESCE(usage.used_minor, 0)::bigint AS used_minor
FROM reserve_movements h
LEFT JOIN (
    SELECT rm.source_movement_id, SUM(rm.amount_minor)::bigint AS used_minor
    FROM reserve_movements rm
    WHERE rm.organization_id = $1
      AND rm.source_movement_id IS NOT NULL
      AND rm.status <> 'reversed'
    GROUP BY rm.source_movement_id
) usage ON usage.source_movement_id = h.id
WHERE h.organization_id = $1
  AND h.provider_account_id = $2
  AND h.currency = $3
  AND h.movement_type = 'hold'
  AND h.status <> 'reversed'
ORDER BY h.effective_date, h.created_at, h.id
FOR UPDATE OF h;

-- name: SumReserveMovementUsage :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS used_minor
FROM reserve_movements
WHERE organization_id = $1
  AND source_movement_id = $2
  AND status <> 'reversed';

-- name: ListReserveApplicationMovements :many
SELECT * FROM reserve_movements
WHERE organization_id = $1
  AND movement_type = 'application'
  AND source_financial_entry_id = $2
ORDER BY created_at, id;

-- name: ListReleasableReserveHolds :many
SELECT
    h.*,
    p.release_frequency,
    p.minimum_balance_minor
FROM reserve_movements h
JOIN reserve_policies p
  ON p.organization_id = h.organization_id AND p.id = h.reserve_policy_id
WHERE h.movement_type = 'hold'
  AND h.status <> 'reversed'
  AND h.release_eligible_at IS NOT NULL
  AND h.release_eligible_at <= $1
  AND NOT EXISTS (
      SELECT 1 FROM reserve_movements r
      WHERE r.organization_id = h.organization_id
        AND r.source_movement_id = h.id
        AND r.movement_type = 'release'
        AND r.status <> 'reversed'
  )
ORDER BY h.release_eligible_at, h.created_at
LIMIT $2;

-- name: GetOpenReserveException :one
SELECT * FROM exception_cases
WHERE organization_id = $1
  AND type = $2
  AND entity_type = $3
  AND entity_id = $4
  AND currency = $5
  AND status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
ORDER BY opened_at DESC
LIMIT 1;
