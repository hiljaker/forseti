package approval

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	Store

	approval        domain.Approval
	approvalErr     error
	listParams      repository.ListApprovalsParams
	listItems       []domain.Approval
	listErr         error
	manualResult    repository.DecideManualMatchApprovalResult
	manualErr       error
	manualCalled    bool
	exceptionResult repository.DecideExceptionApprovalResult
	exceptionErr    error
	exceptionCalled bool
	periodResult    repository.DecidePeriodReopenApprovalResult
	periodErr       error
	periodCalled    bool
}

func (f *fakeStore) GetApproval(context.Context, repository.Tenant, uuid.UUID) (domain.Approval, error) {
	return f.approval, f.approvalErr
}

func (f *fakeStore) ListApprovals(_ context.Context, params repository.ListApprovalsParams) ([]domain.Approval, error) {
	f.listParams = params
	return f.listItems, f.listErr
}

func (f *fakeStore) DecideManualMatchApproval(context.Context, repository.DecideManualMatchApprovalParams) (repository.DecideManualMatchApprovalResult, error) {
	f.manualCalled = true
	return f.manualResult, f.manualErr
}

func (f *fakeStore) DecideExceptionApproval(context.Context, repository.DecideExceptionApprovalParams) (repository.DecideExceptionApprovalResult, error) {
	f.exceptionCalled = true
	return f.exceptionResult, f.exceptionErr
}

func (f *fakeStore) DecidePeriodReopenApproval(context.Context, repository.DecidePeriodReopenApprovalParams) (repository.DecidePeriodReopenApprovalResult, error) {
	f.periodCalled = true
	return f.periodResult, f.periodErr
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func TestListApprovalsValidationAndFilter(t *testing.T) {
	store := &fakeStore{listItems: []domain.Approval{{ID: uuid.New()}}}
	service := NewService(store)
	tenant := testTenant(t)

	_, err := service.List(context.Background(), tenant, Filter{EntityType: "bad", Status: "bad", Limit: 500})
	var validation *ValidationError
	if !errors.As(err, &validation) || len(validation.Fields) != 3 {
		t.Fatalf("List() error = %v, want 3 validation fields", err)
	}
	items, err := service.List(context.Background(), tenant, Filter{EntityType: "MANUAL_MATCH", Status: "PENDING"})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 1 {
		t.Errorf("items = %+v", items)
	}
	if store.listParams.EntityType == nil || *store.listParams.EntityType != domain.ApprovalEntityManualMatch ||
		store.listParams.Status == nil || *store.listParams.Status != domain.ApprovalStatusPending {
		t.Errorf("list params = %+v", store.listParams)
	}
	if store.listParams.Limit != 50 {
		t.Errorf("default limit = %d, want 50", store.listParams.Limit)
	}
}

func TestDecideDispatchesByEntityType(t *testing.T) {
	ctx := context.Background()
	tenant := testTenant(t)
	approvalID := uuid.New()
	allocation := domain.Allocation{ID: uuid.New()}
	exception := domain.ExceptionCase{ID: uuid.New()}
	period := domain.Period{ID: uuid.New()}
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser}
	tests := []struct {
		name        string
		entityType  domain.ApprovalEntityType
		wantManual  bool
		wantExcept  bool
		wantPeriod  bool
		checkResult func(t *testing.T, result DecisionResult)
	}{
		{
			name:       "manual match",
			entityType: domain.ApprovalEntityManualMatch,
			wantManual: true,
			checkResult: func(t *testing.T, result DecisionResult) {
				if result.Allocation == nil || result.Allocation.ID != allocation.ID {
					t.Errorf("result = %+v", result)
				}
			},
		},
		{
			name:       "exception",
			entityType: domain.ApprovalEntityException,
			wantExcept: true,
			checkResult: func(t *testing.T, result DecisionResult) {
				if result.Exception == nil || result.Exception.ID != exception.ID {
					t.Errorf("result = %+v", result)
				}
			},
		},
		{
			name:       "period reopen",
			entityType: domain.ApprovalEntityPeriodReopen,
			wantPeriod: true,
			checkResult: func(t *testing.T, result DecisionResult) {
				if result.Period == nil || result.Period.ID != period.ID {
					t.Errorf("result = %+v", result)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			store := &fakeStore{
				approval:        domain.Approval{ID: approvalID, EntityType: test.entityType, Status: domain.ApprovalStatusPending},
				manualResult:    repository.DecideManualMatchApprovalResult{Approval: domain.Approval{ID: approvalID}, Allocation: allocation},
				exceptionResult: repository.DecideExceptionApprovalResult{Approval: domain.Approval{ID: approvalID}, Exception: exception},
				periodResult:    repository.DecidePeriodReopenApprovalResult{Approval: domain.Approval{ID: approvalID}, Period: period},
			}
			service := NewService(store)
			result, err := service.Decide(ctx, tenant, audit, DecisionInput{ApprovalID: approvalID, Approve: true, Note: "  ok  "})
			if err != nil {
				t.Fatalf("Decide() error = %v", err)
			}
			if store.manualCalled != test.wantManual || store.exceptionCalled != test.wantExcept || store.periodCalled != test.wantPeriod {
				t.Errorf("called manual=%v exception=%v period=%v", store.manualCalled, store.exceptionCalled, store.periodCalled)
			}
			test.checkResult(t, result)
		})
	}
}

func TestDecideValidationAndNotFound(t *testing.T) {
	ctx := context.Background()
	tenant := testTenant(t)
	service := NewService(&fakeStore{approvalErr: repository.ErrNotFound})
	_, err := service.Decide(ctx, tenant, repository.AuditInfo{}, DecisionInput{ApprovalID: uuid.Nil})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("Decide() error = %v, want ValidationError", err)
	}
	_, err = service.Decide(ctx, tenant, repository.AuditInfo{}, DecisionInput{ApprovalID: uuid.New(), Note: string(make([]byte, 1001))})
	if !errors.As(err, &validation) {
		t.Fatalf("Decide(long note) error = %v, want ValidationError", err)
	}
	_, err = service.Decide(ctx, tenant, repository.AuditInfo{}, DecisionInput{ApprovalID: uuid.New()})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Decide(missing) error = %v, want ErrNotFound", err)
	}
}
