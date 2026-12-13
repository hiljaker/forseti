-- name: CreateProviderAccount :one
INSERT INTO provider_accounts (id, organization_id, provider_code, name, external_account_ref, config, status)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetProviderAccount :one
SELECT * FROM provider_accounts WHERE id = $1 AND organization_id = $2;

-- name: GetProviderAccountByID :one
SELECT * FROM provider_accounts WHERE id = $1;

-- name: ListProviderAccounts :many
SELECT * FROM provider_accounts WHERE organization_id = $1 ORDER BY name, id;

-- name: UpdateProviderAccount :one
UPDATE provider_accounts
SET name = $3,
    external_account_ref = $4,
    config = $5,
    status = $6
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: CreateBankAccount :one
INSERT INTO bank_accounts (id, organization_id, bank_name, account_number_masked, currency, status)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateBankAccount :one
UPDATE bank_accounts
SET bank_name = $3,
    account_number_masked = $4,
    currency = $5,
    status = $6
WHERE id = $1 AND organization_id = $2
RETURNING *;

-- name: GetBankAccount :one
SELECT * FROM bank_accounts WHERE id = $1 AND organization_id = $2;

-- name: ListBankAccounts :many
SELECT * FROM bank_accounts WHERE organization_id = $1 ORDER BY bank_name, id;
