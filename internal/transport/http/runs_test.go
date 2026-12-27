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
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeRunService struct {
	run         domain.ReconciliationRun
	rerunRun    domain.ReconciliationRun
	summary     domain.RunSummary
	err         error
	input       matching.CreateRunInput
	lastRerun   uuid.UUID
	called      bool
	rerunCalled bool
}

func (f *fakeRunService) CreateRun(_ context.Context, _ repository.Tenant, _ matching.AuditInfo, input matching.CreateRunInput) (domain.ReconciliationRun, error) {
	f.input = input
	f.called = true
	return f.run, f.err
}

func (f *fakeRunService) Rerun(_ context.Context, _ repository.Tenant, _ matching.AuditInfo, sourceRunID uuid.UUID) (domain.ReconciliationRun, error) {
	f.lastRerun = sourceRunID
	f.rerunCalled = true
	if f.rerunRun.ID == uuid.Nil {
		return f.run, f.err
	}
	return f.rerunRun, f.err
}

func (f *fakeRunService) List(_ context.Context, _ repository.Tenant, _ *uuid.UUID, _ string, _ int) ([]domain.ReconciliationRun, error) {
	return []domain.ReconciliationRun{f.run}, f.err
}

func (f *fakeRunService) Get(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.ReconciliationRun, error) {
	return f.run, f.err
}

func (f *fakeRunService) Summary(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.RunSummary, error) {
	return f.summary, f.err
}

func TestRunPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeRunService{run: domain.ReconciliationRun{ID: uuid.New(), Status: domain.ReconciliationRunStatusQueued}}
	body := `{"provider_account_id":"` + uuid.NewString() + `","from":"2026-12-01","to":"2026-12-07"}`

	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "analyst can create", role: domain.RoleAnalyst, wantStatus: http.StatusAccepted},
		{name: "supervisor can create", role: domain.RoleSupervisor, wantStatus: http.StatusAccepted},
		{name: "admin cannot create", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth: &fakeAuthService{principal: principalWithRoles(test.role)},
				Runs: service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/reconciliation-runs", body)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestRerunEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sourceID := uuid.New()
	newRunID := uuid.New()
	service := &fakeRunService{rerunRun: domain.ReconciliationRun{
		ID: newRunID, Status: domain.ReconciliationRunStatusQueued, RunNumber: 2,
	}}
	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "analyst can rerun", role: domain.RoleAnalyst, wantStatus: http.StatusAccepted},
		{name: "supervisor can rerun", role: domain.RoleSupervisor, wantStatus: http.StatusAccepted},
		{name: "admin cannot rerun", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth: &fakeAuthService{principal: principalWithRoles(test.role)},
				Runs: service,
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/reconciliation-runs/"+sourceID.String()+"/rerun", ""))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
	if !service.rerunCalled || service.lastRerun != sourceID {
		t.Errorf("rerun call source = %s, want %s", service.lastRerun, sourceID)
	}
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Runs: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/reconciliation-runs/"+sourceID.String()+"/rerun", ""))
	if response.Code != http.StatusAccepted {
		t.Fatalf("rerun status = %d, want 202; body=%s", response.Code, response.Body.String())
	}
	var body reconciliationRerunResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.RunID != newRunID || body.RunNumber != 2 || body.PreviousRunID != sourceID || body.Status != "queued" {
		t.Errorf("body = %+v", body)
	}
}

func TestCreateRunNoActiveRules(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeRunService{err: matching.ErrNoActiveRules}
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Runs: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/reconciliation-runs", `{
		"provider_account_id":"`+uuid.NewString()+`",
		"from":"2026-12-01",
		"to":"2026-12-07"
	}`)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", response.Code, response.Body.String())
	}
}

func TestCreateRunMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeRunService{run: domain.ReconciliationRun{ID: uuid.New(), Status: domain.ReconciliationRunStatusQueued}}
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Runs: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/reconciliation-runs", `{
		"provider_account_id":"`+providerID.String()+`",
		"from":"2026-12-01",
		"to":"2026-12-07"
	}`)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d; body=%s", response.Code, response.Body.String())
	}
	if !service.called || service.input.ProviderAccountID != providerID {
		t.Errorf("input = %+v", service.input)
	}
	if service.input.Layer != "" {
		t.Errorf("layer = %q, want empty (service default)", service.input.Layer)
	}
}

func TestCreateRunInvalidDate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeRunService{}
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Runs: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/reconciliation-runs", `{
		"provider_account_id":"`+uuid.NewString()+`",
		"from":"12-01-2026",
		"to":"2026-12-07"
	}`)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", response.Code, response.Body.String())
	}
	if service.called {
		t.Error("service called for invalid date")
	}
}

func TestRunNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeRunService{err: repository.ErrNotFound}
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principalWithRoles(domain.RoleSupervisor)},
		Runs: service,
	})
	request := authenticatedRequest(http.MethodGet, "/v1/reconciliation-runs/"+uuid.NewString(), "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", response.Code, response.Body.String())
	}
}
