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

type fakeManualMatchService struct {
	result     repository.CreateAllocationResult
	decision   repository.DecideManualMatchApprovalResult
	approval   domain.Approval
	err        error
	lastInput  matching.CreateManualMatchInput
	lastDecide matching.DecideApprovalInput
	called     bool
}

func (f *fakeManualMatchService) CreateManualMatch(_ context.Context, _ repository.Tenant, _ matching.AuditInfo, input matching.CreateManualMatchInput) (repository.CreateAllocationResult, error) {
	f.lastInput = input
	f.called = true
	return f.result, f.err
}

func (f *fakeManualMatchService) DecideApproval(_ context.Context, _ repository.Tenant, _ matching.AuditInfo, input matching.DecideApprovalInput) (repository.DecideManualMatchApprovalResult, error) {
	f.lastDecide = input
	f.called = true
	return f.decision, f.err
}

func (f *fakeManualMatchService) GetApproval(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.Approval, error) {
	return f.approval, f.err
}

func TestManualMatchPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	allocationID := uuid.New()
	service := &fakeManualMatchService{result: repository.CreateAllocationResult{
		Allocation: domain.Allocation{ID: allocationID, Status: domain.AllocationStatusActive},
	}}
	body := `{"expected_payment_id":"` + uuid.NewString() + `","provider_transaction_id":"` + uuid.NewString() + `","amount_minor":1000,"reason":"cocok"}`

	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "analyst can create", role: domain.RoleAnalyst, wantStatus: http.StatusCreated},
		{name: "supervisor can create", role: domain.RoleSupervisor, wantStatus: http.StatusCreated},
		{name: "admin cannot create", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:        &fakeAuthService{principal: principalWithRoles(test.role)},
				ManualMatch: service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/matches/manual", body)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestManualMatchAboveThresholdReturnsApproval(t *testing.T) {
	gin.SetMode(gin.TestMode)
	approvalID := uuid.New()
	service := &fakeManualMatchService{result: repository.CreateAllocationResult{
		Allocation: domain.Allocation{ID: uuid.New(), Status: domain.AllocationStatusPendingApproval},
		Approval:   &domain.Approval{ID: approvalID, Status: domain.ApprovalStatusPending},
	}}
	router := NewRouter(RouterConfig{
		Auth:        &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		ManualMatch: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/matches/manual", `{
		"expected_payment_id":"`+uuid.NewString()+`",
		"provider_transaction_id":"`+uuid.NewString()+`",
		"amount_minor":1000,
		"reason":"cocok"
	}`)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", response.Code, response.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload["approval_id"] != approvalID.String() {
		t.Errorf("approval_id = %v, want %s", payload["approval_id"], approvalID)
	}
}

func TestApprovalDecisionPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeManualMatchService{decision: repository.DecideManualMatchApprovalResult{
		Approval:   domain.Approval{ID: uuid.New(), Status: domain.ApprovalStatusApproved},
		Allocation: domain.Allocation{ID: uuid.New(), Status: domain.AllocationStatusActive},
	}}

	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "supervisor can approve", role: domain.RoleSupervisor, wantStatus: http.StatusOK},
		{name: "analyst cannot approve", role: domain.RoleAnalyst, wantStatus: http.StatusForbidden},
		{name: "admin cannot approve", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:        &fakeAuthService{principal: principalWithRoles(test.role)},
				ManualMatch: service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/approvals/"+uuid.NewString()+"/approve", `{"note":"ok"}`)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestApprovalAlreadyDecidedConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeManualMatchService{err: repository.ErrApprovalDecided}
	router := NewRouter(RouterConfig{
		Auth:        &fakeAuthService{principal: principalWithRoles(domain.RoleSupervisor)},
		ManualMatch: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/approvals/"+uuid.NewString()+"/reject", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", response.Code, response.Body.String())
	}
}
