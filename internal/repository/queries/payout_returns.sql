-- name: CreatePayoutCarryForward :one
INSERT INTO payout_carry_forwards (
    id, organization_id, provider_account_id, currency, amount_minor,
    source_type, source_ref, evidence, actor_type, actor_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (organization_id, provider_account_id, currency, source_type, source_ref) DO NOTHING
RETURNING *;

-- name: GetPayoutCarryForwardBySource :one
SELECT * FROM payout_carry_forwards
WHERE organization_id = $1
  AND provider_account_id = $2
  AND currency = $3
  AND source_type = $4
  AND source_ref = $5;

-- name: GetPayoutCarryForwardBalance :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS balance_minor
FROM payout_carry_forwards
WHERE organization_id = $1
  AND provider_account_id = $2
  AND currency = $3;

-- name: ListPayoutCarryForwards :many
SELECT * FROM payout_carry_forwards
WHERE organization_id = $1
  AND provider_account_id = $2
  AND currency = $3
ORDER BY created_at, id
LIMIT $4;

-- name: CreatePayoutReturn :one
INSERT INTO payout_returns (
    id, organization_id, payout_id, bank_entry_id, amount_minor, currency,
    effective_date, status, evidence, actor_type, actor_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: SumActivePayoutReturns :one
SELECT COALESCE(SUM(amount_minor), 0)::bigint AS total
FROM payout_returns
WHERE organization_id = $1 AND payout_id = $2 AND status = 'active';

-- name: ListPayoutReturns :many
SELECT * FROM payout_returns
WHERE organization_id = $1 AND payout_id = $2
ORDER BY created_at, id;

-- name: GetOpenPayoutReturnException :one
SELECT * FROM exception_cases
WHERE organization_id = $1
  AND type = 'payout_partial_return'
  AND entity_type = 'payout'
  AND entity_id = $2
  AND currency = $3
  AND status IN ('open', 'assigned', 'in_review', 'pending_approval', 'reopened')
ORDER BY opened_at DESC
LIMIT 1;

-- name: ReverseBankMatchesForPayout :many
UPDATE bank_matches bm
SET status = 'reversed'
WHERE bm.organization_id = $1
  AND bm.status = 'active'
  AND (
      bm.payout_id = $2
      OR bm.financial_entry_id = (
          SELECT p.financial_entry_id FROM payouts p
          WHERE p.id = $2 AND p.organization_id = $1
      )
  )
RETURNING bm.bank_entry_id;
