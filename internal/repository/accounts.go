package repository

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

type CreateProviderAccountParams struct {
	OrganizationID     uuid.UUID
	ProviderCode       string
	Name               string
	ExternalAccountRef string
	Config             json.RawMessage
}

func (r *Repository) CreateProviderAccount(ctx context.Context, params CreateProviderAccountParams) (domain.ProviderAccount, error) {
	id, err := newID()
	if err != nil {
		return domain.ProviderAccount{}, err
	}

	config := params.Config
	if len(config) == 0 {
		config = json.RawMessage(`{}`)
	}

	row, err := r.queries.CreateProviderAccount(ctx, sqlcgen.CreateProviderAccountParams{
		ID:                 id,
		OrganizationID:     params.OrganizationID,
		ProviderCode:       params.ProviderCode,
		Name:               params.Name,
		ExternalAccountRef: params.ExternalAccountRef,
		Config:             config,
		Status:             string(domain.ProviderAccountStatusActive),
	})
	if err != nil {
		return domain.ProviderAccount{}, mapError(err)
	}

	return providerAccountFromRow(row), nil
}

func (r *Repository) GetProviderAccount(ctx context.Context, organizationID, accountID uuid.UUID) (domain.ProviderAccount, error) {
	row, err := r.queries.GetProviderAccount(ctx, sqlcgen.GetProviderAccountParams{
		ID:             accountID,
		OrganizationID: organizationID,
	})
	if err != nil {
		return domain.ProviderAccount{}, mapError(err)
	}
	return providerAccountFromRow(row), nil
}

func (r *Repository) ListProviderAccounts(ctx context.Context, organizationID uuid.UUID) ([]domain.ProviderAccount, error) {
	rows, err := r.queries.ListProviderAccounts(ctx, organizationID)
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
	OrganizationID      uuid.UUID
	BankName            string
	AccountNumberMasked string
	Currency            string
}

func (r *Repository) CreateBankAccount(ctx context.Context, params CreateBankAccountParams) (domain.BankAccount, error) {
	id, err := newID()
	if err != nil {
		return domain.BankAccount{}, err
	}

	row, err := r.queries.CreateBankAccount(ctx, sqlcgen.CreateBankAccountParams{
		ID:                  id,
		OrganizationID:      params.OrganizationID,
		BankName:            params.BankName,
		AccountNumberMasked: params.AccountNumberMasked,
		Currency:            params.Currency,
		Status:              string(domain.BankAccountStatusActive),
	})
	if err != nil {
		return domain.BankAccount{}, mapError(err)
	}

	return bankAccountFromRow(row), nil
}

func (r *Repository) GetBankAccount(ctx context.Context, organizationID, accountID uuid.UUID) (domain.BankAccount, error) {
	row, err := r.queries.GetBankAccount(ctx, sqlcgen.GetBankAccountParams{
		ID:             accountID,
		OrganizationID: organizationID,
	})
	if err != nil {
		return domain.BankAccount{}, mapError(err)
	}
	return bankAccountFromRow(row), nil
}

func (r *Repository) ListBankAccounts(ctx context.Context, organizationID uuid.UUID) ([]domain.BankAccount, error) {
	rows, err := r.queries.ListBankAccounts(ctx, organizationID)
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
