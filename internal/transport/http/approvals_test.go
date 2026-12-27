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

	"github.com/hiljaker/forsetti/internal/approval"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeApprovalService struct {
	approval     domain.Approval
	listItems    []domain.Approval
	decision     approval.DecisionResult
	err          error
	lastFilter   approval.Filter
	lastDecision approval.DecisionInput
	lastAudit    repository.AuditInfo
	lastTenant   repository.Tenant
	lastID       uuid.UUID
	listCalled   bool
	decideCalled bool
}

func (f *fakeApprovalService) List(_ context.Context, tenant repository.Tenant, filter approval.Filter) ([]domain.Approval, error) {
	f.lastTenant = tenant
	f.lastFilter = filter
	f.listCalled = true
	return f.listItems, f.err
}

func (f *fakeApprovalService) Get(_ context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Approval, error) {
	f.lastTenant = tenant
	f.lastID = id
	return f.approval, f.err
}

func (f *fakeApprovalService) Decide(_ context.Context, tenant repository.Tenant, audit repository.AuditInfo, input approval.DecisionInput) (approval.DecisionResult, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastDecision = input
	f.decideCalled = true
	return f.decision, f.err
}

func TestApprovalListAndPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	approvalID := uuid.New()
	service := &fakeApprovalService{
		approval: domain.Approval{ID: approvalID, EntityType: domain.ApprovalEntityException, EntityID: uuid.New(), Status: domain.ApprovalStatusPending},
		listItems: []domain.Approval{{
			ID: approvalID, EntityType: domain.ApprovalEntityException, EntityID: uuid.New(),
			Status: domain.ApprovalStatusPending, RequestedByType: domain.AuditActorUser,
		}},
	}
	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "supervisor", role: domain.RoleSupervisor, wantStatus: http.StatusOK},
		{name: "analyst forbidden", role: domain.RoleAnalyst, wantStatus: http.StatusForbidden},
		{name: "admin forbidden", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:      &fakeAuthService{principal: principalWithRoles(test.role)},
				Approvals: service,
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/approvals?entity_type=exception&status=pending&limit=10", ""))
			if response.Code != test.wantStatus {
				t.Fatalf("list status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			getResponse := httptest.NewRecorder()
			router.ServeHTTP(getResponse, authenticatedRequest(http.MethodGet, "/v1/approvals/"+approvalID.String(), ""))
			if getResponse.Code != test.wantStatus {
				t.Fatalf("get status = %d, want %d; body=%s", getResponse.Code, test.wantStatus, getResponse.Body.String())
			}
		})
	}
	if service.lastFilter.EntityType != "exception" || service.lastFilter.Status != "pending" || service.lastFilter.Limit != 10 {
		t.Errorf("filter = %+v", service.lastFilter)
	}
}

func TestGenericApprovalDecision(t *testing.T) {
	gin.SetMode(gin.TestMode)
	approvalID := uuid.New()
	exceptionID := uuid.New()
	periodID := uuid.New()
	now := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	service := &fakeApprovalService{decision: approval.DecisionResult{
		Approval:  domain.Approval{ID: approvalID, EntityType: domain.ApprovalEntityException, EntityID: exceptionID, Status: domain.ApprovalStatusApproved},
		Exception: &domain.ExceptionCase{ID: exceptionID, Status: domain.ExceptionStatusClosed, OpenedAt: now},
		Period:    &domain.Period{ID: periodID, StartDate: now, EndDate: now, Timezone: "GMT+7", Status: domain.PeriodStatusOpen, Version: 2},
	}}
	principal := principalWithRoles(domain.RoleSupervisor)
	router := NewRouter(RouterConfig{
		Auth:      &fakeAuthService{principal: principal},
		Approvals: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/approvals/"+approvalID.String()+"/approve", `{"note":"ok"}`))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if !service.decideCalled || !service.lastDecision.Approve || service.lastDecision.Note != "ok" {
		t.Errorf("decision input = %+v", service.lastDecision)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser || service.lastAudit.ActorID == nil || *service.lastAudit.ActorID != principal.User.ID {
		t.Errorf("audit = %+v", service.lastAudit)
	}
	var body approvalDecisionResultResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Approval.Status != "approved" || body.Exception == nil || body.Exception.ID != exceptionID ||
		body.Period == nil || body.Period.ID != periodID {
		t.Errorf("body = %+v", body)
	}
}

func TestGenericApprovalDecisionErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name       string
		role       domain.RoleName
		err        error
		body       string
		wantStatus int
	}{
		{name: "analyst forbidden", role: domain.RoleAnalyst, wantStatus: http.StatusForbidden},
		{name: "validation", role: domain.RoleSupervisor, err: &approval.ValidationError{Fields: []approval.FieldError{{Field: "note", Message: "too long"}}}, wantStatus: http.StatusBadRequest},
		{name: "not found", role: domain.RoleSupervisor, err: repository.ErrNotFound, wantStatus: http.StatusNotFound},
		{name: "already decided", role: domain.RoleSupervisor, err: repository.ErrApprovalDecided, wantStatus: http.StatusConflict},
		{name: "over allocation", role: domain.RoleSupervisor, err: repository.ErrOverAllocation, wantStatus: http.StatusConflict},
		{name: "invalid body", role: domain.RoleSupervisor, body: `{`, wantStatus: http.StatusBadRequest},
		{name: "internal", role: domain.RoleSupervisor, err: context.DeadlineExceeded, wantStatus: http.StatusInternalServerError},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeApprovalService{err: test.err}
			router := NewRouter(RouterConfig{
				Auth:      &fakeAuthService{principal: principalWithRoles(test.role)},
				Approvals: service,
			})
			body := test.body
			if body == "" {
				body = `{"note":"ok"}`
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/approvals/"+uuid.NewString()+"/reject", body))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}
