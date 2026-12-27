package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/organization"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeOrganizationService struct {
	current domain.Organization
	list    []domain.Organization
	created domain.Organization
	updated domain.Organization
	err     error

	lastTenant repository.Tenant
	lastAudit  organization.AuditInfo
	lastCreate organization.CreateInput
	lastUpdate organization.UpdateInput
}

func (f *fakeOrganizationService) Get(ctx context.Context, tenant repository.Tenant) (domain.Organization, error) {
	f.lastTenant = tenant
	return f.current, f.err
}

func (f *fakeOrganizationService) ListForUser(ctx context.Context, userID uuid.UUID) ([]domain.Organization, error) {
	return f.list, f.err
}

func (f *fakeOrganizationService) Create(ctx context.Context, tenant repository.Tenant, audit organization.AuditInfo, input organization.CreateInput) (domain.Organization, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastCreate = input
	return f.created, f.err
}

func (f *fakeOrganizationService) Update(ctx context.Context, tenant repository.Tenant, audit organization.AuditInfo, input organization.UpdateInput) (domain.Organization, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastUpdate = input
	return f.updated, f.err
}

func newOrganizationTestRouter(role domain.RoleName, service *fakeOrganizationService) *gin.Engine {
	authService := &fakeAuthService{principal: principalWithRoles(role)}
	return NewRouter(RouterConfig{Auth: authService, Organizations: service})
}

func TestOrganizationPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	orgID := uuid.New()
	service := &fakeOrganizationService{
		current: domain.Organization{ID: orgID, Name: "Nusantara", Slug: "nus", Status: domain.OrganizationStatusActive},
		list:    []domain.Organization{{ID: orgID, Name: "Nusantara", Slug: "nus", Status: domain.OrganizationStatusActive}},
		created: domain.Organization{ID: uuid.New(), Name: "New", Slug: "new", Status: domain.OrganizationStatusActive},
		updated: domain.Organization{ID: orgID, Name: "Updated", Slug: "nus", Status: domain.OrganizationStatusActive},
	}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst can read current", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/organization", wantStatus: http.StatusOK},
		{name: "analyst cannot update", role: domain.RoleAnalyst, method: http.MethodPatch, path: "/v1/organization", body: `{"name":"Updated"}`, wantStatus: http.StatusForbidden},
		{name: "analyst cannot list", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/organizations", wantStatus: http.StatusForbidden},
		{name: "analyst cannot create", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/organizations", body: `{"name":"New","slug":"new"}`, wantStatus: http.StatusForbidden},
		{name: "supervisor cannot update", role: domain.RoleSupervisor, method: http.MethodPatch, path: "/v1/organization", body: `{"name":"Updated"}`, wantStatus: http.StatusForbidden},
		{name: "admin can read current", role: domain.RoleAdmin, method: http.MethodGet, path: "/v1/organization", wantStatus: http.StatusOK},
		{name: "admin can update", role: domain.RoleAdmin, method: http.MethodPatch, path: "/v1/organization", body: `{"name":"Updated"}`, wantStatus: http.StatusOK},
		{name: "admin can list", role: domain.RoleAdmin, method: http.MethodGet, path: "/v1/organizations", wantStatus: http.StatusOK},
		{name: "admin can create", role: domain.RoleAdmin, method: http.MethodPost, path: "/v1/organizations", body: `{"name":"New","slug":"new"}`, wantStatus: http.StatusCreated},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := newOrganizationTestRouter(test.role, service)
			request := authenticatedRequest(test.method, test.path, test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestCreateOrganizationPassesAudit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := principalWithRoles(domain.RoleAdmin)
	service := &fakeOrganizationService{
		created: domain.Organization{ID: uuid.New(), Name: "New Org", Slug: "new-org", Status: domain.OrganizationStatusActive},
	}
	authService := &fakeAuthService{principal: principal}
	router := NewRouter(RouterConfig{Auth: authService, Organizations: service})

	request := authenticatedRequest(http.MethodPost, "/v1/organizations", `{"name":"New Org","slug":"new-org"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if service.lastTenant.OrganizationID() != principal.Organization.ID {
		t.Errorf("tenant = %s, want %s", service.lastTenant.OrganizationID(), principal.Organization.ID)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser || service.lastAudit.ActorID == nil || *service.lastAudit.ActorID != principal.User.ID {
		t.Errorf("audit actor = %+v, want user %s", service.lastAudit, principal.User.ID)
	}
	if service.lastAudit.RequestID == "" {
		t.Error("audit request_id is empty")
	}
	if service.lastCreate.Name != "New Org" || service.lastCreate.Slug != "new-org" {
		t.Errorf("input = %+v", service.lastCreate)
	}
}

func TestUpdateOrganizationInput(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeOrganizationService{
		updated: domain.Organization{ID: uuid.New(), Name: "Updated", Slug: "new-slug", Status: domain.OrganizationStatusActive},
	}
	router := newOrganizationTestRouter(domain.RoleAdmin, service)

	request := authenticatedRequest(http.MethodPatch, "/v1/organization", `{"name":"Updated","slug":"new-slug"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	if service.lastUpdate.Name == nil || *service.lastUpdate.Name != "Updated" {
		t.Errorf("name input = %+v", service.lastUpdate.Name)
	}
	if service.lastUpdate.Slug == nil || *service.lastUpdate.Slug != "new-slug" {
		t.Errorf("slug input = %+v", service.lastUpdate.Slug)
	}
}

func TestOrganizationErrorMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		err        error
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{name: "not found", err: repository.ErrNotFound, method: http.MethodGet, path: "/v1/organization", wantStatus: http.StatusNotFound, wantCode: CodeNotFound},
		{name: "duplicate", err: repository.ErrConflict, method: http.MethodPost, path: "/v1/organizations", body: `{"name":"New","slug":"new"}`, wantStatus: http.StatusConflict, wantCode: CodeDuplicate},
		{name: "validation", err: &organization.ValidationError{Fields: []organization.FieldError{{Field: "slug", Message: "is required"}}}, method: http.MethodPost, path: "/v1/organizations", body: `{"name":"New","slug":""}`, wantStatus: http.StatusBadRequest, wantCode: CodeValidation},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeOrganizationService{err: test.err}
			router := newOrganizationTestRouter(domain.RoleAdmin, service)
			request := authenticatedRequest(test.method, test.path, test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			body := decodeError(t, response)
			if body.Error.Code != test.wantCode {
				t.Errorf("code = %q, want %q", body.Error.Code, test.wantCode)
			}
		})
	}
}

func TestListOrganizationsResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	orgID := uuid.New()
	service := &fakeOrganizationService{
		list: []domain.Organization{{ID: orgID, Name: "Nusantara", Slug: "nus", Status: domain.OrganizationStatusActive}},
	}
	router := newOrganizationTestRouter(domain.RoleAdmin, service)

	request := authenticatedRequest(http.MethodGet, "/v1/organizations", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	var body struct {
		Data []struct {
			ID   uuid.UUID `json:"id"`
			Slug string    `json:"slug"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != orgID || body.Data[0].Slug != "nus" {
		t.Errorf("data = %+v", body.Data)
	}
}
