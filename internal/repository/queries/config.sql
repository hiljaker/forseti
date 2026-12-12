-- name: LockProviderAccount :one
SELECT id FROM provider_accounts
WHERE organization_id = $1 AND id = $2
FOR UPDATE;

-- name: NextFeeScheduleVersion :one
SELECT COALESCE(MAX(version), 0) + 1 AS next_version
FROM fee_schedules
WHERE organization_id = $1 AND provider_account_id = $2;

-- name: CloseOpenFeeSchedules :exec
UPDATE fee_schedules
SET effective_to = sqlc.arg('effective_from')::date - 1
WHERE organization_id = sqlc.arg('organization_id')
  AND provider_account_id = sqlc.arg('provider_account_id')
  AND effective_to IS NULL
  AND status = 'active'
  AND effective_from < sqlc.arg('effective_from')::date;

-- name: CreateFeeSchedule :one
INSERT INTO fee_schedules (
    id, organization_id, provider_account_id, version, percentage, fixed_fee_minor,
    vat_rate, withholding_rate, withholding_basis, effective_from, effective_to, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: GetFeeSchedule :one
SELECT * FROM fee_schedules WHERE id = $1 AND organization_id = $2;

-- name: ListFeeSchedulesByProvider :many
SELECT * FROM fee_schedules
WHERE organization_id = $1 AND provider_account_id = $2
ORDER BY version DESC;

-- name: UpdateFeeScheduleMetadata :one
UPDATE fee_schedules
SET status = $3,
    effective_to = $4
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: NextReservePolicyVersion :one
SELECT COALESCE(MAX(version), 0) + 1 AS next_version
FROM reserve_policies
WHERE organization_id = $1 AND provider_account_id = $2;

-- name: DeactivateActiveReservePolicies :exec
UPDATE reserve_policies
SET status = 'inactive'
WHERE organization_id = $1
  AND provider_account_id = $2
  AND status = 'active';

-- name: CreateReservePolicy :one
INSERT INTO reserve_policies (
    id, organization_id, provider_account_id, version, basis, rate,
    release_delay_days, release_frequency, minimum_balance_minor,
    allowed_negative_minor, early_release_on_refund, effective_from, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
RETURNING *;

-- name: GetReservePolicy :one
SELECT * FROM reserve_policies WHERE id = $1 AND organization_id = $2;

-- name: ListReservePoliciesByProvider :many
SELECT * FROM reserve_policies
WHERE organization_id = $1 AND provider_account_id = $2
ORDER BY version DESC;

-- name: UpdateReservePolicyStatus :one
UPDATE reserve_policies
SET status = $3
WHERE id = $1 AND organization_id = $2
RETURNING *;
