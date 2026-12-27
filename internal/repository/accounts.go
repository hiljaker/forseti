package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type CreateProviderAccountParams struct {
	Tenant             Tenant
	ProviderCode       string
	Name               string
	ExternalAccountRef string
	Config             json.RawMessage
}

type UpdateProviderAccountParams struct {
	Tenant             Tenant
	ID                 uuid.UUID
	Name               string
	ExternalAccountRef string
	Config             json.RawMessage
	Status             domain.ProviderAccountStatus
}

func (r *Repository) CreateProviderAccount(ctx context.Context, params CreateProviderAccountParams, audit AuditInfo) (domain.ProviderAccount, error) {
	id, err := newID()
	if err != nil {
		return domain.ProviderAccount{}, err
	}

	config := params.Config
	if len(config) == 0 {
		config = json.RawMessage(`{}`)
	}

	var account domain.ProviderAccount
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CreateProviderAccount(ctx, sqlcgen.CreateProviderAccountParams{
			ID:                 id,
			OrganizationID:     params.Tenant.OrganizationID(),
			ProviderCode:       params.ProviderCode,
			Name:               params.Name,
			ExternalAccountRef: params.ExternalAccountRef,
			Config:             config,
			Status:             string(domain.ProviderAccountStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		account = providerAccountFromRow(row)

		after, err := json.Marshal(providerAccountAuditPayload(account))
		if err != nil {
			return fmt.Errorf("marshal provider account audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      audit,
			Action:     auditActionProviderAccountCreate,
			EntityType: auditEntityProviderAccount,
			EntityID:   account.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.ProviderAccount{}, err
	}
	return account, nil
}

func (r *Repository) UpdateProviderAccount(ctx context.Context, params UpdateProviderAccountParams, audit AuditInfo) (domain.ProviderAccount, error) {
	config := params.Config
	if len(config) == 0 {
		config = json.RawMessage(`{}`)
	}

	var account domain.ProviderAccount
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		oldRow, err := queries.GetProviderAccount(ctx, sqlcgen.GetProviderAccountParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		before, err := json.Marshal(providerAccountAuditPayload(providerAccountFromRow(oldRow)))
		if err != nil {
			return fmt.Errorf("marshal provider account audit before: %w", err)
		}

		row, err := queries.UpdateProviderAccount(ctx, sqlcgen.UpdateProviderAccountParams{
			ID:                 params.ID,
			OrganizationID:     params.Tenant.OrganizationID(),
			Name:               params.Name,
			ExternalAccountRef: params.ExternalAccountRef,
			Config:             config,
			Status:             string(params.Status),
		})
		if err != nil {
			return mapError(err)
		}
		account = providerAccountFromRow(row)

		after, err := json.Marshal(providerAccountAuditPayload(account))
		if err != nil {
			return fmt.Errorf("marshal provider account audit after: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      audit,
			Action:     auditActionProviderAccountUpdate,
			EntityType: auditEntityProviderAccount,
			EntityID:   account.ID,
			Before:     before,
			After:      after,
		})
	})
	if err != nil {
		return domain.ProviderAccount{}, err
	}
	return account, nil
}

func (r *Repository) GetProviderAccount(ctx context.Context, tenant Tenant, accountID uuid.UUID) (domain.ProviderAccount, error) {
	row, err := r.queries.GetProviderAccount(ctx, sqlcgen.GetProviderAccountParams{
		ID:             accountID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ProviderAccount{}, mapError(err)
	}
	return providerAccountFromRow(row), nil
}

// GetProviderAccountByID dipakai webhook yang belum memiliki tenant context.
// Account ID bersifat UUID acak; pemanggil tetap wajib memverifikasi signature
// dan mencocokkan provider code sebelum menerima event.
func (r *Repository) GetProviderAccountByID(ctx context.Context, accountID uuid.UUID) (domain.ProviderAccount, error) {
	row, err := r.queries.GetProviderAccountByID(ctx, accountID)
	if err != nil {
		return domain.ProviderAccount{}, mapError(err)
	}
	return providerAccountFromRow(row), nil
}

func (r *Repository) ListProviderAccounts(ctx context.Context, tenant Tenant) ([]domain.ProviderAccount, error) {
	rows, err := r.queries.ListProviderAccounts(ctx, tenant.OrganizationID())
	if err != nil {
		return nil, mapError(err)
	}

	accounts := make([]domain.ProviderAccount, 0, len(rows))
	for _, row := range rows {
		accounts = append(accounts, providerAccountFromRow(row))
	}
	return accounts, nil
}

type CreateBankAccountParams struct {
	Tenant              Tenant
	BankName            string
	AccountNumberMasked string
	Currency            string
}

type UpdateBankAccountParams struct {
	Tenant              Tenant
	ID                  uuid.UUID
	BankName            string
	AccountNumberMasked string
	Currency            string
	Status              domain.BankAccountStatus
}

func (r *Repository) CreateBankAccount(ctx context.Context, params CreateBankAccountParams, audit AuditInfo) (domain.BankAccount, error) {
	id, err := newID()
	if err != nil {
		return domain.BankAccount{}, err
	}

	var account domain.BankAccount
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CreateBankAccount(ctx, sqlcgen.CreateBankAccountParams{
			ID:                  id,
			OrganizationID:      params.Tenant.OrganizationID(),
			BankName:            params.BankName,
			AccountNumberMasked: params.AccountNumberMasked,
			Currency:            params.Currency,
			Status:              string(domain.BankAccountStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		account = bankAccountFromRow(row)

		after, err := json.Marshal(bankAccountAuditPayload(account))
		if err != nil {
			return fmt.Errorf("marshal bank account audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      audit,
			Action:     auditActionBankAccountCreate,
			EntityType: auditEntityBankAccount,
			EntityID:   account.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.BankAccount{}, err
	}
	return account, nil
}

func (r *Repository) UpdateBankAccount(ctx context.Context, params UpdateBankAccountParams, audit AuditInfo) (domain.BankAccount, error) {
	var account domain.BankAccount
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		oldRow, err := queries.GetBankAccount(ctx, sqlcgen.GetBankAccountParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		before, err := json.Marshal(bankAccountAuditPayload(bankAccountFromRow(oldRow)))
		if err != nil {
			return fmt.Errorf("marshal bank account audit before: %w", err)
		}

		row, err := queries.UpdateBankAccount(ctx, sqlcgen.UpdateBankAccountParams{
			ID:                  params.ID,
			OrganizationID:      params.Tenant.OrganizationID(),
			BankName:            params.BankName,
			AccountNumberMasked: params.AccountNumberMasked,
			Currency:            params.Currency,
			Status:              string(params.Status),
		})
		if err != nil {
			return mapError(err)
		}
		account = bankAccountFromRow(row)

		after, err := json.Marshal(bankAccountAuditPayload(account))
		if err != nil {
			return fmt.Errorf("marshal bank account audit after: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      audit,
			Action:     auditActionBankAccountUpdate,
			EntityType: auditEntityBankAccount,
			EntityID:   account.ID,
			Before:     before,
			After:      after,
		})
	})
	if err != nil {
		return domain.BankAccount{}, err
	}
	return account, nil
}

func (r *Repository) GetBankAccount(ctx context.Context, tenant Tenant, accountID uuid.UUID) (domain.BankAccount, error) {
	row, err := r.queries.GetBankAccount(ctx, sqlcgen.GetBankAccountParams{
		ID:             accountID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.BankAccount{}, mapError(err)
	}
	return bankAccountFromRow(row), nil
}

func (r *Repository) ListBankAccounts(ctx context.Context, tenant Tenant) ([]domain.BankAccount, error) {
	rows, err := r.queries.ListBankAccounts(ctx, tenant.OrganizationID())
	if err != nil {
		return nil, mapError(err)
	}

	accounts := make([]domain.BankAccount, 0, len(rows))
	for _, row := range rows {
		accounts = append(accounts, bankAccountFromRow(row))
	}
	return accounts, nil
}

func providerAccountFromRow(row sqlcgen.ProviderAccount) domain.ProviderAccount {
	return domain.ProviderAccount{
		ID:                 row.ID,
		OrganizationID:     row.OrganizationID,
		ProviderCode:       row.ProviderCode,
		Name:               row.Name,
		ExternalAccountRef: row.ExternalAccountRef,
		Config:             json.RawMessage(row.Config),
		Status:             domain.ProviderAccountStatus(row.Status),
	}
}

func bankAccountFromRow(row sqlcgen.BankAccount) domain.BankAccount {
	return domain.BankAccount{
		ID:                  row.ID,
		OrganizationID:      row.OrganizationID,
		BankName:            row.BankName,
		AccountNumberMasked: row.AccountNumberMasked,
		Currency:            row.Currency,
		Status:              domain.BankAccountStatus(row.Status),
	}
}

type providerAccountAudit struct {
	ID                 uuid.UUID       `json:"id"`
	OrganizationID     uuid.UUID       `json:"organization_id"`
	ProviderCode       string          `json:"provider_code"`
	Name               string          `json:"name"`
	ExternalAccountRef string          `json:"external_account_ref"`
	Config             json.RawMessage `json:"config"`
	Status             string          `json:"status"`
}

func providerAccountAuditPayload(account domain.ProviderAccount) providerAccountAudit {
	return providerAccountAudit{
		ID:                 account.ID,
		OrganizationID:     account.OrganizationID,
		ProviderCode:       account.ProviderCode,
		Name:               account.Name,
		ExternalAccountRef: account.ExternalAccountRef,
		Config:             account.Config,
		Status:             string(account.Status),
	}
}

type bankAccountAudit struct {
	ID                  uuid.UUID `json:"id"`
	OrganizationID      uuid.UUID `json:"organization_id"`
	BankName            string    `json:"bank_name"`
	AccountNumberMasked string    `json:"account_number_masked"`
	Currency            string    `json:"currency"`
	Status              string    `json:"status"`
}

func bankAccountAuditPayload(account domain.BankAccount) bankAccountAudit {
	return bankAccountAudit{
		ID:                  account.ID,
		OrganizationID:      account.OrganizationID,
		BankName:            account.BankName,
		AccountNumberMasked: account.AccountNumberMasked,
		Currency:            account.Currency,
		Status:              string(account.Status),
	}
}
