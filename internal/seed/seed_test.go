package seed

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	organizations map[string]domain.Organization
	users         map[string]domain.User
	roles         map[uuid.UUID][]domain.RoleName
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		organizations: make(map[string]domain.Organization),
		users:         make(map[string]domain.User),
		roles:         make(map[uuid.UUID][]domain.RoleName),
	}
}

func (s *fakeStore) GetOrganizationBySlug(_ context.Context, slug string) (domain.Organization, error) {
	organization, ok := s.organizations[slug]
	if !ok {
		return domain.Organization{}, repository.ErrNotFound
	}
	return organization, nil
}

func (s *fakeStore) CreateOrganization(_ context.Context, params repository.CreateOrganizationParams) (domain.Organization, error) {
	organization := domain.Organization{
		ID:        uuid.New(),
		Name:      params.Name,
		Slug:      params.Slug,
		Status:    domain.OrganizationStatusActive,
		CreatedAt: time.Now(),
	}
	s.organizations[params.Slug] = organization
	return organization, nil
}

func (s *fakeStore) GetUserByEmail(_ context.Context, tenant repository.Tenant, email string) (domain.User, error) {
	user, ok := s.users[userKey(tenant.OrganizationID(), email)]
	if !ok {
		return domain.User{}, repository.ErrNotFound
	}
	return user, nil
}

func (s *fakeStore) CreateUser(_ context.Context, params repository.CreateUserParams) (domain.User, error) {
	user := domain.User{
		ID:             uuid.New(),
		OrganizationID: params.Tenant.OrganizationID(),
		Email:          params.Email,
		PasswordHash:   params.PasswordHash,
		Name:           params.Name,
		Status:         domain.UserStatusActive,
		CreatedAt:      time.Now(),
	}
	s.users[userKey(params.Tenant.OrganizationID(), params.Email)] = user
	return user, nil
}

func (s *fakeStore) AssignRole(_ context.Context, _ repository.Tenant, userID uuid.UUID, roleName domain.RoleName) error {
	s.roles[userID] = append(s.roles[userID], roleName)
	return nil
}

func userKey(organizationID uuid.UUID, email string) string {
	return organizationID.String() + "|" + email
}

func TestRunCreatesDemoDataIdempotently(t *testing.T) {
	store := newFakeStore()
	ctx := context.Background()

	expectedUsers := 0
	for _, organization := range DemoOrganizations {
		expectedUsers += len(organization.Users)
	}

	first, err := Run(ctx, store, "demo-password")
	if err != nil {
		t.Fatalf("Run(first) error = %v", err)
	}
	if first.OrganizationsCreated != len(DemoOrganizations) {
		t.Errorf("OrganizationsCreated = %d, want %d", first.OrganizationsCreated, len(DemoOrganizations))
	}
	if first.UsersCreated != expectedUsers {
		t.Errorf("UsersCreated = %d, want %d", first.UsersCreated, expectedUsers)
	}

	second, err := Run(ctx, store, "demo-password")
	if err != nil {
		t.Fatalf("Run(second) error = %v", err)
	}
	if second.OrganizationsCreated != 0 {
		t.Errorf("OrganizationsCreated = %d, want 0", second.OrganizationsCreated)
	}
	if second.UsersCreated != 0 {
		t.Errorf("UsersCreated = %d, want 0", second.UsersCreated)
	}
	if second.ExistingUsers != expectedUsers {
		t.Errorf("ExistingUsers = %d, want %d", second.ExistingUsers, expectedUsers)
	}

	nus := store.organizations["nus"]
	acme := store.organizations["acme"]
	nusTenant, err := repository.NewTenant(nus.ID)
	if err != nil {
		t.Fatalf("NewTenant(nus) error = %v", err)
	}
	acmeTenant, err := repository.NewTenant(acme.ID)
	if err != nil {
		t.Fatalf("NewTenant(acme) error = %v", err)
	}
	nusAnalyst, err := store.GetUserByEmail(ctx, nusTenant, "analyst@example.test")
	if err != nil {
		t.Fatalf("GetUserByEmail(nus) error = %v", err)
	}
	acmeAnalyst, err := store.GetUserByEmail(ctx, acmeTenant, "analyst@example.test")
	if err != nil {
		t.Fatalf("GetUserByEmail(acme) error = %v", err)
	}
	if nusAnalyst.ID == acmeAnalyst.ID {
		t.Error("same email in different organizations returned the same user")
	}
	if len(store.roles[nusAnalyst.ID]) == 0 || store.roles[nusAnalyst.ID][0] != domain.RoleAnalyst {
		t.Errorf("nus analyst roles = %v, want analyst", store.roles[nusAnalyst.ID])
	}
}

func TestRunRequiresPassword(t *testing.T) {
	if _, err := Run(context.Background(), newFakeStore(), ""); err == nil {
		t.Fatal("Run(empty password) error = nil, want error")
	}
}
