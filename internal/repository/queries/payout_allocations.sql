-- name: CreatePayoutAllocation :one
INSERT INTO payout_allocations (
    id, organization_id, payout_id, provider_transaction_id,
    settlement_batch_id, amount_minor, run_id, match_group_id, rule_id,
    rule_version, evidence, actor_type, actor_id, status
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
)
RETURNING *;

-- name: ListPayoutAllocations :many
SELECT * FROM payout_allocations
WHERE organization_id = $1 AND payout_id = $2
ORDER BY created_at, id;

-- name: SumActivePayoutAllocations :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM payout_allocations
WHERE organization_id = $1 AND payout_id = $2 AND status = 'active';

-- name: SumActivePayoutAllocationsForTransaction :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM payout_allocations
WHERE organization_id = $1
  AND provider_transaction_id = $2
  AND status = 'active';

-- name: SumActivePayoutAllocationsForBatch :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM payout_allocations
WHERE organization_id = $1
  AND settlement_batch_id = $2
  AND status = 'active';

-- name: UpdatePayoutAllocationTotals :one
UPDATE payouts
SET allocated_amount_minor = $3,
    unallocated_amount_minor = $4,
    allocation_status = $5
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: GetOpenPayoutException :one
SELECT * FROM exception_cases
WHERE organization_id = $1
  AND type = 'unallocated_payout'
  AND entity_type = 'payout'
  AND entity_id = $2
  AND currency = $3
  AND status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
ORDER BY opened_at DESC
LIMIT 1;

-- name: UpdatePayoutExceptionAmount :one
UPDATE exception_cases
SET amount_minor = $3,
    evidence = $4
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: ResolvePayoutException :one
UPDATE exception_cases
SET status = 'resolved',
    resolved_at = now(),
    resolution_type = $3,
    resolution_note = $4
WHERE id = $1 AND organization_id = $2
RETURNING *;
