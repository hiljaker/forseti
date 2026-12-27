package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeCandidateService struct {
	candidates []domain.CandidateMatch
	result     repository.CreateAllocationResult
	candidate  domain.CandidateMatch
	err        error
	called     bool
}

func (f *fakeCandidateService) List(_ context.Context, _ repository.Tenant, _ repository.ListCandidatesParams) ([]domain.CandidateMatch, error) {
	return f.candidates, f.err
}

func (f *fakeCandidateService) Get(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.CandidateMatch, error) {
	return f.candidate, f.err
}

func (f *fakeCandidateService) Accept(_ context.Context, _ repository.Tenant, _ matching.AuditInfo, _ uuid.UUID) (repository.CreateAllocationResult, error) {
	f.called = true
	return f.result, f.err
}

func (f *fakeCandidateService) Reject(_ context.Context, _ repository.Tenant, _ matching.AuditInfo, _ uuid.UUID) (domain.CandidateMatch, error) {
	f.called = true
	return f.candidate, f.err
}

func TestCandidateListPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeCandidateService{candidates: []domain.CandidateMatch{{ID: uuid.New(), Status: domain.CandidateStatusOpen}}}
	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "analyst can read", role: domain.RoleAnalyst, wantStatus: http.StatusOK},
		{name: "supervisor can read", role: domain.RoleSupervisor, wantStatus: http.StatusOK},
		{name: "admin can read", role: domain.RoleAdmin, wantStatus: http.StatusOK},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:       &fakeAuthService{principal: principalWithRoles(test.role)},
				Candidates: service,
			})
			request := authenticatedRequest(http.MethodGet, "/v1/candidates?status=open", "")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestCandidateAcceptPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeCandidateService{result: repository.CreateAllocationResult{
		Allocation: domain.Allocation{ID: uuid.New(), Status: domain.AllocationStatusActive},
	}}
	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "analyst can accept", role: domain.RoleAnalyst, wantStatus: http.StatusCreated},
		{name: "supervisor can accept", role: domain.RoleSupervisor, wantStatus: http.StatusCreated},
		{name: "admin cannot accept", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:       &fakeAuthService{principal: principalWithRoles(test.role)},
				Candidates: service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/candidates/"+uuid.NewString()+"/accept", "")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestCandidateAcceptPendingApproval(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeCandidateService{result: repository.CreateAllocationResult{
		Allocation: domain.Allocation{ID: uuid.New(), Status: domain.AllocationStatusPendingApproval},
		Approval:   &domain.Approval{ID: uuid.New()},
	}}
	router := NewRouter(RouterConfig{
		Auth:       &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Candidates: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/candidates/"+uuid.NewString()+"/accept", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", response.Code, response.Body.String())
	}
}

func TestCandidateNotOpenConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeCandidateService{err: repository.ErrCandidateNotOpen}
	router := NewRouter(RouterConfig{
		Auth:       &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Candidates: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/candidates/"+uuid.NewString()+"/accept", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", response.Code, response.Body.String())
	}
}
