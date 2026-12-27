package organization

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	organizations map[uuid.UUID]domain.Organization
	list          []domain.Organization
	err           error

	lastTenant repository.Tenant
	lastAudit  repository.AuditInfo
	lastCreate repository.CreateOrganizationParams
	lastUpdate repository.UpdateOrganizationParams
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		organizations: make(map[uuid.UUID]domain.Organization),
	}
}

func (s *fakeStore) GetOrganizationByID(_ context.Context, id uuid.UUID) (domain.Organization, error) {
	organization, ok := s.organizations[id]
	if !ok {
		return domain.Organization{}, repository.ErrNotFound
	}
	return organization, nil
}

func (s *fakeStore) ListOrganizationsByUser(_ context.Context, _ uuid.UUID) ([]domain.Organization, error) {
	return s.list, s.err
}

func (s *fakeStore) CreateOrganizationWithAudit(_ context.Context, tenant repository.Tenant, params repository.CreateOrganizationParams, audit repository.AuditInfo) (domain.Organization, error) {
	s.lastTenant = tenant
	s.lastCreate = params
	s.lastAudit = audit
	if s.err != nil {
		return domain.Organization{}, s.err
	}

	organization := domain.Organization{
		ID:     uuid.New(),
		Name:   params.Name,
		Slug:   params.Slug,
		Status: domain.OrganizationStatusActive,
	}
	s.organizations[organization.ID] = organization
	return organization, nil
}

func (s *fakeStore) UpdateOrganization(_ context.Context, tenant repository.Tenant, params repository.UpdateOrganizationParams, audit repository.AuditInfo) (domain.Organization, error) {
	s.lastTenant = tenant
	s.lastUpdate = params
	s.lastAudit = audit
	if s.err != nil {
		return domain.Organization{}, s.err
	}

	organization, ok := s.organizations[params.ID]
	if !ok {
		return domain.Organization{}, repository.ErrNotFound
	}
	organization.Name = params.Name
	organization.Slug = params.Slug
	s.organizations[organization.ID] = organization
	return organization, nil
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

func TestCreateValidation(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)

	_, err := service.Create(context.Background(), testTenant(t), testAudit(), CreateInput{Name: "", Slug: "Bad Slug"})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	if len(validation.Fields) != 2 {
		t.Errorf("fields = %d, want 2", len(validation.Fields))
	}
	if store.lastCreate.Name != "" {
		t.Error("store was called for invalid input")
	}
}

func TestCreateNormalizes(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)
	audit := testAudit()

	organization, err := service.Create(context.Background(), testTenant(t), audit, CreateInput{
		Name: " New Org ",
		Slug: " New-Slug ",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if organization.Name != "New Org" || organization.Slug != "new-slug" {
		t.Errorf("organization = %+v, want trimmed name and lowercased slug", organization)
	}
	if store.lastAudit.ActorID == nil || *store.lastAudit.ActorID != *audit.ActorID {
		t.Errorf("audit = %+v, want actor %s", store.lastAudit, *audit.ActorID)
	}
}

func TestCreateConflict(t *testing.T) {
	store := newFakeStore()
	store.err = repository.ErrConflict
	service := NewService(store)

	_, err := service.Create(context.Background(), testTenant(t), testAudit(), CreateInput{Name: "Org", Slug: "org"})
	if !errors.Is(err, repository.ErrConflict) {
		t.Errorf("error = %v, want ErrConflict", err)
	}
}

func TestUpdateMergesFields(t *testing.T) {
	store := newFakeStore()
	tenant := testTenant(t)
	existing := domain.Organization{
		ID:     tenant.OrganizationID(),
		Name:   "Old Name",
		Slug:   "old-slug",
		Status: domain.OrganizationStatusActive,
	}
	store.organizations[existing.ID] = existing
	service := NewService(store)

	name := " New Name "
	updated, err := service.Update(context.Background(), tenant, testAudit(), UpdateInput{Name: &name})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Name != "New Name" {
		t.Errorf("name = %q, want New Name", updated.Name)
	}
	if updated.Slug != "old-slug" {
		t.Errorf("slug = %q, want old-slug", updated.Slug)
	}
}

func TestUpdateValidation(t *testing.T) {
	store := newFakeStore()
	tenant := testTenant(t)
	store.organizations[tenant.OrganizationID()] = domain.Organization{
		ID:     tenant.OrganizationID(),
		Name:   "Org",
		Slug:   "org",
		Status: domain.OrganizationStatusActive,
	}
	service := NewService(store)

	slug := "Bad Slug"
	_, err := service.Update(context.Background(), tenant, testAudit(), UpdateInput{Slug: &slug})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
}

func TestUpdateRequiresField(t *testing.T) {
	store := newFakeStore()
	tenant := testTenant(t)
	store.organizations[tenant.OrganizationID()] = domain.Organization{
		ID:     tenant.OrganizationID(),
		Name:   "Org",
		Slug:   "org",
		Status: domain.OrganizationStatusActive,
	}
	service := NewService(store)

	_, err := service.Update(context.Background(), tenant, testAudit(), UpdateInput{})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
}

func TestUpdateNotFound(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)

	_, err := service.Update(context.Background(), testTenant(t), testAudit(), UpdateInput{})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

func TestListForUser(t *testing.T) {
	store := newFakeStore()
	store.list = []domain.Organization{{ID: uuid.New(), Name: "Org", Slug: "org", Status: domain.OrganizationStatusActive}}
	service := NewService(store)

	organizations, err := service.ListForUser(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("ListForUser() error = %v", err)
	}
	if len(organizations) != 1 || organizations[0].ID != store.list[0].ID {
		t.Errorf("organizations = %+v", organizations)
	}
}
