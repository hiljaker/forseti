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

	"github.com/hiljaker/forseti/internal/auth"
	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/platform/database"
	"github.com/hiljaker/forseti/internal/repository"
	"github.com/hiljaker/forseti/internal/seed"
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
		`TRUNCATE user_roles, users, provider_accounts, bank_accounts, organizations CASCADE`)
	if err != nil {
		t.Fatalf("truncate test data: %v", err)
	}

	return repository.New(testPool)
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

	email := "Analyst-" + uuid.NewString() + "@Example.com"
	user, err := repo.CreateUser(ctx, repository.CreateUserParams{
		OrganizationID: org.ID,
		Email:          email,
		PasswordHash:   "hashed-password",
		Name:           "Analyst Demo",
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}
	if user.Status != domain.UserStatusActive {
		t.Errorf("Status = %q, want %q", user.Status, domain.UserStatusActive)
	}

	byEmail, err := repo.GetUserByEmail(ctx, org.ID, email)
	if err != nil {
		t.Fatalf("GetUserByEmail() error = %v", err)
	}
	if byEmail.ID != user.ID {
		t.Errorf("ID = %s, want %s", byEmail.ID, user.ID)
	}

	lowerEmail := strings.ToLower(email)
	if _, err := repo.GetUserByEmail(ctx, org.ID, lowerEmail); err != nil {
		t.Errorf("GetUserByEmail(case-insensitive) error = %v", err)
	}

	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: "PT Other",
		Slug: "org-" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	if _, err := repo.GetUserByID(ctx, otherOrg.ID, user.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetUserByID(other org) error = %v, want ErrNotFound", err)
	}

	for _, role := range []domain.RoleName{domain.RoleAnalyst, domain.RoleSupervisor} {
		if err := repo.AssignRole(ctx, user.ID, role); err != nil {
			t.Fatalf("AssignRole(%s) error = %v", role, err)
		}
	}
	if err := repo.AssignRole(ctx, user.ID, domain.RoleAnalyst); err != nil {
		t.Errorf("AssignRole(duplicate) error = %v, want nil", err)
	}

	roles, err := repo.ListRolesByUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("ListRolesByUser() error = %v", err)
	}
	if len(roles) != 2 {
		t.Fatalf("ListRolesByUser() length = %d, want 2", len(roles))
	}
	if roles[0].Name != domain.RoleAnalyst || roles[1].Name != domain.RoleSupervisor {
		t.Errorf("roles = %v, want analyst and supervisor", roles)
	}

	if err := repo.AssignRole(ctx, user.ID, domain.RoleName("owner")); !errors.Is(err, repository.ErrNotFound) {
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

	provider, err := repo.CreateProviderAccount(ctx, repository.CreateProviderAccountParams{
		OrganizationID:     org.ID,
		ProviderCode:       "alpha",
		Name:               "Alpha",
		ExternalAccountRef: "ext-" + uuid.NewString(),
		Config:             json.RawMessage(`{"endpoint":"https://alpha.example.test"}`),
	})
	if err != nil {
		t.Fatalf("CreateProviderAccount() error = %v", err)
	}
	if provider.Status != domain.ProviderAccountStatusActive {
		t.Errorf("Status = %q, want %q", provider.Status, domain.ProviderAccountStatusActive)
	}

	bank, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		OrganizationID:      org.ID,
		BankName:            "Bank Demo",
		AccountNumberMasked: "****1234",
		Currency:            "IDR",
	})
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}

	providers, err := repo.ListProviderAccounts(ctx, org.ID)
	if err != nil {
		t.Fatalf("ListProviderAccounts() error = %v", err)
	}
	if len(providers) != 1 || providers[0].ID != provider.ID {
		t.Errorf("providers = %v, want only %s", providers, provider.ID)
	}

	banks, err := repo.ListBankAccounts(ctx, org.ID)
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
	if _, err := repo.GetProviderAccount(ctx, otherOrg.ID, provider.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetProviderAccount(other org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetBankAccount(ctx, otherOrg.ID, bank.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetBankAccount(other org) error = %v, want ErrNotFound", err)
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

	nusAnalyst, err := repo.GetUserByEmail(ctx, nus.ID, "analyst@example.test")
	if err != nil {
		t.Fatalf("GetUserByEmail(nus) error = %v", err)
	}
	acmeAnalyst, err := repo.GetUserByEmail(ctx, acme.ID, "analyst@example.test")
	if err != nil {
		t.Fatalf("GetUserByEmail(acme) error = %v", err)
	}
	if nusAnalyst.ID == acmeAnalyst.ID {
		t.Error("same email in different organizations returned the same user")
	}

	roles, err := repo.ListRolesByUser(ctx, nusAnalyst.ID)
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
	user, err := repo.CreateUser(ctx, repository.CreateUserParams{
		OrganizationID: org.ID,
		Email:          "session-" + uuid.NewString() + "@example.test",
		PasswordHash:   "hash",
		Name:           "Session User",
	})
	if err != nil {
		t.Fatalf("CreateUser() error = %v", err)
	}

	session, err := repo.CreateSession(ctx, repository.CreateSessionParams{
		OrganizationID: org.ID,
		UserID:         user.ID,
		TokenHash:      "session-" + uuid.NewString(),
		ExpiresAt:      time.Now().Add(time.Hour),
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
		OrganizationID: org.ID,
		UserID:         user.ID,
		TokenHash:      expiredHash,
		ExpiresAt:      time.Now().Add(-time.Minute),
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
