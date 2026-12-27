package accounts

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type Store interface {
	CreateProviderAccount(ctx context.Context, params repository.CreateProviderAccountParams, audit repository.AuditInfo) (domain.ProviderAccount, error)
	UpdateProviderAccount(ctx context.Context, params repository.UpdateProviderAccountParams, audit repository.AuditInfo) (domain.ProviderAccount, error)
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	ListProviderAccounts(ctx context.Context, tenant repository.Tenant) ([]domain.ProviderAccount, error)
	CreateBankAccount(ctx context.Context, params repository.CreateBankAccountParams, audit repository.AuditInfo) (domain.BankAccount, error)
	UpdateBankAccount(ctx context.Context, params repository.UpdateBankAccountParams, audit repository.AuditInfo) (domain.BankAccount, error)
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	ListBankAccounts(ctx context.Context, tenant repository.Tenant) ([]domain.BankAccount, error)
}

// AuditInfo adalah aktor yang menulis audit event.
type AuditInfo struct {
	ActorType domain.AuditActorType
	ActorID   *uuid.UUID
	RequestID string
}

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "accounts: validation failed"
}

type CreateProviderAccountInput struct {
	ProviderCode       string
	Name               string
	ExternalAccountRef string
	Config             json.RawMessage
}

type UpdateProviderAccountInput struct {
	Name               *string
	ExternalAccountRef *string
	Config             *json.RawMessage
	Status             *string
}

type CreateBankAccountInput struct {
	BankName            string
	AccountNumberMasked string
	Currency            string
}

type UpdateBankAccountInput struct {
	BankName            *string
	AccountNumberMasked *string
	Currency            *string
	Status              *string
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) ListProviderAccounts(ctx context.Context, tenant repository.Tenant) ([]domain.ProviderAccount, error) {
	return s.store.ListProviderAccounts(ctx, tenant)
}

func (s *Service) GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error) {
	return s.store.GetProviderAccount(ctx, tenant, accountID)
}

func (s *Service) CreateProviderAccount(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateProviderAccountInput) (domain.ProviderAccount, error) {
	providerCode := strings.ToLower(strings.TrimSpace(input.ProviderCode))
	name := strings.TrimSpace(input.Name)
	externalRef := strings.TrimSpace(input.ExternalAccountRef)

	fields := make([]FieldError, 0, 3)
	if providerCode == "" {
		fields = append(fields, FieldError{Field: "provider_code", Message: "is required"})
	}
	if name == "" {
		fields = append(fields, FieldError{Field: "name", Message: "is required"})
	}
	if externalRef == "" {
		fields = append(fields, FieldError{Field: "external_account_ref", Message: "is required"})
	}
	if len(fields) > 0 {
		return domain.ProviderAccount{}, &ValidationError{Fields: fields}
	}

	return s.store.CreateProviderAccount(ctx, repository.CreateProviderAccountParams{
		Tenant:             tenant,
		ProviderCode:       providerCode,
		Name:               name,
		ExternalAccountRef: externalRef,
		Config:             normalizeConfig(input.Config),
	}, repositoryAudit(audit))
}

func (s *Service) UpdateProviderAccount(ctx context.Context, tenant repository.Tenant, audit AuditInfo, accountID uuid.UUID, input UpdateProviderAccountInput) (domain.ProviderAccount, error) {
	current, err := s.store.GetProviderAccount(ctx, tenant, accountID)
	if err != nil {
		return domain.ProviderAccount{}, err
	}

	name := current.Name
	externalRef := current.ExternalAccountRef
	config := current.Config
	status := string(current.Status)
	changed := false

	fields := make([]FieldError, 0, 4)
	if input.Name != nil {
		changed = true
		name = strings.TrimSpace(*input.Name)
		if name == "" {
			fields = append(fields, FieldError{Field: "name", Message: "is required"})
		}
	}
	if input.ExternalAccountRef != nil {
		changed = true
		externalRef = strings.TrimSpace(*input.ExternalAccountRef)
		if externalRef == "" {
			fields = append(fields, FieldError{Field: "external_account_ref", Message: "is required"})
		}
	}
	if input.Config != nil {
		changed = true
		config = *input.Config
	}
	if input.Status != nil {
		changed = true
		status = strings.ToLower(strings.TrimSpace(*input.Status))
		if !validStatus(status) {
			fields = append(fields, FieldError{Field: "status", Message: "must be active or inactive"})
		}
	}
	if !changed {
		fields = append(fields, FieldError{Field: "body", Message: "at least one field is required"})
	}
	if len(fields) > 0 {
		return domain.ProviderAccount{}, &ValidationError{Fields: fields}
	}

	return s.store.UpdateProviderAccount(ctx, repository.UpdateProviderAccountParams{
		Tenant:             tenant,
		ID:                 accountID,
		Name:               name,
		ExternalAccountRef: externalRef,
		Config:             normalizeConfig(config),
		Status:             domain.ProviderAccountStatus(status),
	}, repositoryAudit(audit))
}

func (s *Service) ListBankAccounts(ctx context.Context, tenant repository.Tenant) ([]domain.BankAccount, error) {
	return s.store.ListBankAccounts(ctx, tenant)
}

func (s *Service) GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error) {
	return s.store.GetBankAccount(ctx, tenant, accountID)
}

func (s *Service) CreateBankAccount(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateBankAccountInput) (domain.BankAccount, error) {
	bankName := strings.TrimSpace(input.BankName)
	accountNumber := strings.TrimSpace(input.AccountNumberMasked)
	currency, currencyOK := normalizeCurrency(input.Currency)

	fields := make([]FieldError, 0, 3)
	if bankName == "" {
		fields = append(fields, FieldError{Field: "bank_name", Message: "is required"})
	}
	if accountNumber == "" {
		fields = append(fields, FieldError{Field: "account_number_masked", Message: "is required"})
	}
	if !currencyOK {
		fields = append(fields, FieldError{Field: "currency", Message: "must be a 3-letter ISO 4217 code"})
	}
	if len(fields) > 0 {
		return domain.BankAccount{}, &ValidationError{Fields: fields}
	}

	return s.store.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            bankName,
		AccountNumberMasked: accountNumber,
		Currency:            currency,
	}, repositoryAudit(audit))
}

func (s *Service) UpdateBankAccount(ctx context.Context, tenant repository.Tenant, audit AuditInfo, accountID uuid.UUID, input UpdateBankAccountInput) (domain.BankAccount, error) {
	current, err := s.store.GetBankAccount(ctx, tenant, accountID)
	if err != nil {
		return domain.BankAccount{}, err
	}

	bankName := current.BankName
	accountNumber := current.AccountNumberMasked
	currency := current.Currency
	status := string(current.Status)
	changed := false

	fields := make([]FieldError, 0, 4)
	if input.BankName != nil {
		changed = true
		bankName = strings.TrimSpace(*input.BankName)
		if bankName == "" {
			fields = append(fields, FieldError{Field: "bank_name", Message: "is required"})
		}
	}
	if input.AccountNumberMasked != nil {
		changed = true
		accountNumber = strings.TrimSpace(*input.AccountNumberMasked)
		if accountNumber == "" {
			fields = append(fields, FieldError{Field: "account_number_masked", Message: "is required"})
		}
	}
	if input.Currency != nil {
		changed = true
		var ok bool
		currency, ok = normalizeCurrency(*input.Currency)
		if !ok {
			fields = append(fields, FieldError{Field: "currency", Message: "must be a 3-letter ISO 4217 code"})
		}
	}
	if input.Status != nil {
		changed = true
		status = strings.ToLower(strings.TrimSpace(*input.Status))
		if !validStatus(status) {
			fields = append(fields, FieldError{Field: "status", Message: "must be active or inactive"})
		}
	}
	if !changed {
		fields = append(fields, FieldError{Field: "body", Message: "at least one field is required"})
	}
	if len(fields) > 0 {
		return domain.BankAccount{}, &ValidationError{Fields: fields}
	}

	return s.store.UpdateBankAccount(ctx, repository.UpdateBankAccountParams{
		Tenant:              tenant,
		ID:                  accountID,
		BankName:            bankName,
		AccountNumberMasked: accountNumber,
		Currency:            currency,
		Status:              domain.BankAccountStatus(status),
	}, repositoryAudit(audit))
}

func repositoryAudit(audit AuditInfo) repository.AuditInfo {
	return repository.AuditInfo{
		ActorType: audit.ActorType,
		ActorID:   audit.ActorID,
		RequestID: audit.RequestID,
	}
}

func normalizeConfig(config json.RawMessage) json.RawMessage {
	if len(config) == 0 || strings.TrimSpace(string(config)) == "null" {
		return json.RawMessage(`{}`)
	}
	return config
}

func normalizeCurrency(value string) (string, bool) {
	currency := strings.ToUpper(strings.TrimSpace(value))
	if len(currency) != 3 {
		return currency, false
	}
	for _, char := range currency {
		if char < 'A' || char > 'Z' {
			return currency, false
		}
	}
	return currency, true
}

func validStatus(status string) bool {
	return status == string(domain.ProviderAccountStatusActive) || status == string(domain.ProviderAccountStatusInactive)
}
