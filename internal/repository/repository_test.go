package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/database"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/seed"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		os.Exit(m.Run())
	}

	ctx := context.Background()
	if err := database.MigrateUp(databaseURL); err != nil {
		log.Fatalf("migrate test database: %v", err)
	}

	pool, err := database.Open(ctx, databaseURL, 4)
	if err != nil {
		log.Fatalf("open test database: %v", err)
	}
	testPool = pool

	code := m.Run()
	pool.Close()
	os.Exit(code)
}

func newTestRepository(t *testing.T) *repository.Repository {
	t.Helper()

	if testPool == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	_, err := testPool.Exec(context.Background(),
		`TRUNCATE bank_entries, bank_statement_entries, bank_statements, outbox_events, import_row_errors, import_batches, raw_sources, user_roles, users, provider_accounts, bank_accounts, organizations CASCADE`)
	if err != nil {
		t.Fatalf("truncate test data: %v", err)
	}

	return repository.New(testPool)
}

func testAuditInfo() repository.AuditInfo {
	actorID := uuid.New()
	return repository.AuditInfo{
		ActorType: domain.AuditActorUser,
		ActorID:   &actorID,
		RequestID: "req-test",
	}
}

func TestOrganizationCreateAndGet(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	slug := "org-" + uuid.NewString()
	created, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Demo",
		Slug: slug,
	})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	if created.ID == uuid.Nil {
		t.Error("CreateOrganization() returned nil id")
	}
	if created.Status != domain.OrganizationStatusActive {
		t.Errorf("Status = %q, want %q", created.Status, domain.OrganizationStatusActive)
	}
	if created.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}

	byID, err := repo.GetOrganizationByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetOrganizationByID() error = %v", err)
	}
	if byID.ID != created.ID {
		t.Errorf("ID = %s, want %s", byID.ID, created.ID)
	}

	bySlug, err := repo.GetOrganizationBySlug(ctx, slug)
	if err != nil {
		t.Fatalf("GetOrganizationBySlug() error = %v", err)
	}
	if bySlug.ID != created.ID {
		t.Errorf("ID = %s, want %s", bySlug.ID, created.ID)
	}

	if _, err := repo.GetOrganizationByID(ctx, uuid.New()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetOrganizationByID(unknown) error = %v, want ErrNotFound", err)
	}

	_, err = repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Demo Duplicate",
		Slug: slug,
	})
	if !errors.Is(err, repository.ErrConflict) {
		t.Errorf("CreateOrganization(duplicate slug) error = %v, want ErrConflict", err)
	}
}

func TestOrganizationUpdateAndAudit(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	actorOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Actor",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization(actor) error = %v", err)
	}
	actorTenant, err := repository.NewTenant(actorOrg.ID)
	if err != nil {
		t.Fatalf("NewTenant(actor) error = %v", err)
	}
	audit := testAuditInfo()

	created, err := repo.CreateOrganizationWithAudit(ctx, actorTenant, repository.CreateOrganizationParams{
		Name: "Provisioned Org",
		Slug: "org-" + uuid.NewString(),
	}, audit)
	if err != nil {
		t.Fatalf("CreateOrganizationWithAudit() error = %v", err)
	}

	createdTenant, err := repository.NewTenant(created.ID)
	if err != nil {
		t.Fatalf("NewTenant(created) error = %v", err)
	}

	createEvents, err := repo.ListAuditEventsByEntity(ctx, createdTenant, "organization", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity(create) error = %v", err)
	}
	if len(createEvents) != 1 || createEvents[0].Action != "organization.create" {
		t.Fatalf("create audit = %+v, want one organization.create", createEvents)
	}
	if createEvents[0].ActorID == nil || *createEvents[0].ActorID != *audit.ActorID {
		t.Errorf("create audit actor = %+v", createEvents[0])
	}

	// The creator tenant must not receive another tenant's organization
	// metadata in its audit feed.
	actorEvents, err := repo.ListAuditEventsByEntity(ctx, actorTenant, "organization", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity(actor) error = %v", err)
	}
	if len(actorEvents) != 0 {
		t.Errorf("creator org audit = %+v, want empty", actorEvents)
	}
	updated, err := repo.UpdateOrganization(ctx, createdTenant, repository.UpdateOrganizationParams{
		ID:   created.ID,
		Name: "Updated Org",
		Slug: created.Slug,
	}, audit)
	if err != nil {
		t.Fatalf("UpdateOrganization() error = %v", err)
	}
	if updated.Name != "Updated Org" {
		t.Errorf("name = %q, want Updated Org", updated.Name)
	}

	updateEvents, err := repo.ListAuditEventsByEntity(ctx, createdTenant, "organization", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity(update) error = %v", err)
	}
	var updateEvent domain.AuditEvent
	for _, event := range updateEvents {
		if event.Action == "organization.update" {
			updateEvent = event
		}
	}
	if updateEvent.ID == uuid.Nil {
		t.Fatalf("update audit = %+v, want one organization.update", updateEvents)
	}
	if !json.Valid(updateEvent.Before) || !json.Valid(updateEvent.After) {
		t.Fatalf("update audit payload invalid: before=%s after=%s", updateEvent.Before, updateEvent.After)
	}
	if !strings.Contains(string(updateEvent.Before), "Provisioned Org") || !strings.Contains(string(updateEvent.After), "Updated Org") {
		t.Errorf("update audit before/after = %s / %s", updateEvent.Before, updateEvent.After)
	}

	if _, err := repo.UpdateOrganization(ctx, actorTenant, repository.UpdateOrganizationParams{
		ID:   created.ID,
		Name: "Cross Org",
		Slug: created.Slug,
	}, audit); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("UpdateOrganization(cross-org) error = %v, want ErrNotFound", err)
	}

	if _, err := repo.CreateOrganizationWithAudit(ctx, actorTenant, repository.CreateOrganizationParams{
		Name: "Duplicate Slug",
		Slug: created.Slug,
	}, audit); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("CreateOrganizationWithAudit(duplicate slug) error = %v, want ErrConflict", err)
	}

	user, err := repo.CreateUser(ctx, repository.CreateUserParams{
		Tenant:       createdTenant,
		Email:        "org-" + uuid.NewString() + "@example.test",
		PasswordHash: "hash",
		Name:         "Org User",
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	organizations, err := repo.ListOrganizationsByUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListOrganizationsByUser() error = %v", err)
	}
	if len(organizations) != 1 || organizations[0].ID != created.ID {
		t.Errorf("organizations = %+v, want only %s", organizations, created.ID)
	}
}

func TestUserAndRoles(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Demo",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, err := repository.NewTenant(org.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	email := "Analyst-" + uuid.NewString() + "@Example.com"
	user, err := repo.CreateUser(ctx, repository.CreateUserParams{
		Tenant:       tenant,
		Email:        email,
		PasswordHash: "hashed-password",
		Name:         "Analyst Demo",
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if user.Status != domain.UserStatusActive {
		t.Errorf("Status = %q, want %q", user.Status, domain.UserStatusActive)
	}

	byEmail, err := repo.GetUserByEmail(ctx, tenant, email)
	if err != nil {
		t.Fatalf("GetUserByEmail() error = %v", err)
	}
	if byEmail.ID != user.ID {
		t.Errorf("ID = %s, want %s", byEmail.ID, user.ID)
	}

	lowerEmail := strings.ToLower(email)
	if _, err := repo.GetUserByEmail(ctx, tenant, lowerEmail); err != nil {
		t.Errorf("GetUserByEmail(case-insensitive) error = %v", err)
	}

	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Other",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, err := repository.NewTenant(otherOrg.ID)
	if err != nil {
		t.Fatalf("NewTenant(other) error = %v", err)
	}
	if _, err := repo.GetUserByID(ctx, otherTenant, user.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetUserByID(other org) error = %v, want ErrNotFound", err)
	}

	for _, role := range []domain.RoleName{domain.RoleAnalyst, domain.RoleSupervisor} {
		if err := repo.AssignRole(ctx, tenant, user.ID, role); err != nil {
			t.Fatalf("AssignRole(%s) error = %v", role, err)
		}
	}
	if err := repo.AssignRole(ctx, tenant, user.ID, domain.RoleAnalyst); err != nil {
		t.Errorf("AssignRole(duplicate) error = %v, want nil", err)
	}

	roles, err := repo.ListRolesByUser(ctx, tenant, user.ID)
	if err != nil {
		t.Fatalf("ListRolesByUser() error = %v", err)
	}
	if len(roles) != 2 {
		t.Fatalf("ListRolesByUser() length = %d, want 2", len(roles))
	}
	if roles[0].Name != domain.RoleAnalyst || roles[1].Name != domain.RoleSupervisor {
		t.Errorf("roles = %v, want analyst and supervisor", roles)
	}

	if err := repo.AssignRole(ctx, tenant, user.ID, domain.RoleName("owner")); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("AssignRole(unknown) error = %v, want ErrNotFound", err)
	}
}

func TestProviderAndBankAccounts(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Demo",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, err := repository.NewTenant(org.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	provider, err := repo.CreateProviderAccount(ctx, repository.CreateProviderAccountParams{
		Tenant:             tenant,
		ProviderCode:       "alpha",
		Name:               "Alpha",
		ExternalAccountRef: "ext-" + uuid.NewString(),
		Config:             json.RawMessage(`{"endpoint":"https://alpha.example.test"}`),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateProviderAccount() error = %v", err)
	}
	if provider.Status != domain.ProviderAccountStatusActive {
		t.Errorf("Status = %q, want %q", provider.Status, domain.ProviderAccountStatusActive)
	}

	bank, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank Demo",
		AccountNumberMasked: "****1234",
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}

	providers, err := repo.ListProviderAccounts(ctx, tenant)
	if err != nil {
		t.Fatalf("ListProviderAccounts() error = %v", err)
	}
	if len(providers) != 1 || providers[0].ID != provider.ID {
		t.Errorf("providers = %v, want only %s", providers, provider.ID)
	}

	banks, err := repo.ListBankAccounts(ctx, tenant)
	if err != nil {
		t.Fatalf("ListBankAccounts() error = %v", err)
	}
	if len(banks) != 1 || banks[0].ID != bank.ID {
		t.Errorf("banks = %v, want only %s", banks, bank.ID)
	}

	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Other",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, err := repository.NewTenant(otherOrg.ID)
	if err != nil {
		t.Fatalf("NewTenant(other) error = %v", err)
	}
	if _, err := repo.GetProviderAccount(ctx, otherTenant, provider.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetProviderAccount(other org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetBankAccount(ctx, otherTenant, bank.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetBankAccount(other org) error = %v, want ErrNotFound", err)
	}

	otherProviders, err := repo.ListProviderAccounts(ctx, otherTenant)
	if err != nil {
		t.Fatalf("ListProviderAccounts(other) error = %v", err)
	}
	if len(otherProviders) != 0 {
		t.Errorf("other org providers = %v, want empty", otherProviders)
	}
	otherBanks, err := repo.ListBankAccounts(ctx, otherTenant)
	if err != nil {
		t.Fatalf("ListBankAccounts(other) error = %v", err)
	}
	if len(otherBanks) != 0 {
		t.Errorf("other org banks = %v, want empty", otherBanks)
	}
}

func TestAccountDuplicate(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Duplicate",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, err := repository.NewTenant(org.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	providerParams := repository.CreateProviderAccountParams{
		Tenant:             tenant,
		ProviderCode:       "alpha",
		Name:               "Alpha",
		ExternalAccountRef: "ext-" + uuid.NewString(),
	}
	if _, err := repo.CreateProviderAccount(ctx, providerParams, testAuditInfo()); err != nil {
		t.Fatalf("CreateProviderAccount() error = %v", err)
	}
	if _, err := repo.CreateProviderAccount(ctx, providerParams, testAuditInfo()); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("CreateProviderAccount(duplicate) error = %v, want ErrConflict", err)
	}

	bankParams := repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank Demo",
		AccountNumberMasked: "****9999",
		Currency:            "IDR",
	}
	if _, err := repo.CreateBankAccount(ctx, bankParams, testAuditInfo()); err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}
	if _, err := repo.CreateBankAccount(ctx, bankParams, testAuditInfo()); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("CreateBankAccount(duplicate) error = %v, want ErrConflict", err)
	}
}

func TestProviderAccountUpdateAndAudit(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Audit",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, err := repository.NewTenant(org.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	audit := testAuditInfo()

	created, err := repo.CreateProviderAccount(ctx, repository.CreateProviderAccountParams{
		Tenant:             tenant,
		ProviderCode:       "alpha",
		Name:               "Alpha",
		ExternalAccountRef: "ext-" + uuid.NewString(),
		Config:             json.RawMessage(`{"endpoint":"https://alpha.example.test"}`),
	}, audit)
	if err != nil {
		t.Fatalf("CreateProviderAccount() error = %v", err)
	}

	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "provider_account", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("audit events = %d, want 1", len(events))
	}
	if events[0].Action != "provider_account.create" {
		t.Errorf("action = %q, want provider_account.create", events[0].Action)
	}
	if events[0].ActorType != domain.AuditActorUser || events[0].ActorID == nil || *events[0].ActorID != *audit.ActorID {
		t.Errorf("actor = %+v, want user %s", events[0], *audit.ActorID)
	}
	if events[0].RequestID != audit.RequestID {
		t.Errorf("request_id = %q, want %q", events[0].RequestID, audit.RequestID)
	}
	if len(events[0].Before) != 0 {
		t.Errorf("before = %s, want empty", events[0].Before)
	}
	if !json.Valid(events[0].After) {
		t.Errorf("after is not valid JSON: %s", events[0].After)
	}

	updated, err := repo.UpdateProviderAccount(ctx, repository.UpdateProviderAccountParams{
		Tenant:             tenant,
		ID:                 created.ID,
		Name:               "Alpha Updated",
		ExternalAccountRef: created.ExternalAccountRef,
		Config:             json.RawMessage(`{"endpoint":"https://new.example.test"}`),
		Status:             domain.ProviderAccountStatusInactive,
	}, audit)
	if err != nil {
		t.Fatalf("UpdateProviderAccount() error = %v", err)
	}
	if updated.Name != "Alpha Updated" || updated.Status != domain.ProviderAccountStatusInactive {
		t.Errorf("updated = %+v, want name/status changed", updated)
	}

	events, err = repo.ListAuditEventsByEntity(ctx, tenant, "provider_account", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("audit events = %d, want 2", len(events))
	}

	var updateEvent domain.AuditEvent
	for _, event := range events {
		if event.Action == "provider_account.update" {
			updateEvent = event
		}
	}
	if updateEvent.ID == uuid.Nil {
		t.Fatal("update audit event not found")
	}
	if !json.Valid(updateEvent.Before) || !json.Valid(updateEvent.After) {
		t.Fatalf("update audit payload invalid: before=%s after=%s", updateEvent.Before, updateEvent.After)
	}
	if !strings.Contains(string(updateEvent.Before), "Alpha") || !strings.Contains(string(updateEvent.After), "Alpha Updated") {
		t.Errorf("audit before/after = %s / %s", updateEvent.Before, updateEvent.After)
	}
}

func TestBankAccountUpdateAndAudit(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Bank Audit",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, err := repository.NewTenant(org.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	audit := testAuditInfo()

	created, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank Demo",
		AccountNumberMasked: "****8888",
		Currency:            "IDR",
	}, audit)
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}

	updated, err := repo.UpdateBankAccount(ctx, repository.UpdateBankAccountParams{
		Tenant:              tenant,
		ID:                  created.ID,
		BankName:            "Bank Updated",
		AccountNumberMasked: created.AccountNumberMasked,
		Currency:            "USD",
		Status:              domain.BankAccountStatusInactive,
	}, audit)
	if err != nil {
		t.Fatalf("UpdateBankAccount() error = %v", err)
	}
	if updated.BankName != "Bank Updated" || updated.Currency != "USD" || updated.Status != domain.BankAccountStatusInactive {
		t.Errorf("updated = %+v, want bank/currency/status changed", updated)
	}

	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "bank_account", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("audit events = %d, want 2", len(events))
	}
	if events[0].Action != "bank_account.create" || events[1].Action != "bank_account.update" {
		t.Errorf("actions = %q, %q", events[0].Action, events[1].Action)
	}
}

func TestTenantIsolation(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	orgA, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Tenant A",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization(A) error = %v", err)
	}
	orgB, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Tenant B",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization(B) error = %v", err)
	}
	tenantA, err := repository.NewTenant(orgA.ID)
	if err != nil {
		t.Fatalf("NewTenant(A) error = %v", err)
	}
	tenantB, err := repository.NewTenant(orgB.ID)
	if err != nil {
		t.Fatalf("NewTenant(B) error = %v", err)
	}

	userA, err := repo.CreateUser(ctx, repository.CreateUserParams{
		Tenant:       tenantA,
		Email:        "tenant-" + uuid.NewString() + "@example.test",
		PasswordHash: "hash",
		Name:         "Tenant User A",
	})
	if err != nil {
		t.Fatalf("CreateUser(A) error = %v", err)
	}

	if _, err := repo.GetUserByID(ctx, tenantB, userA.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetUserByID(cross-org) error = %v, want ErrNotFound", err)
	}

	if err := repo.AssignRole(ctx, tenantB, userA.ID, domain.RoleAnalyst); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("AssignRole(cross-org) error = %v, want ErrNotFound", err)
	}

	roles, err := repo.ListRolesByUser(ctx, tenantB, userA.ID)
	if err != nil {
		t.Fatalf("ListRolesByUser(cross-org) error = %v", err)
	}
	if len(roles) != 0 {
		t.Errorf("ListRolesByUser(cross-org) = %v, want empty", roles)
	}

	if err := repo.AssignRole(ctx, tenantA, userA.ID, domain.RoleAnalyst); err != nil {
		t.Fatalf("AssignRole(same-org) error = %v", err)
	}

	if _, err := repo.CreateSession(ctx, repository.CreateSessionParams{
		Tenant:    tenantB,
		UserID:    userA.ID,
		TokenHash: "cross-org-" + uuid.NewString(),
		ExpiresAt: time.Now().Add(time.Hour),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreateSession(cross-org) error = %v, want ErrInvalidReference", err)
	}

	providerA, err := repo.CreateProviderAccount(ctx, repository.CreateProviderAccountParams{
		Tenant:             tenantA,
		ProviderCode:       "alpha",
		Name:               "Alpha A",
		ExternalAccountRef: "ext-" + uuid.NewString(),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateProviderAccount(A) error = %v", err)
	}
	bankA, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenantA,
		BankName:            "Bank A",
		AccountNumberMasked: "****1111",
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount(A) error = %v", err)
	}

	if _, err := repo.GetProviderAccount(ctx, tenantB, providerA.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetProviderAccount(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetBankAccount(ctx, tenantB, bankA.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetBankAccount(cross-org) error = %v, want ErrNotFound", err)
	}

	if _, err := repo.UpdateProviderAccount(ctx, repository.UpdateProviderAccountParams{
		Tenant:             tenantB,
		ID:                 providerA.ID,
		Name:               providerA.Name,
		ExternalAccountRef: providerA.ExternalAccountRef,
		Config:             providerA.Config,
		Status:             providerA.Status,
	}, testAuditInfo()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("UpdateProviderAccount(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.UpdateBankAccount(ctx, repository.UpdateBankAccountParams{
		Tenant:              tenantB,
		ID:                  bankA.ID,
		BankName:            bankA.BankName,
		AccountNumberMasked: bankA.AccountNumberMasked,
		Currency:            bankA.Currency,
		Status:              bankA.Status,
	}, testAuditInfo()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("UpdateBankAccount(cross-org) error = %v, want ErrNotFound", err)
	}

	providersB, err := repo.ListProviderAccounts(ctx, tenantB)
	if err != nil {
		t.Fatalf("ListProviderAccounts(B) error = %v", err)
	}
	if len(providersB) != 0 {
		t.Errorf("ListProviderAccounts(B) = %v, want empty", providersB)
	}
	banksB, err := repo.ListBankAccounts(ctx, tenantB)
	if err != nil {
		t.Fatalf("ListBankAccounts(B) error = %v", err)
	}
	if len(banksB) != 0 {
		t.Errorf("ListBankAccounts(B) = %v, want empty", banksB)
	}
}

func TestSeedDemo(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	expectedUsers := 0
	for _, organization := range seed.DemoOrganizations {
		expectedUsers += len(organization.Users)
	}

	first, err := seed.Run(ctx, repo, "demo-password")
	if err != nil {
		t.Fatalf("seed.Run(first) error = %v", err)
	}
	if first.OrganizationsCreated != len(seed.DemoOrganizations) {
		t.Errorf("OrganizationsCreated = %d, want %d", first.OrganizationsCreated, len(seed.DemoOrganizations))
	}
	if first.UsersCreated != expectedUsers {
		t.Errorf("UsersCreated = %d, want %d", first.UsersCreated, expectedUsers)
	}

	second, err := seed.Run(ctx, repo, "demo-password")
	if err != nil {
		t.Fatalf("seed.Run(second) error = %v", err)
	}
	if second.OrganizationsCreated != 0 || second.UsersCreated != 0 {
		t.Errorf("second run created organizations=%d users=%d, want 0 and 0", second.OrganizationsCreated, second.UsersCreated)
	}
	if second.ExistingUsers != expectedUsers {
		t.Errorf("ExistingUsers = %d, want %d", second.ExistingUsers, expectedUsers)
	}

	nus, err := repo.GetOrganizationBySlug(ctx, "nus")
	if err != nil {
		t.Fatalf("GetOrganizationBySlug(nus) error = %v", err)
	}
	acme, err := repo.GetOrganizationBySlug(ctx, "acme")
	if err != nil {
		t.Fatalf("GetOrganizationBySlug(acme) error = %v", err)
	}
	nusTenant, err := repository.NewTenant(nus.ID)
	if err != nil {
		t.Fatalf("NewTenant(nus) error = %v", err)
	}
	acmeTenant, err := repository.NewTenant(acme.ID)
	if err != nil {
		t.Fatalf("NewTenant(acme) error = %v", err)
	}

	nusAnalyst, err := repo.GetUserByEmail(ctx, nusTenant, "analyst@example.test")
	if err != nil {
		t.Fatalf("GetUserByEmail(nus) error = %v", err)
	}
	acmeAnalyst, err := repo.GetUserByEmail(ctx, acmeTenant, "analyst@example.test")
	if err != nil {
		t.Fatalf("GetUserByEmail(acme) error = %v", err)
	}
	if nusAnalyst.ID == acmeAnalyst.ID {
		t.Error("same email in different organizations returned the same user")
	}

	roles, err := repo.ListRolesByUser(ctx, nusTenant, nusAnalyst.ID)
	if err != nil {
		t.Fatalf("ListRolesByUser() error = %v", err)
	}
	if len(roles) != 1 || roles[0].Name != domain.RoleAnalyst {
		t.Errorf("roles = %v, want analyst", roles)
	}
}

func TestSessionLifecycle(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Session",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, err := repository.NewTenant(org.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	user, err := repo.CreateUser(ctx, repository.CreateUserParams{
		Tenant:       tenant,
		Email:        "session-" + uuid.NewString() + "@example.test",
		PasswordHash: "hash",
		Name:         "Session User",
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	session, err := repo.CreateSession(ctx, repository.CreateSessionParams{
		Tenant:    tenant,
		UserID:    user.ID,
		TokenHash: "session-" + uuid.NewString(),
		ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
	if session.ID == uuid.Nil {
		t.Error("CreateSession() returned nil id")
	}
	if session.ExpiresAt.IsZero() {
		t.Error("CreateSession() returned zero expires_at")
	}

	loaded, err := repo.GetSessionByTokenHash(ctx, session.TokenHash)
	if err != nil {
		t.Fatalf("GetSessionByTokenHash() error = %v", err)
	}
	if loaded.ID != session.ID || loaded.UserID != user.ID || loaded.OrganizationID != org.ID {
		t.Errorf("session = %+v, want id=%s user=%s org=%s", loaded, session.ID, user.ID, org.ID)
	}

	if err := repo.RevokeSession(ctx, session.TokenHash); err != nil {
		t.Fatalf("RevokeSession() error = %v", err)
	}
	if _, err := repo.GetSessionByTokenHash(ctx, session.TokenHash); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetSessionByTokenHash(revoked) error = %v, want ErrNotFound", err)
	}

	expiredHash := "expired-" + uuid.NewString()
	if _, err := repo.CreateSession(ctx, repository.CreateSessionParams{
		Tenant:    tenant,
		UserID:    user.ID,
		TokenHash: expiredHash,
		ExpiresAt: time.Now().Add(-time.Minute),
	}); err != nil {
		t.Fatalf("CreateSession(expired) error = %v", err)
	}
	if _, err := repo.GetSessionByTokenHash(ctx, expiredHash); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetSessionByTokenHash(expired) error = %v, want ErrNotFound", err)
	}
}

func TestAuthLoginMultiOrg(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	if _, err := seed.Run(ctx, repo, "demo-password"); err != nil {
		t.Fatalf("seed.Run() error = %v", err)
	}

	service := auth.NewService(repo, time.Hour)
	nus, err := service.Login(ctx, auth.LoginInput{
		OrganizationSlug: "nus",
		Email:            "analyst@example.test",
		Password:         "demo-password",
	})
	if err != nil {
		t.Fatalf("Login(nus) error = %v", err)
	}
	acme, err := service.Login(ctx, auth.LoginInput{
		OrganizationSlug: "acme",
		Email:            "analyst@example.test",
		Password:         "demo-password",
	})
	if err != nil {
		t.Fatalf("Login(acme) error = %v", err)
	}

	if nus.Organization.Slug != "nus" || acme.Organization.Slug != "acme" {
		t.Errorf("organization slugs = %q, %q; want nus, acme", nus.Organization.Slug, acme.Organization.Slug)
	}
	if nus.User.ID == acme.User.ID {
		t.Error("same email in different organizations returned the same user")
	}
	if nus.Token == "" || acme.Token == "" || nus.Token == acme.Token {
		t.Error("session tokens are empty or duplicated")
	}
}
