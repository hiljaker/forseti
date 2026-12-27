package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/password"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	organizationsBySlug map[string]domain.Organization
	organizationsByID   map[uuid.UUID]domain.Organization
	usersByEmail        map[string]domain.User
	usersByID           map[uuid.UUID]domain.User
	pendingJoinRequests map[string]domain.JoinRequest
	roles               map[uuid.UUID][]domain.Role
	sessions            map[string]domain.Session
	apiKeys             map[uuid.UUID]domain.APIKey
}

func newFakeStore(t *testing.T) *fakeStore {
	t.Helper()

	hash, err := password.Hash("demo-password")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	nus := domain.Organization{ID: uuid.New(), Name: "Nusantara Demo", Slug: "nus", Status: domain.OrganizationStatusActive}
	acme := domain.Organization{ID: uuid.New(), Name: "Acme Demo", Slug: "acme", Status: domain.OrganizationStatusActive}
	analystRole := domain.Role{ID: uuid.New(), Name: domain.RoleAnalyst}

	nusAnalyst := domain.User{ID: uuid.New(), OrganizationID: nus.ID, Email: "analyst@example.test", PasswordHash: hash, Name: "Nusantara Analyst", Status: domain.UserStatusActive}
	acmeAnalyst := domain.User{ID: uuid.New(), OrganizationID: acme.ID, Email: "analyst@example.test", PasswordHash: hash, Name: "Acme Analyst", Status: domain.UserStatusActive}

	return &fakeStore{
		organizationsBySlug: map[string]domain.Organization{"nus": nus, "acme": acme},
		organizationsByID:   map[uuid.UUID]domain.Organization{nus.ID: nus, acme.ID: acme},
		usersByEmail: map[string]domain.User{
			userEmailKey(nus.ID, nusAnalyst.Email):   nusAnalyst,
			userEmailKey(acme.ID, acmeAnalyst.Email): acmeAnalyst,
		},
		usersByID: map[uuid.UUID]domain.User{
			nusAnalyst.ID:  nusAnalyst,
			acmeAnalyst.ID: acmeAnalyst,
		},
		pendingJoinRequests: make(map[string]domain.JoinRequest),
		roles: map[uuid.UUID][]domain.Role{
			nusAnalyst.ID:  {analystRole},
			acmeAnalyst.ID: {analystRole},
		},
		sessions: make(map[string]domain.Session),
		apiKeys:  make(map[uuid.UUID]domain.APIKey),
	}
}

func userEmailKey(organizationID uuid.UUID, email string) string {
	return organizationID.String() + "|" + email
}

func (s *fakeStore) GetOrganizationBySlug(_ context.Context, slug string) (domain.Organization, error) {
	organization, ok := s.organizationsBySlug[slug]
	if !ok {
		return domain.Organization{}, repository.ErrNotFound
	}
	return organization, nil
}

func (s *fakeStore) GetOrganizationByID(_ context.Context, id uuid.UUID) (domain.Organization, error) {
	organization, ok := s.organizationsByID[id]
	if !ok {
		return domain.Organization{}, repository.ErrNotFound
	}
	return organization, nil
}

func (s *fakeStore) GetUserByEmail(_ context.Context, tenant repository.Tenant, email string) (domain.User, error) {
	user, ok := s.usersByEmail[userEmailKey(tenant.OrganizationID(), email)]
	if !ok {
		return domain.User{}, repository.ErrNotFound
	}
	return user, nil
}

func (s *fakeStore) GetUserByID(_ context.Context, tenant repository.Tenant, userID uuid.UUID) (domain.User, error) {
	user, ok := s.usersByID[userID]
	if !ok || user.OrganizationID != tenant.OrganizationID() {
		return domain.User{}, repository.ErrNotFound
	}
	return user, nil
}

func (s *fakeStore) ListRolesByUser(_ context.Context, tenant repository.Tenant, userID uuid.UUID) ([]domain.Role, error) {
	user, ok := s.usersByID[userID]
	if !ok || user.OrganizationID != tenant.OrganizationID() {
		return nil, nil
	}
	return s.roles[userID], nil
}

func (s *fakeStore) CreateSession(_ context.Context, params repository.CreateSessionParams) (domain.Session, error) {
	user, ok := s.usersByID[params.UserID]
	if !ok || user.OrganizationID != params.Tenant.OrganizationID() {
		return domain.Session{}, repository.ErrInvalidReference
	}

	session := domain.Session{
		ID:             uuid.New(),
		OrganizationID: params.Tenant.OrganizationID(),
		UserID:         params.UserID,
		TokenHash:      params.TokenHash,
		CreatedAt:      time.Now(),
		ExpiresAt:      params.ExpiresAt,
	}
	s.sessions[params.TokenHash] = session
	return session, nil
}

func (s *fakeStore) GetSessionByTokenHash(_ context.Context, tokenHash string) (domain.Session, error) {
	session, ok := s.sessions[tokenHash]
	if !ok {
		return domain.Session{}, repository.ErrNotFound
	}
	return session, nil
}

func (s *fakeStore) RevokeSession(_ context.Context, tokenHash string) error {
	delete(s.sessions, tokenHash)
	return nil
}

func (s *fakeStore) GetPendingJoinRequestByEmail(_ context.Context, tenant repository.Tenant, email string) (domain.JoinRequest, error) {
	request, ok := s.pendingJoinRequests[userEmailKey(tenant.OrganizationID(), email)]
	if !ok {
		return domain.JoinRequest{}, repository.ErrNotFound
	}
	return request, nil
}

func (s *fakeStore) CompleteUserOnboarding(_ context.Context, tenant repository.Tenant, userID uuid.UUID, version int) (domain.User, error) {
	user, ok := s.usersByID[userID]
	if !ok || user.OrganizationID != tenant.OrganizationID() {
		return domain.User{}, repository.ErrNotFound
	}
	now := time.Now().UTC()
	user.OnboardingCompletedAt = &now
	user.OnboardingVersion = version
	s.usersByID[userID] = user
	key := userEmailKey(user.OrganizationID, user.Email)
	if existing, exists := s.usersByEmail[key]; exists && existing.ID == userID {
		s.usersByEmail[key] = user
	}
	return user, nil
}

func TestLoginMultiOrg(t *testing.T) {
	store := newFakeStore(t)
	service := NewService(store, time.Hour)
	ctx := context.Background()

	nus, err := service.Login(ctx, LoginInput{
		OrganizationSlug: "nus",
		Email:            "analyst@example.test",
		Password:         "demo-password",
	})
	if err != nil {
		t.Fatalf("Login(nus) error = %v", err)
	}
	if nus.Organization.Slug != "nus" || nus.User.Name != "Nusantara Analyst" {
		t.Errorf("Login(nus) returned wrong identity: %+v", nus)
	}
	if nus.Token == "" {
		t.Error("Login(nus) token is empty")
	}
	if _, ok := store.sessions[hashToken(nus.Token)]; !ok {
		t.Error("Login(nus) did not store a session")
	}

	acme, err := service.Login(ctx, LoginInput{
		OrganizationSlug: "acme",
		Email:            "analyst@example.test",
		Password:         "demo-password",
	})
	if err != nil {
		t.Fatalf("Login(acme) error = %v", err)
	}
	if acme.Organization.Slug != "acme" || acme.User.Name != "Acme Analyst" {
		t.Errorf("Login(acme) returned wrong identity: %+v", acme)
	}
	if acme.User.ID == nus.User.ID {
		t.Error("same email in different organizations returned the same user")
	}
}

func TestLoginPendingJoinRequest(t *testing.T) {
	store := newFakeStore(t)
	service := NewService(store, time.Hour)
	ctx := context.Background()

	hash, err := password.Hash("join-password")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	nus := store.organizationsBySlug["nus"]
	store.pendingJoinRequests[userEmailKey(nus.ID, "pending@example.test")] = domain.JoinRequest{
		ID:             uuid.New(),
		OrganizationID: nus.ID,
		Email:          "pending@example.test",
		Name:           "Pending User",
		PasswordHash:   hash,
		Status:         domain.JoinRequestStatusPending,
	}

	if _, err := service.Login(ctx, LoginInput{
		OrganizationSlug: "nus",
		Email:            "pending@example.test",
		Password:         "join-password",
	}); !errors.Is(err, ErrPendingApproval) {
		t.Errorf("Login(pending) error = %v, want ErrPendingApproval", err)
	}

	if _, err := service.Login(ctx, LoginInput{
		OrganizationSlug: "nus",
		Email:            "pending@example.test",
		Password:         "wrong-password",
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("Login(pending, wrong password) error = %v, want ErrInvalidCredentials", err)
	}
}

func TestCompleteOnboarding(t *testing.T) {
	store := newFakeStore(t)
	service := NewService(store, time.Hour)
	ctx := context.Background()

	nus := store.organizationsBySlug["nus"]
	user := store.usersByEmail[userEmailKey(nus.ID, "analyst@example.test")]
	if user.IsOnboardingComplete() {
		t.Fatal("fixture user should start with incomplete onboarding")
	}

	tenant, err := repository.NewTenant(nus.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	updated, err := service.CompleteOnboarding(ctx, tenant, user.ID)
	if err != nil {
		t.Fatalf("CompleteOnboarding() error = %v", err)
	}
	if !updated.IsOnboardingComplete() {
		t.Error("CompleteOnboarding() did not mark onboarding complete")
	}
	if updated.OnboardingVersion != domain.CurrentOnboardingVersion {
		t.Errorf("onboarding version = %d, want %d", updated.OnboardingVersion, domain.CurrentOnboardingVersion)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	store := newFakeStore(t)
	service := NewService(store, time.Hour)
	ctx := context.Background()

	tests := []LoginInput{
		{OrganizationSlug: "nus", Email: "analyst@example.test", Password: "wrong"},
		{OrganizationSlug: "unknown", Email: "analyst@example.test", Password: "demo-password"},
		{OrganizationSlug: "nus", Email: "unknown@example.test", Password: "demo-password"},
	}

	for _, input := range tests {
		if _, err := service.Login(ctx, input); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("Login(%+v) error = %v, want ErrInvalidCredentials", input, err)
		}
	}

	for id, user := range store.usersByID {
		user.Status = domain.UserStatusDisabled
		store.usersByID[id] = user
		store.usersByEmail[userEmailKey(user.OrganizationID, user.Email)] = user
	}
	if _, err := service.Login(ctx, LoginInput{
		OrganizationSlug: "nus",
		Email:            "analyst@example.test",
		Password:         "demo-password",
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("Login(disabled) error = %v, want ErrInvalidCredentials", err)
	}
}

func TestAuthenticateAndLogout(t *testing.T) {
	store := newFakeStore(t)
	service := NewService(store, time.Hour)
	ctx := context.Background()

	login, err := service.Login(ctx, LoginInput{
		OrganizationSlug: "nus",
		Email:            "analyst@example.test",
		Password:         "demo-password",
	})
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	principal, err := service.Authenticate(ctx, login.Token)
	if err != nil {
		t.Fatalf("Authenticate() error = %v", err)
	}
	if principal.User.ID != login.User.ID || principal.Organization.ID != login.Organization.ID {
		t.Errorf("Authenticate() returned wrong principal: %+v", principal)
	}

	if _, err := service.Authenticate(ctx, "unknown-token"); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("Authenticate(unknown) error = %v, want ErrUnauthorized", err)
	}
	if _, err := service.Authenticate(ctx, ""); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("Authenticate(empty) error = %v, want ErrUnauthorized", err)
	}

	if err := service.Logout(ctx, login.Token); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, err := service.Authenticate(ctx, login.Token); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("Authenticate(after logout) error = %v, want ErrUnauthorized", err)
	}
	if err := service.Logout(ctx, ""); err != nil {
		t.Errorf("Logout(empty) error = %v, want nil", err)
	}
}
