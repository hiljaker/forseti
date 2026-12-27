package accounts

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	providers           map[uuid.UUID]domain.ProviderAccount
	banks               map[uuid.UUID]domain.BankAccount
	audits              []repository.AuditInfo
	createProviderCalls int
	createBankCalls     int
	err                 error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		providers: make(map[uuid.UUID]domain.ProviderAccount),
		banks:     make(map[uuid.UUID]domain.BankAccount),
	}
}

func (s *fakeStore) CreateProviderAccount(_ context.Context, params repository.CreateProviderAccountParams, audit repository.AuditInfo) (domain.ProviderAccount, error) {
	if s.err != nil {
		return domain.ProviderAccount{}, s.err
	}
	s.createProviderCalls++
	s.audits = append(s.audits, audit)

	account := domain.ProviderAccount{
		ID:                 uuid.New(),
		OrganizationID:     params.Tenant.OrganizationID(),
		ProviderCode:       params.ProviderCode,
		Name:               params.Name,
		ExternalAccountRef: params.ExternalAccountRef,
		Config:             params.Config,
		Status:             domain.ProviderAccountStatusActive,
	}
	s.providers[account.ID] = account
	return account, nil
}

func (s *fakeStore) UpdateProviderAccount(_ context.Context, params repository.UpdateProviderAccountParams, audit repository.AuditInfo) (domain.ProviderAccount, error) {
	account, ok := s.providers[params.ID]
	if !ok {
		return domain.ProviderAccount{}, repository.ErrNotFound
	}
	s.audits = append(s.audits, audit)

	account.Name = params.Name
	account.ExternalAccountRef = params.ExternalAccountRef
	account.Config = params.Config
	account.Status = params.Status
	s.providers[params.ID] = account
	return account, nil
}

func (s *fakeStore) GetProviderAccount(_ context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error) {
	account, ok := s.providers[accountID]
	if !ok || account.OrganizationID != tenant.OrganizationID() {
		return domain.ProviderAccount{}, repository.ErrNotFound
	}
	return account, nil
}

func (s *fakeStore) ListProviderAccounts(_ context.Context, tenant repository.Tenant) ([]domain.ProviderAccount, error) {
	items := make([]domain.ProviderAccount, 0)
	for _, account := range s.providers {
		if account.OrganizationID == tenant.OrganizationID() {
			items = append(items, account)
		}
	}
	return items, nil
}

func (s *fakeStore) CreateBankAccount(_ context.Context, params repository.CreateBankAccountParams, audit repository.AuditInfo) (domain.BankAccount, error) {
	if s.err != nil {
		return domain.BankAccount{}, s.err
	}
	s.createBankCalls++
	s.audits = append(s.audits, audit)

	account := domain.BankAccount{
		ID:                  uuid.New(),
		OrganizationID:      params.Tenant.OrganizationID(),
		BankName:            params.BankName,
		AccountNumberMasked: params.AccountNumberMasked,
		Currency:            params.Currency,
		Status:              domain.BankAccountStatusActive,
	}
	s.banks[account.ID] = account
	return account, nil
}

func (s *fakeStore) UpdateBankAccount(_ context.Context, params repository.UpdateBankAccountParams, audit repository.AuditInfo) (domain.BankAccount, error) {
	account, ok := s.banks[params.ID]
	if !ok {
		return domain.BankAccount{}, repository.ErrNotFound
	}
	s.audits = append(s.audits, audit)

	account.BankName = params.BankName
	account.AccountNumberMasked = params.AccountNumberMasked
	account.Currency = params.Currency
	account.Status = params.Status
	s.banks[params.ID] = account
	return account, nil
}

func (s *fakeStore) GetBankAccount(_ context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error) {
	account, ok := s.banks[accountID]
	if !ok || account.OrganizationID != tenant.OrganizationID() {
		return domain.BankAccount{}, repository.ErrNotFound
	}
	return account, nil
}

func (s *fakeStore) ListBankAccounts(_ context.Context, tenant repository.Tenant) ([]domain.BankAccount, error) {
	items := make([]domain.BankAccount, 0)
	for _, account := range s.banks {
		if account.OrganizationID == tenant.OrganizationID() {
			items = append(items, account)
		}
	}
	return items, nil
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func testAudit() AuditInfo {
	actorID := uuid.New()
	return AuditInfo{
		ActorType: domain.AuditActorUser,
		ActorID:   &actorID,
		RequestID: "req-test",
	}
}

func TestCreateProviderAccountValidation(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)

	_, err := service.CreateProviderAccount(context.Background(), testTenant(t), testAudit(), CreateProviderAccountInput{})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	if len(validation.Fields) != 3 {
		t.Errorf("fields = %d, want 3", len(validation.Fields))
	}
	if store.createProviderCalls != 0 {
		t.Error("store was called for invalid input")
	}
}

func TestCreateProviderAccount(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)
	audit := testAudit()

	account, err := service.CreateProviderAccount(context.Background(), testTenant(t), audit, CreateProviderAccountInput{
		ProviderCode:       " Alpha ",
		Name:               " Alpha ",
		ExternalAccountRef: " ext-1 ",
	})
	if err != nil {
		t.Fatalf("CreateProviderAccount() error = %v", err)
	}
	if account.ProviderCode != "alpha" || account.Name != "Alpha" || account.ExternalAccountRef != "ext-1" {
		t.Errorf("account = %+v, want trimmed and lowercased", account)
	}
	if string(account.Config) != "{}" {
		t.Errorf("config = %s, want {}", account.Config)
	}
	if len(store.audits) != 1 || store.audits[0].ActorID == nil || *store.audits[0].ActorID != *audit.ActorID {
		t.Errorf("audit = %+v, want actor %s", store.audits, *audit.ActorID)
	}
}

func TestCreateProviderAccountConflict(t *testing.T) {
	store := newFakeStore()
	store.err = repository.ErrConflict
	service := NewService(store)

	_, err := service.CreateProviderAccount(context.Background(), testTenant(t), testAudit(), CreateProviderAccountInput{
		ProviderCode:       "alpha",
		Name:               "Alpha",
		ExternalAccountRef: "ext-1",
	})
	if !errors.Is(err, repository.ErrConflict) {
		t.Errorf("error = %v, want ErrConflict", err)
	}
}

func TestUpdateProviderAccountMergesFields(t *testing.T) {
	store := newFakeStore()
	tenant := testTenant(t)
	existing := domain.ProviderAccount{
		ID:                 uuid.New(),
		OrganizationID:     tenant.OrganizationID(),
		ProviderCode:       "alpha",
		Name:               "Old",
		ExternalAccountRef: "ext-1",
		Config:             json.RawMessage(`{"a":1}`),
		Status:             domain.ProviderAccountStatusActive,
	}
	store.providers[existing.ID] = existing
	service := NewService(store)

	name := " New "
	status := "inactive"
	updated, err := service.UpdateProviderAccount(context.Background(), tenant, testAudit(), existing.ID, UpdateProviderAccountInput{
		Name:   &name,
		Status: &status,
	})
	if err != nil {
		t.Fatalf("UpdateProviderAccount() error = %v", err)
	}
	if updated.Name != "New" {
		t.Errorf("name = %q, want New", updated.Name)
	}
	if updated.Status != domain.ProviderAccountStatusInactive {
		t.Errorf("status = %q, want inactive", updated.Status)
	}
	if updated.ExternalAccountRef != "ext-1" || string(updated.Config) != `{"a":1}` {
		t.Errorf("unchanged fields were modified: %+v", updated)
	}
}

func TestUpdateProviderAccountRequiresField(t *testing.T) {
	store := newFakeStore()
	tenant := testTenant(t)
	existing := domain.ProviderAccount{
		ID:             uuid.New(),
		OrganizationID: tenant.OrganizationID(),
		Status:         domain.ProviderAccountStatusActive,
	}
	store.providers[existing.ID] = existing
	service := NewService(store)

	_, err := service.UpdateProviderAccount(context.Background(), tenant, testAudit(), existing.ID, UpdateProviderAccountInput{})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
}

func TestUpdateProviderAccountNotFound(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)

	_, err := service.UpdateProviderAccount(context.Background(), testTenant(t), testAudit(), uuid.New(), UpdateProviderAccountInput{})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestCreateBankAccountValidation(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)

	_, err := service.CreateBankAccount(context.Background(), testTenant(t), testAudit(), CreateBankAccountInput{Currency: "ID"})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	if len(validation.Fields) != 3 {
		t.Errorf("fields = %d, want 3", len(validation.Fields))
	}
	if store.createBankCalls != 0 {
		t.Error("store was called for invalid input")
	}
}

func TestCreateBankAccountNormalizes(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)

	account, err := service.CreateBankAccount(context.Background(), testTenant(t), testAudit(), CreateBankAccountInput{
		BankName:            " Bank ",
		AccountNumberMasked: " ****1234 ",
		Currency:            "idr",
	})
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}
	if account.BankName != "Bank" || account.AccountNumberMasked != "****1234" || account.Currency != "IDR" {
		t.Errorf("account = %+v, want trimmed and uppercase currency", account)
	}
}

func TestUpdateBankAccountMergesFields(t *testing.T) {
	store := newFakeStore()
	tenant := testTenant(t)
	existing := domain.BankAccount{
		ID:                  uuid.New(),
		OrganizationID:      tenant.OrganizationID(),
		BankName:            "Old Bank",
		AccountNumberMasked: "****1111",
		Currency:            "IDR",
		Status:              domain.BankAccountStatusActive,
	}
	store.banks[existing.ID] = existing
	service := NewService(store)

	status := "inactive"
	updated, err := service.UpdateBankAccount(context.Background(), tenant, testAudit(), existing.ID, UpdateBankAccountInput{
		Status: &status,
	})
	if err != nil {
		t.Fatalf("UpdateBankAccount() error = %v", err)
	}
	if updated.Status != domain.BankAccountStatusInactive {
		t.Errorf("status = %q, want inactive", updated.Status)
	}
	if updated.BankName != "Old Bank" || updated.AccountNumberMasked != "****1111" || updated.Currency != "IDR" {
		t.Errorf("unchanged fields were modified: %+v", updated)
	}
}
