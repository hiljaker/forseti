-- name: LockExpectedPayment :one
SELECT * FROM expected_payments
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: SumAllocationsForExpectedPayment :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM allocations
WHERE organization_id = $1
  AND expected_payment_id = $2
  AND status IN ('active', 'pending_approval');

-- name: SumAllocationsForTransaction :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM allocations
WHERE organization_id = $1
  AND provider_transaction_id = $2
  AND status IN ('active', 'pending_approval');

-- name: UpdateExpectedPaymentAllocation :one
UPDATE expected_payments
SET amount_allocated_minor = $3,
    amount_unallocated_minor = $4,
    status = $5,
    reconciliation_status = $6,
    version = version + 1
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: UpdateProviderTransactionReconciliation :one
UPDATE provider_transactions
SET reconciliation_status = $3,
    version = version + 1
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: CreateExceptionCase :one
INSERT INTO exception_cases (
    id, organization_id, layer, type, reason_code, severity, status,
    entity_type, entity_id, amount_minor, currency, evidence, opened_at, due_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: GetExceptionCase :one
SELECT * FROM exception_cases WHERE id = $1 AND organization_id = $2;
