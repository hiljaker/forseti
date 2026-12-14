-- name: CreateExpectedPayment :one
INSERT INTO expected_payments (
    id, organization_id, provider_account_id, merchant_order_ref, merchant_invoice_ref,
    merchant_expected_ref, expected_amount_minor, currency, status, reconciliation_status,
    amount_allocated_minor, amount_unallocated_minor, due_at, version
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: GetExpectedPayment :one
SELECT * FROM expected_payments WHERE id = $1 AND organization_id = $2;

-- name: ListExpectedPayments :many
SELECT * FROM expected_payments
WHERE organization_id = $1
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status')::text)
ORDER BY created_at DESC, id DESC;

-- name: CreatePaymentAttempt :one
INSERT INTO payment_attempts (
    id, organization_id, expected_payment_id, attempt_ref, provider_intent_ref,
    payment_method, requested_amount_minor, currency, status, retry_of_attempt_id,
    created_at, completed_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: GetPaymentAttempt :one
SELECT * FROM payment_attempts WHERE id = $1 AND organization_id = $2;

-- name: UpdatePaymentAttemptStatus :one
UPDATE payment_attempts
SET status = $3,
    completed_at = $4
WHERE id = $1
  AND organization_id = $2
  AND status IN ('initiated', 'pending')
RETURNING *;

-- name: ListPaymentAttemptsByExpectedPayment :many
SELECT * FROM payment_attempts
WHERE organization_id = $1 AND expected_payment_id = $2
ORDER BY created_at, id;

-- name: CreateProviderTransaction :one
INSERT INTO provider_transactions (
    id, organization_id, provider_account_id, payment_attempt_id, provider_transaction_id,
    type, amount_minor, currency, status_raw, authorization_status, capture_status,
    settlement_status, reconciliation_status, occurred_at, settled_at,
    parent_provider_transaction_id, raw_source_id, raw_row_id, version
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
RETURNING *;

-- name: GetProviderTransaction :one
SELECT * FROM provider_transactions WHERE id = $1 AND organization_id = $2;

-- name: GetProviderTransactionByAttempt :one
SELECT * FROM provider_transactions
WHERE organization_id = $1 AND payment_attempt_id = $2;

-- name: GetProviderTransactionByExternalID :one
SELECT * FROM provider_transactions
WHERE organization_id = $1 AND provider_account_id = $2 AND provider_transaction_id = $3;

-- name: GetProviderTransactionByRawRow :one
SELECT * FROM provider_transactions
WHERE organization_id = $1 AND raw_source_id = $2 AND raw_row_id = $3;

-- name: ListProviderTransactionsByAccount :many
SELECT * FROM provider_transactions
WHERE organization_id = $1 AND provider_account_id = $2
ORDER BY occurred_at, id;

-- name: CreateModification :one
INSERT INTO modifications (
    id, organization_id, provider_account_id, provider_transaction_id,
    provider_modification_id, type, amount_minor, currency, status, occurred_at,
    original_reference, raw_source_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: CreateModificationIfAbsent :one
INSERT INTO modifications (
    id, organization_id, provider_account_id, provider_transaction_id,
    provider_modification_id, type, amount_minor, currency, status, occurred_at,
    original_reference, raw_source_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (provider_account_id, provider_modification_id) DO NOTHING
RETURNING *;

-- name: GetModificationByExternalID :one
SELECT * FROM modifications
WHERE organization_id = $1
  AND provider_account_id = $2
  AND provider_modification_id = $3;

-- name: ListModificationsByTransaction :many
SELECT * FROM modifications
WHERE organization_id = $1 AND provider_transaction_id = $2
ORDER BY occurred_at, id;

-- name: CreateProviderEvent :one
INSERT INTO provider_events (
    id, organization_id, provider_account_id, provider_event_id, event_type,
    provider_transaction_id, payload, signature_valid, occurred_at, received_at,
    processed_at, processing_status, delivery_count, dedup_key
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: ListProviderEventsByTransaction :many
SELECT * FROM provider_events
WHERE organization_id = $1 AND provider_transaction_id = $2
ORDER BY occurred_at, id;

-- name: IncrementProviderEventDelivery :one
UPDATE provider_events
SET delivery_count = delivery_count + 1
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: CreateAllocation :one
INSERT INTO allocations (
    id, organization_id, expected_payment_id, provider_transaction_id, match_group_id,
    amount_minor, rule_id, rule_version, evidence, actor_type, actor_id, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: ListAllocationsByExpectedPayment :many
SELECT * FROM allocations
WHERE organization_id = $1 AND expected_payment_id = $2
ORDER BY created_at, id;

-- name: GetAllocation :one
SELECT * FROM allocations WHERE id = $1 AND organization_id = $2;

-- name: LockAllocation :one
SELECT * FROM allocations WHERE id = $1 AND organization_id = $2 FOR UPDATE;

-- name: UpdateAllocationStatus :one
UPDATE allocations SET status = $3
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: SumActiveAllocationsForExpectedPayment :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM allocations
WHERE organization_id = $1
  AND expected_payment_id = $2
  AND status = 'active';

-- name: SumActiveAllocationsForTransaction :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM allocations
WHERE organization_id = $1
  AND provider_transaction_id = $2
  AND status = 'active';

-- name: CreateProviderEventIfAbsent :one
INSERT INTO provider_events (
    id, organization_id, provider_account_id, provider_event_id, event_type,
    provider_transaction_id, payload, signature_valid, occurred_at, received_at,
    processed_at, processing_status, delivery_count, dedup_key
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (provider_account_id, dedup_key) DO NOTHING
RETURNING *;

-- name: GetProviderEventByDedupKey :one
SELECT * FROM provider_events
WHERE organization_id = $1 AND provider_account_id = $2 AND dedup_key = $3;

-- name: GetProviderEventByID :one
SELECT * FROM provider_events
WHERE organization_id = $1 AND id = $2;

-- name: GetProviderEventByEventID :one
SELECT * FROM provider_events
WHERE organization_id = $1 AND provider_account_id = $2 AND provider_event_id = $3;

-- name: UpdateProviderEventProcessing :one
UPDATE provider_events
SET processing_status = $3,
    processed_at = $4,
    processing_error = $5
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: LockProviderTransaction :one
SELECT * FROM provider_transactions
WHERE id = $1 AND organization_id = $2
FOR UPDATE;

-- name: UpdateProviderTransactionStatus :one
UPDATE provider_transactions
SET status_raw = $3,
    authorization_status = $4,
    capture_status = $5,
    settlement_status = $6,
    settled_at = $7,
    last_event_occurred_at = $8,
    version = version + 1
WHERE id = $1 AND organization_id = $2
RETURNING *;
