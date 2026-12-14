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
SET effective_to = GREATEST(effective_from, sqlc.arg('effective_from')::date - 1),
    status = CASE
        WHEN effective_from >= sqlc.arg('effective_from')::date THEN 'inactive'
        ELSE status
    END
WHERE organization_id = sqlc.arg('organization_id')
  AND provider_account_id = sqlc.arg('provider_account_id')
  AND effective_to IS NULL
  AND status = 'active'
  AND effective_from <= sqlc.arg('effective_from')::date;

-- name: CreateFeeSchedule :one
INSERT INTO fee_schedules (
    id, organization_id, provider_account_id, version, percentage, fixed_fee_minor,
    vat_rate, withholding_rate, withholding_basis, fee_timing, fee_tolerance_minor,
    effective_from, effective_to, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING *;

-- name: GetFeeSchedule :one
SELECT * FROM fee_schedules WHERE id = $1 AND organization_id = $2;

-- name: GetActiveFeeScheduleAtDate :one
SELECT * FROM fee_schedules
WHERE organization_id = $1
  AND provider_account_id = $2
  AND status = 'active'
  AND effective_from <= sqlc.arg('effective_date')::date
  AND (effective_to IS NULL OR effective_to >= sqlc.arg('effective_date')::date)
ORDER BY version DESC
LIMIT 1;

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

-- name: LockOrganization :one
SELECT id FROM organizations WHERE id = $1 FOR UPDATE;

-- name: NextExpectedWindowVersion :one
SELECT COALESCE(MAX(version), 0) + 1 AS next_version
FROM expected_windows
WHERE organization_id = $1 AND provider_account_id = $2 AND payment_method = $3;

-- name: DeactivateActiveExpectedWindows :exec
UPDATE expected_windows
SET status = 'inactive',
    effective_to = GREATEST(effective_from, sqlc.arg('effective_from')::date - 1)
WHERE organization_id = sqlc.arg('organization_id')
  AND provider_account_id = sqlc.arg('provider_account_id')
  AND payment_method = sqlc.arg('payment_method')
  AND status = 'active';

-- name: CreateExpectedWindow :one
INSERT INTO expected_windows (
    id, organization_id, provider_account_id, payment_method, version,
    window_days, effective_from, effective_to, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetExpectedWindow :one
SELECT * FROM expected_windows WHERE id = $1 AND organization_id = $2;

-- name: ListExpectedWindows :many
SELECT * FROM expected_windows
WHERE organization_id = $1
  AND (sqlc.narg('provider_account_id')::uuid IS NULL OR provider_account_id = sqlc.narg('provider_account_id')::uuid)
  AND (sqlc.narg('payment_method')::text IS NULL OR payment_method = sqlc.narg('payment_method')::text)
ORDER BY created_at DESC, id DESC;

-- name: UpdateExpectedWindowMetadata :one
UPDATE expected_windows
SET status = $3,
    effective_to = $4
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: NextMatchingRuleVersion :one
SELECT COALESCE(MAX(version), 0) + 1 AS next_version
FROM matching_rules
WHERE organization_id = $1 AND layer = $2 AND name = $3;

-- name: DeactivateActiveMatchingRule :exec
UPDATE matching_rules
SET status = 'inactive'
WHERE organization_id = $1 AND layer = $2 AND name = $3 AND status = 'active';

-- name: CreateMatchingRule :one
INSERT INTO matching_rules (
    id, organization_id, layer, name, priority, version, conditions,
    match_type, tolerance_minor, status
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetMatchingRule :one
SELECT * FROM matching_rules WHERE id = $1 AND organization_id = $2;

-- name: ListMatchingRules :many
SELECT * FROM matching_rules
WHERE organization_id = $1
  AND (sqlc.narg('layer')::text IS NULL OR layer = sqlc.narg('layer')::text)
ORDER BY layer, priority, version DESC;

-- name: UpdateMatchingRuleStatus :one
UPDATE matching_rules
SET status = $3
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: ListActiveMatchingRules :many
SELECT * FROM matching_rules
WHERE organization_id = $1
  AND status = 'active'
  AND (sqlc.narg('layer')::text IS NULL OR layer = sqlc.narg('layer')::text)
ORDER BY priority, id;
