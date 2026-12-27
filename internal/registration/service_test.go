package registration

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	organizationsBySlug map[string]domain.Organization
	usersByEmail        map[string]domain.User
	createdOrgParams    *repository.CreateOrganizationWithOwnerParams
	createdOrgAudit     repository.AuditInfo
	createdJoinParams   *repository.CreateJoinRequestParams
	listLimit           int
	approvedParams      *repository.ApproveJoinRequestParams
	rejectedParams      *repository.RejectJoinRequestParams
	err                 error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		organizationsBySlug: map[string]domain.Organization{
			"nus":  {ID: uuid.New(), Name: "Nusantara", Slug: "nus", Status: domain.OrganizationStatusActive},
			"susp": {ID: uuid.New(), Name: "Suspended", Slug: "susp", Status: domain.OrganizationStatusSuspended},
		},
		usersByEmail: make(map[string]domain.User),
	}
}

func fakeKey(organizationID uuid.UUID, email string) string {
	return organizationID.String() + "|" + email
}

func (s *fakeStore) GetOrganizationBySlug(_ context.Context, slug string) (domain.Organization, error) {
	if s.err != nil {
		return domain.Organization{}, s.err
	}
	organization, ok := s.organizationsBySlug[slug]
	if !ok {
		return domain.Organization{}, repository.ErrNotFound
	}
	return organization, nil
}

func (s *fakeStore) GetUserByEmail(_ context.Context, tenant repository.Tenant, email string) (domain.User, error) {
	user, ok := s.usersByEmail[fakeKey(tenant.OrganizationID(), email)]
	if !ok {
		return domain.User{}, repository.ErrNotFound
	}
	return user, nil
}

func (s *fakeStore) CreateOrganizationWithOwner(_ context.Context, params repository.CreateOrganizationWithOwnerParams, audit repository.AuditInfo) (domain.Organization, domain.User, error) {
	if s.err != nil {
		return domain.Organization{}, domain.User{}, s.err
	}
	s.createdOrgParams = &params
	s.createdOrgAudit = audit
	organization := domain.Organization{
		ID:     uuid.New(),
		Name:   params.OrganizationName,
		Slug:   params.OrganizationSlug,
		Status: domain.OrganizationStatusActive,
	}
	user := domain.User{
		ID:             uuid.New(),
		OrganizationID: organization.ID,
		Email:          params.OwnerEmail,
		Name:           params.OwnerName,
		PasswordHash:   params.OwnerPasswordHash,
		Status:         domain.UserStatusActive,
	}
	return organization, user, nil
}

func (s *fakeStore) CreateJoinRequest(_ context.Context, params repository.CreateJoinRequestParams) (domain.JoinRequest, error) {
	if s.err != nil {
		return domain.JoinRequest{}, s.err
	}
	s.createdJoinParams = &params
	return domain.JoinRequest{
		ID:             uuid.New(),
		OrganizationID: params.Tenant.OrganizationID(),
		Email:          params.Email,
		Name:           params.Name,
		PasswordHash:   params.PasswordHash,
		Status:         domain.JoinRequestStatusPending,
	}, nil
}

func (s *fakeStore) ListPendingJoinRequests(_ context.Context, _ repository.Tenant, limit int) ([]domain.JoinRequest, error) {
	s.listLimit = limit
	return []domain.JoinRequest{{ID: uuid.New(), Email: "join@example.test", Status: domain.JoinRequestStatusPending}}, s.err
}

func (s *fakeStore) ApproveJoinRequest(_ context.Context, params repository.ApproveJoinRequestParams) (repository.ApproveJoinRequestResult, error) {
	if s.err != nil {
		return repository.ApproveJoinRequestResult{}, s.err
	}
	s.approvedParams = &params
	role := params.Role
	return repository.ApproveJoinRequestResult{
		Request: domain.JoinRequest{ID: params.RequestID, Status: domain.JoinRequestStatusApproved, AssignedRole: &role},
		User:    domain.User{ID: uuid.New(), Email: "join@example.test"},
	}, nil
}

func (s *fakeStore) RejectJoinRequest(_ context.Context, params repository.RejectJoinRequestParams) (domain.JoinRequest, error) {
	if s.err != nil {
		return domain.JoinRequest{}, s.err
	}
	s.rejectedParams = &params
	return domain.JoinRequest{ID: params.RequestID, Status: domain.JoinRequestStatusRejected}, nil
}

func newTestService(store *fakeStore, seeder DemoSeeder) *Service {
	service := NewService(store, seeder)
	service.hashFunc = func(plain string) (string, error) {
		return "hashed:" + plain, nil
	}
	return service
}

func validWorkspaceInput() RegisterWorkspaceInput {
	return RegisterWorkspaceInput{
		OrganizationName: "Baru",
		OrganizationSlug: "baru",
		Name:             "Owner",
		Email:            "owner@example.test",
		Password:         "long-enough",
	}
}

func TestRegisterWorkspaceValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*RegisterWorkspaceInput)
		field  string
	}{
		{name: "missing org name", mutate: func(in *RegisterWorkspaceInput) { in.OrganizationName = "  " }, field: "organization_name"},
		{name: "invalid slug", mutate: func(in *RegisterWorkspaceInput) { in.OrganizationSlug = "Bad Slug" }, field: "organization_slug"},
		{name: "missing name", mutate: func(in *RegisterWorkspaceInput) { in.Name = "" }, field: "name"},
		{name: "invalid email", mutate: func(in *RegisterWorkspaceInput) { in.Email = "not-an-email" }, field: "email"},
		{name: "short password", mutate: func(in *RegisterWorkspaceInput) { in.Password = "short" }, field: "password"},
		{name: "password too long", mutate: func(in *RegisterWorkspaceInput) { in.Password = strings.Repeat("a", 73) }, field: "password"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := newFakeStore()
			service := newTestService(store, nil)
			input := validWorkspaceInput()
			test.mutate(&input)
			_, err := service.RegisterWorkspace(context.Background(), input, AuditInfo{ActorType: domain.AuditActorSystem})
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			if len(validation.Fields) != 1 || validation.Fields[0].Field != test.field {
				t.Errorf("fields = %+v, want field %q", validation.Fields, test.field)
			}
			if store.createdOrgParams != nil {
				t.Error("store.CreateOrganizationWithOwner was called for invalid input")
			}
		})
	}
}

func TestRegisterWorkspaceNormalizesAndSeedsDemo(t *testing.T) {
	store := newFakeStore()
	seededOrgID := uuid.Nil
	seededRequestID := ""
	service := newTestService(store, func(_ context.Context, organization domain.Organization, requestID string) error {
		seededOrgID = organization.ID
		seededRequestID = requestID
		return nil
	})

	input := validWorkspaceInput()
	input.OrganizationName = "  Baru  "
	input.OrganizationSlug = "  BARU "
	input.Name = "  Owner  "
	input.Email = "  owner@example.test "
	input.SeedDemoData = true

	result, err := service.RegisterWorkspace(context.Background(), input, AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "req-1"})
	if err != nil {
		t.Fatalf("RegisterWorkspace() error = %v", err)
	}
	if store.createdOrgParams == nil {
		t.Fatal("store.CreateOrganizationWithOwner was not called")
	}
	params := store.createdOrgParams
	if params.OrganizationName != "Baru" || params.OrganizationSlug != "baru" || params.OwnerName != "Owner" || params.OwnerEmail != "owner@example.test" {
		t.Errorf("params = %+v", params)
	}
	if params.OwnerPasswordHash != "hashed:long-enough" {
		t.Errorf("password hash = %q", params.OwnerPasswordHash)
	}
	if store.createdOrgAudit.ActorType != domain.AuditActorSystem || store.createdOrgAudit.RequestID != "req-1" {
		t.Errorf("audit = %+v", store.createdOrgAudit)
	}
	if !result.DemoSeeded || result.DemoSeedErr != nil {
		t.Errorf("demo seeded = %v err = %v", result.DemoSeeded, result.DemoSeedErr)
	}
	if seededOrgID != result.Organization.ID || seededRequestID != "req-1" {
		t.Errorf("seeder called with org=%s request=%q", seededOrgID, seededRequestID)
	}
}

func TestRegisterWorkspaceSkipsDemoAndCapturesSeedError(t *testing.T) {
	store := newFakeStore()
	called := false
	service := newTestService(store, func(context.Context, domain.Organization, string) error {
		called = true
		return errors.New("seed failed")
	})

	input := validWorkspaceInput()
	input.SeedDemoData = false
	result, err := service.RegisterWorkspace(context.Background(), input, AuditInfo{ActorType: domain.AuditActorSystem})
	if err != nil {
		t.Fatalf("RegisterWorkspace() error = %v", err)
	}
	if called || result.DemoSeeded || result.DemoSeedErr != nil {
		t.Errorf("seeder called = %v, result = %+v", called, result)
	}

	input.SeedDemoData = true
	result, err = service.RegisterWorkspace(context.Background(), input, AuditInfo{ActorType: domain.AuditActorSystem})
	if err != nil {
		t.Fatalf("RegisterWorkspace(seed) error = %v, want account still created", err)
	}
	if !called || result.DemoSeeded || result.DemoSeedErr == nil {
		t.Errorf("seeder called = %v, result = %+v", called, result)
	}
}

func TestRegisterWorkspaceSlugConflict(t *testing.T) {
	store := newFakeStore()
	store.err = repository.ErrConflict
	service := newTestService(store, nil)
	_, err := service.RegisterWorkspace(context.Background(), validWorkspaceInput(), AuditInfo{ActorType: domain.AuditActorSystem})
	if !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
}

func TestRequestJoin(t *testing.T) {
	store := newFakeStore()
	service := newTestService(store, nil)
	input := JoinInput{
		OrganizationSlug: " NUS ",
		Name:             " Join User ",
		Email:            " join@example.test ",
		Password:         "long-enough",
	}

	request, err := service.RequestJoin(context.Background(), input, AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "req-2"})
	if err != nil {
		t.Fatalf("RequestJoin() error = %v", err)
	}
	if request.Status != domain.JoinRequestStatusPending {
		t.Errorf("status = %q, want pending", request.Status)
	}
	if store.createdJoinParams == nil {
		t.Fatal("store.CreateJoinRequest was not called")
	}
	params := store.createdJoinParams
	if params.Email != "join@example.test" || params.Name != "Join User" || params.PasswordHash != "hashed:long-enough" {
		t.Errorf("params = %+v", params)
	}
	if params.Audit.RequestID != "req-2" || params.Audit.ActorType != domain.AuditActorSystem {
		t.Errorf("audit = %+v", params.Audit)
	}
}

func TestRequestJoinErrors(t *testing.T) {
	store := newFakeStore()
	nus := store.organizationsBySlug["nus"]
	store.usersByEmail[fakeKey(nus.ID, "member@example.test")] = domain.User{ID: uuid.New(), Email: "member@example.test"}
	service := newTestService(store, nil)
	ctx := context.Background()

	t.Run("unknown organization", func(t *testing.T) {
		_, err := service.RequestJoin(ctx, JoinInput{OrganizationSlug: "unknown", Name: "Join", Email: "join@example.test", Password: "long-enough"}, AuditInfo{})
		if !errors.Is(err, repository.ErrNotFound) {
			t.Fatalf("error = %v, want ErrNotFound", err)
		}
	})

	t.Run("suspended organization", func(t *testing.T) {
		_, err := service.RequestJoin(ctx, JoinInput{OrganizationSlug: "susp", Name: "Join", Email: "join@example.test", Password: "long-enough"}, AuditInfo{})
		if !errors.Is(err, repository.ErrNotFound) {
			t.Fatalf("error = %v, want ErrNotFound", err)
		}
	})

	t.Run("existing member", func(t *testing.T) {
		_, err := service.RequestJoin(ctx, JoinInput{OrganizationSlug: "nus", Name: "Join", Email: "member@example.test", Password: "long-enough"}, AuditInfo{})
		if !errors.Is(err, repository.ErrConflict) {
			t.Fatalf("error = %v, want ErrConflict", err)
		}
	})

	t.Run("validation", func(t *testing.T) {
		_, err := service.RequestJoin(ctx, JoinInput{OrganizationSlug: "", Name: "", Email: "bad", Password: "short"}, AuditInfo{})
		var validation *ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("error = %v, want ValidationError", err)
		}
		if len(validation.Fields) != 4 {
			t.Errorf("fields = %+v, want 4 field errors", validation.Fields)
		}
	})

	t.Run("duplicate pending", func(t *testing.T) {
		store.err = repository.ErrConflict
		t.Cleanup(func() { store.err = nil })
		_, err := service.RequestJoin(ctx, JoinInput{OrganizationSlug: "nus", Name: "Join", Email: "join@example.test", Password: "long-enough"}, AuditInfo{})
		if !errors.Is(err, repository.ErrConflict) {
			t.Fatalf("error = %v, want ErrConflict", err)
		}
	})
}

func TestApproveAndRejectJoinRequest(t *testing.T) {
	store := newFakeStore()
	service := newTestService(store, nil)
	ctx := context.Background()
	tenant, err := repository.NewTenant(store.organizationsBySlug["nus"].ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	requestID := uuid.New()
	actorID := uuid.New()
	audit := AuditInfo{ActorType: domain.AuditActorUser, ActorID: &actorID, RequestID: "req-3"}

	if _, err := service.ApproveJoinRequest(ctx, tenant, audit, requestID, "owner"); err == nil {
		t.Fatal("ApproveJoinRequest(invalid role) error = nil, want ValidationError")
	} else {
		var validation *ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("error = %v, want ValidationError", err)
		}
	}

	result, err := service.ApproveJoinRequest(ctx, tenant, audit, requestID, domain.RoleSupervisor)
	if err != nil {
		t.Fatalf("ApproveJoinRequest() error = %v", err)
	}
	if result.Request.Status != domain.JoinRequestStatusApproved {
		t.Errorf("status = %q, want approved", result.Request.Status)
	}
	if store.approvedParams == nil || store.approvedParams.Role != domain.RoleSupervisor || store.approvedParams.RequestID != requestID {
		t.Errorf("approve params = %+v", store.approvedParams)
	}
	if store.approvedParams.Audit.ActorID == nil || *store.approvedParams.Audit.ActorID != actorID {
		t.Errorf("audit actor = %+v", store.approvedParams.Audit)
	}

	rejected, err := service.RejectJoinRequest(ctx, tenant, audit, requestID)
	if err != nil {
		t.Fatalf("RejectJoinRequest() error = %v", err)
	}
	if rejected.Status != domain.JoinRequestStatusRejected {
		t.Errorf("status = %q, want rejected", rejected.Status)
	}
	if store.rejectedParams == nil || store.rejectedParams.RequestID != requestID {
		t.Errorf("reject params = %+v", store.rejectedParams)
	}
}

func TestListPendingJoinRequests(t *testing.T) {
	store := newFakeStore()
	service := newTestService(store, nil)
	tenant, err := repository.NewTenant(store.organizationsBySlug["nus"].ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	requests, err := service.ListPendingJoinRequests(context.Background(), tenant)
	if err != nil {
		t.Fatalf("ListPendingJoinRequests() error = %v", err)
	}
	if len(requests) != 1 || store.listLimit != defaultJoinRequestLimit {
		t.Errorf("requests = %d limit = %d", len(requests), store.listLimit)
	}
}
