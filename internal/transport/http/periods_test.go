package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/period"
	"github.com/hiljaker/forseti/internal/repository"
)

type fakePeriodService struct {
	created      domain.Period
	listItems    []domain.Period
	period       domain.Period
	err          error
	lastInput    period.CreateInput
	lastList     period.ListInput
	lastAudit    repository.AuditInfo
	lastTenant   repository.Tenant
	lastID       uuid.UUID
	createCalled bool
	listCalled   bool
}

func (f *fakePeriodService) Create(_ context.Context, tenant repository.Tenant, audit repository.AuditInfo, input period.CreateInput) (domain.Period, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastInput = input
	f.createCalled = true
	return f.created, f.err
}

func (f *fakePeriodService) Get(_ context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Period, error) {
	f.lastTenant = tenant
	f.lastID = id
	return f.period, f.err
}

func (f *fakePeriodService) List(_ context.Context, tenant repository.Tenant, input period.ListInput) ([]domain.Period, error) {
	f.lastTenant = tenant
	f.lastList = input
	f.listCalled = true
	return f.listItems, f.err
}

func TestPeriodRoutesPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	createdAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	service := &fakePeriodService{
		created: domain.Period{
			ID:        periodID,
			StartDate: createdAt,
			EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
			Timezone:  "GMT+7",
			Status:    domain.PeriodStatusOpen,
			Version:   1,
			CreatedAt: createdAt,
		},
		period: domain.Period{ID: periodID, StartDate: createdAt, EndDate: createdAt, Timezone: "GMT+7", Status: domain.PeriodStatusOpen},
		listItems: []domain.Period{{
			ID: periodID, StartDate: createdAt, EndDate: createdAt, Timezone: "GMT+7", Status: domain.PeriodStatusOpen,
		}},
	}
	tests := []struct {
		name           string
		role           domain.RoleName
		wantCreateCode int
	}{
		{name: "analyst", role: domain.RoleAnalyst, wantCreateCode: http.StatusForbidden},
		{name: "supervisor", role: domain.RoleSupervisor, wantCreateCode: http.StatusForbidden},
		{name: "admin", role: domain.RoleAdmin, wantCreateCode: http.StatusCreated},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:   &fakeAuthService{principal: principalWithRoles(test.role)},
				Period: service,
			})
			listResponse := httptest.NewRecorder()
			router.ServeHTTP(listResponse, authenticatedRequest(http.MethodGet, "/v1/periods", ""))
			if listResponse.Code != http.StatusOK {
				t.Fatalf("list status = %d, want 200; body=%s", listResponse.Code, listResponse.Body.String())
			}
			getResponse := httptest.NewRecorder()
			router.ServeHTTP(getResponse, authenticatedRequest(http.MethodGet, "/v1/periods/"+periodID.String(), ""))
			if getResponse.Code != http.StatusOK {
				t.Fatalf("get status = %d, want 200; body=%s", getResponse.Code, getResponse.Body.String())
			}
			createResponse := httptest.NewRecorder()
			router.ServeHTTP(createResponse, authenticatedRequest(http.MethodPost, "/v1/periods",
				`{"start_date":"2026-01-01","end_date":"2026-01-31","timezone":"GMT+7"}`))
			if createResponse.Code != test.wantCreateCode {
				t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, test.wantCreateCode, createResponse.Body.String())
			}
		})
	}
}

func TestListPeriodsForwardsFilterAndResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	service := &fakePeriodService{listItems: []domain.Period{{
		ID:        periodID,
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Timezone:  "GMT+7",
		Status:    domain.PeriodStatusOpen,
		Version:   1,
	}}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Period: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/periods?status=open&limit=25", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastList.Status != "open" || service.lastList.Limit != 25 {
		t.Errorf("list input = %+v", service.lastList)
	}
	var body struct {
		Data       []periodResponse `json:"data"`
		NextCursor any              `json:"next_cursor"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != periodID || body.Data[0].StartDate != "2026-01-01" ||
		body.Data[0].EndDate != "2026-01-31" || body.Data[0].Status != "open" || body.Data[0].Timezone != "GMT+7" {
		t.Errorf("data = %+v", body.Data)
	}
	if body.NextCursor != nil {
		t.Errorf("next_cursor = %v, want nil", body.NextCursor)
	}

	invalid := httptest.NewRecorder()
	router.ServeHTTP(invalid, authenticatedRequest(http.MethodGet, "/v1/periods?limit=500", ""))
	if invalid.Code != http.StatusBadRequest {
		t.Errorf("invalid limit status = %d, want 400", invalid.Code)
	}
}

func TestCreatePeriodForwardsInputAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := principalWithRoles(domain.RoleAdmin)
	service := &fakePeriodService{created: domain.Period{
		ID:        uuid.New(),
		StartDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
		Timezone:  "GMT+7",
		Status:    domain.PeriodStatusOpen,
		Version:   1,
	}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principal},
		Period: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/periods",
		`{"start_date":"2026-02-01","end_date":"2026-02-28","timezone":"GMT+7"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	if !service.createCalled || service.lastInput.StartDate != "2026-02-01" || service.lastInput.EndDate != "2026-02-28" {
		t.Errorf("create input = %+v", service.lastInput)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser || service.lastAudit.ActorID == nil || *service.lastAudit.ActorID != principal.User.ID {
		t.Errorf("audit = %+v", service.lastAudit)
	}
	if service.lastTenant.OrganizationID() != principal.Organization.ID {
		t.Errorf("tenant = %s", service.lastTenant.OrganizationID())
	}
	var created periodResponse
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.StartDate != "2026-02-01" || created.EndDate != "2026-02-28" || created.Status != "open" {
		t.Errorf("created = %+v", created)
	}

	tests := []struct {
		name       string
		err        error
		body       string
		wantStatus int
	}{
		{name: "validation", err: &period.ValidationError{Fields: []period.FieldError{{Field: "start_date", Message: "must use YYYY-MM-DD"}}}, wantStatus: http.StatusBadRequest},
		{name: "overlap conflict", err: repository.ErrConflict, wantStatus: http.StatusConflict},
		{name: "not found", err: repository.ErrNotFound, wantStatus: http.StatusNotFound},
		{name: "invalid body", body: `{`, wantStatus: http.StatusBadRequest},
		{name: "internal", err: context.DeadlineExceeded, wantStatus: http.StatusInternalServerError},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakePeriodService{err: test.err}
			router := NewRouter(RouterConfig{
				Auth:   &fakeAuthService{principal: principal},
				Period: service,
			})
			body := test.body
			if body == "" {
				body = `{"start_date":"2026-01-15","end_date":"2026-02-15"}`
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/periods", body))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}
