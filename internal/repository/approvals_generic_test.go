package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestExceptionResolutionApprovalApproveAndReject(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Approval Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Approval Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	originalEvidence := json.RawMessage(`{"original":"keep"}`)
	createException := func(status domain.ExceptionStatus) domain.ExceptionCase {
		t.Helper()
		amount := int64(50_000)
		created, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
			Tenant:      tenant,
			ReasonCode:  "BANK_FEE",
			EntityType:  "bank_statement",
			EntityID:    uuid.New(),
			AmountMinor: &amount,
			Currency:    "IDR",
			Evidence:    originalEvidence,
			Audit:       testAuditInfo(),
		})
		if err != nil {
			t.Fatalf("CreateExceptionIfAbsent() error = %v", err)
		}
		if status != created.Status {
			if _, err := testPool.Exec(ctx, `UPDATE exception_cases SET status = $3 WHERE organization_id = $1 AND id = $2`,
				tenant.OrganizationID(), created.ID, string(status)); err != nil {
				t.Fatalf("update exception status: %v", err)
			}
			created.Status = status
		}
		return created
	}

	approvedException := createException(domain.ExceptionStatusOpen)
	pending, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant:           tenant,
		ID:               approvedException.ID,
		ResolutionType:   domain.ExceptionResolutionRefund,
		ReasonCode:       "BANK_FEE",
		Note:             "refund disetujui",
		Evidence:         json.RawMessage(`{"refund_ref":"RF-1"}`),
		RequiresApproval: true,
		Audit:            testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("SubmitExceptionResolution() error = %v", err)
	}
	decisionAudit := testAuditInfo()
	decided, err := repo.DecideExceptionApproval(ctx, repository.DecideExceptionApprovalParams{
		Tenant:     tenant,
		ApprovalID: pending.Approval.ID,
		Approve:    true,
		Note:       "ok",
		Audit:      decisionAudit,
	})
	if err != nil {
		t.Fatalf("DecideExceptionApproval(approve) error = %v", err)
	}
	if decided.Approval.Status != domain.ApprovalStatusApproved || decided.Exception.Status != domain.ExceptionStatusClosed {
		t.Errorf("decided = %+v", decided)
	}
	if decided.Exception.ResolvedAt == nil || decided.Exception.ClosedAt == nil ||
		decided.Exception.ResolutionType == nil || *decided.Exception.ResolutionType != "refund" ||
		decided.Exception.ResolutionReasonCode == nil || *decided.Exception.ResolutionReasonCode != "BANK_FEE" ||
		decided.Exception.ResolutionNote == nil || *decided.Exception.ResolutionNote != "refund disetujui" {
		t.Errorf("resolved exception = %+v", decided.Exception)
	}
	if decided.Exception.AmountMinor == nil || *decided.Exception.AmountMinor != 50_000 || !json.Valid(decided.Exception.Evidence) {
		t.Errorf("original values changed: %+v", decided.Exception)
	}
	actions, err := repo.ListExceptionActions(ctx, tenant, approvedException.ID)
	if err != nil {
		t.Fatalf("ListExceptionActions() error = %v", err)
	}
	if len(actions) != 3 || actions[2].Action != "resolve" || actions[2].Note != "ok" {
		t.Errorf("actions = %+v", actions)
	}
	if _, err := repo.DecideExceptionApproval(ctx, repository.DecideExceptionApprovalParams{
		Tenant: tenant, ApprovalID: pending.Approval.ID, Approve: true, Audit: decisionAudit,
	}); !errors.Is(err, repository.ErrApprovalDecided) {
		t.Errorf("second decision error = %v, want ErrApprovalDecided", err)
	}
	if _, err := repo.DecideExceptionApproval(ctx, repository.DecideExceptionApprovalParams{
		Tenant: otherTenant, ApprovalID: pending.Approval.ID, Approve: true, Audit: decisionAudit,
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("cross-org decision error = %v, want ErrNotFound", err)
	}

	rejectedException := createException(domain.ExceptionStatusAssigned)
	pendingReject, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant:           tenant,
		ID:               rejectedException.ID,
		ResolutionType:   domain.ExceptionResolutionRefund,
		ReasonCode:       "BANK_FEE",
		Note:             "refund ditolak",
		Evidence:         json.RawMessage(`{"refund_ref":"RF-2"}`),
		RequiresApproval: true,
		Audit:            testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("SubmitExceptionResolution(reject case) error = %v", err)
	}
	rejected, err := repo.DecideExceptionApproval(ctx, repository.DecideExceptionApprovalParams{
		Tenant:     tenant,
		ApprovalID: pendingReject.Approval.ID,
		Approve:    false,
		Note:       "tidak valid",
		Audit:      decisionAudit,
	})
	if err != nil {
		t.Fatalf("DecideExceptionApproval(reject) error = %v", err)
	}
	if rejected.Approval.Status != domain.ApprovalStatusRejected ||
		rejected.Exception.Status != domain.ExceptionStatusAssigned ||
		rejected.Exception.ResolutionType != nil || rejected.Exception.ResolvedAt != nil {
		t.Errorf("rejected = %+v", rejected)
	}
	actions, _ = repo.ListExceptionActions(ctx, tenant, rejectedException.ID)
	if len(actions) != 3 || actions[2].Action != "reject_approval" {
		t.Errorf("rejected actions = %+v", actions)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "exception", rejectedException.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity(rejected) error = %v", err)
	}
	if len(events) != 3 || events[2].Action != "exception.approval_rejected" {
		t.Errorf("rejected audit events = %+v", events)
	}
}

func TestExceptionReopenApprovalPreservesHistory(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Reopen Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	amount := int64(25_000)
	originalEvidence := json.RawMessage(`{"original":"keep"}`)
	createClosed := func() domain.ExceptionCase {
		t.Helper()
		created, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
			Tenant:      tenant,
			ReasonCode:  "BANK_FEE",
			EntityType:  "bank_statement",
			EntityID:    uuid.New(),
			AmountMinor: &amount,
			Currency:    "IDR",
			Evidence:    originalEvidence,
			Audit:       testAuditInfo(),
		})
		if err != nil {
			t.Fatalf("CreateExceptionIfAbsent() error = %v", err)
		}
		resolved, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
			Tenant: tenant, ID: created.ID, ResolutionType: domain.ExceptionResolutionAutoMatched,
			ReasonCode: "BANK_FEE", Note: "selesai", Evidence: json.RawMessage(`{"ref":"1"}`), Audit: testAuditInfo(),
		})
		if err != nil {
			t.Fatalf("SubmitExceptionResolution() error = %v", err)
		}
		return resolved.Exception
	}
	audit := testAuditInfo()
	closed := createClosed()
	reopenRequest, err := repo.RequestExceptionReopen(ctx, repository.RequestExceptionReopenParams{
		Tenant:   tenant,
		ID:       closed.ID,
		Reason:   "bukti baru dari provider",
		Evidence: json.RawMessage(`{"provider_ref":"P-1"}`),
		Audit:    audit,
	})
	if err != nil {
		t.Fatalf("RequestExceptionReopen() error = %v", err)
	}
	if reopenRequest.Exception.Status != domain.ExceptionStatusClosed || reopenRequest.Approval.Status != domain.ApprovalStatusPending ||
		reopenRequest.Approval.EntityType != domain.ApprovalEntityException {
		t.Errorf("reopen request = %+v", reopenRequest)
	}
	if _, err := repo.RequestExceptionReopen(ctx, repository.RequestExceptionReopenParams{
		Tenant: tenant, ID: closed.ID, Reason: "duplicate", Audit: audit,
	}); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("duplicate reopen request error = %v, want ErrConflict", err)
	}
	actionsBefore, _ := repo.ListExceptionActions(ctx, tenant, closed.ID)
	if len(actionsBefore) != 3 || actionsBefore[2].Action != "reopen_request" {
		t.Errorf("actions before decision = %+v", actionsBefore)
	}
	reopened, err := repo.DecideExceptionApproval(ctx, repository.DecideExceptionApprovalParams{
		Tenant:     tenant,
		ApprovalID: reopenRequest.Approval.ID,
		Approve:    true,
		Note:       "disetujui",
		Audit:      audit,
	})
	if err != nil {
		t.Fatalf("DecideExceptionApproval(reopen approve) error = %v", err)
	}
	if reopened.Approval.Status != domain.ApprovalStatusApproved ||
		reopened.Exception.Status != domain.ExceptionStatusReopened ||
		reopened.Exception.ResolvedAt != nil || reopened.Exception.ClosedAt != nil ||
		reopened.Exception.ResolutionType != nil {
		t.Errorf("reopened exception = %+v", reopened)
	}
	if reopened.Exception.AmountMinor == nil || *reopened.Exception.AmountMinor != 25_000 || !json.Valid(reopened.Exception.Evidence) {
		t.Errorf("original values changed: %+v", reopened.Exception)
	}
	actions, err := repo.ListExceptionActions(ctx, tenant, closed.ID)
	if err != nil {
		t.Fatalf("ListExceptionActions() error = %v", err)
	}
	if len(actions) != 4 || actions[2].Action != "reopen_request" || actions[3].Action != "reopen" {
		t.Errorf("actions = %+v", actions)
	}
	var reopenBefore map[string]any
	if err := json.Unmarshal(actions[3].Before, &reopenBefore); err != nil {
		t.Fatalf("unmarshal reopen before: %v", err)
	}
	if reopenBefore["resolution_type"] != "auto_matched" || reopenBefore["status"] != "closed" {
		t.Errorf("reopen before = %v", reopenBefore)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "exception", closed.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	actionsSeen := make(map[string]int)
	for _, event := range events {
		actionsSeen[event.Action]++
	}
	if actionsSeen["exception.create"] != 1 || actionsSeen["exception.resolve"] != 1 ||
		actionsSeen["exception.reopen_request"] != 1 || actionsSeen["exception.reopen"] != 1 {
		t.Errorf("audit actions = %v", actionsSeen)
	}

	rejectClosed := createClosed()
	rejectRequest, err := repo.RequestExceptionReopen(ctx, repository.RequestExceptionReopenParams{
		Tenant: tenant, ID: rejectClosed.ID, Reason: "reopen ditolak", Audit: audit,
	})
	if err != nil {
		t.Fatalf("RequestExceptionReopen(reject case) error = %v", err)
	}
	rejected, err := repo.DecideExceptionApproval(ctx, repository.DecideExceptionApprovalParams{
		Tenant: tenant, ApprovalID: rejectRequest.Approval.ID, Approve: false, Note: "tidak cukup bukti", Audit: audit,
	})
	if err != nil {
		t.Fatalf("DecideExceptionApproval(reopen reject) error = %v", err)
	}
	if rejected.Approval.Status != domain.ApprovalStatusRejected ||
		rejected.Exception.Status != domain.ExceptionStatusClosed || rejected.Exception.ResolutionType == nil {
		t.Errorf("rejected reopen = %+v", rejected)
	}
	actions, _ = repo.ListExceptionActions(ctx, tenant, rejectClosed.ID)
	if len(actions) != 4 || actions[3].Action != "reopen_rejected" {
		t.Errorf("rejected reopen actions = %+v", actions)
	}
	open := createClosed()
	if _, err := repo.RequestExceptionReopen(ctx, repository.RequestExceptionReopenParams{
		Tenant: tenant, ID: open.ID, Reason: "", Audit: audit,
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("empty reopen reason error = %v, want ErrInvalidReference", err)
	}
	// Exception yang belum resolved tidak boleh request reopen.
	active, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant: tenant, ReasonCode: "BANK_FEE", EntityType: "bank_statement",
		EntityID: uuid.New(), Currency: "IDR", Audit: audit,
	})
	if err != nil {
		t.Fatalf("CreateExceptionIfAbsent(active) error = %v", err)
	}
	if _, err := repo.RequestExceptionReopen(ctx, repository.RequestExceptionReopenParams{
		Tenant: tenant, ID: active.ID, Reason: "aktif", Audit: audit,
	}); !errors.Is(err, repository.ErrExceptionReopenNotAllowed) {
		t.Errorf("request reopen active error = %v, want ErrExceptionReopenNotAllowed", err)
	}
}

func TestPeriodReopenApproval(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Period Reopen Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	created, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod() error = %v", err)
	}
	if _, err := repo.RequestPeriodReopen(ctx, repository.RequestPeriodReopenParams{
		Tenant: tenant, ID: created.ID, Reason: "periode belum closed", Audit: testAuditInfo(),
	}); !errors.Is(err, repository.ErrPeriodReopenNotAllowed) {
		t.Errorf("request reopen open period error = %v, want ErrPeriodReopenNotAllowed", err)
	}
	closedBy := uuid.New()
	closedAt := time.Date(2026, 2, 1, 3, 0, 0, 0, time.UTC)
	if _, err := testPool.Exec(ctx,
		`UPDATE periods SET status = 'closed', closed_at = $3, closed_by = $4 WHERE organization_id = $1 AND id = $2`,
		tenant.OrganizationID(), created.ID, closedAt, closedBy); err != nil {
		t.Fatalf("close period fixture: %v", err)
	}
	audit := testAuditInfo()
	request, err := repo.RequestPeriodReopen(ctx, repository.RequestPeriodReopenParams{
		Tenant: tenant, ID: created.ID, Reason: "data provider terlambat", Audit: audit,
	})
	if err != nil {
		t.Fatalf("RequestPeriodReopen() error = %v", err)
	}
	if request.Period.Status != domain.PeriodStatusPendingReopen || request.Period.Version != 2 ||
		request.Approval.Status != domain.ApprovalStatusPending ||
		request.Approval.EntityType != domain.ApprovalEntityPeriodReopen ||
		request.Approval.EntityID != created.ID {
		t.Errorf("request = %+v", request)
	}
	if _, err := repo.RequestPeriodReopen(ctx, repository.RequestPeriodReopenParams{
		Tenant: tenant, ID: created.ID, Reason: "duplicate", Audit: audit,
	}); !errors.Is(err, repository.ErrPeriodReopenNotAllowed) {
		t.Errorf("duplicate request reopen error = %v, want ErrPeriodReopenNotAllowed", err)
	}
	approved, err := repo.DecidePeriodReopenApproval(ctx, repository.DecidePeriodReopenApprovalParams{
		Tenant: tenant, ApprovalID: request.Approval.ID, Approve: true, Note: "ok", Audit: audit,
	})
	if err != nil {
		t.Fatalf("DecidePeriodReopenApproval(approve) error = %v", err)
	}
	if approved.Approval.Status != domain.ApprovalStatusApproved ||
		approved.Period.Status != domain.PeriodStatusOpen ||
		approved.Period.ReopenedAt == nil || approved.Period.ReopenedBy == nil ||
		approved.Period.ClosedAt != nil || approved.Period.ClosedBy != nil ||
		approved.Period.Version != 3 {
		t.Errorf("approved = %+v", approved)
	}
	if _, err := repo.DecidePeriodReopenApproval(ctx, repository.DecidePeriodReopenApprovalParams{
		Tenant: tenant, ApprovalID: request.Approval.ID, Approve: true, Audit: audit,
	}); !errors.Is(err, repository.ErrApprovalDecided) {
		t.Errorf("second period decision error = %v, want ErrApprovalDecided", err)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "period", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity(period) error = %v", err)
	}
	if len(events) != 3 || events[1].Action != "period.reopen_request" || events[2].Action != "period.reopen_approved" {
		t.Errorf("period audit events = %+v", events)
	}

	second, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(second) error = %v", err)
	}
	if _, err := testPool.Exec(ctx,
		`UPDATE periods SET status = 'closed', closed_at = $3, closed_by = $4 WHERE organization_id = $1 AND id = $2`,
		tenant.OrganizationID(), second.ID, closedAt, closedBy); err != nil {
		t.Fatalf("close second period fixture: %v", err)
	}
	rejectRequest, err := repo.RequestPeriodReopen(ctx, repository.RequestPeriodReopenParams{
		Tenant: tenant, ID: second.ID, Reason: "reopen ditolak", Audit: audit,
	})
	if err != nil {
		t.Fatalf("RequestPeriodReopen(second) error = %v", err)
	}
	rejected, err := repo.DecidePeriodReopenApproval(ctx, repository.DecidePeriodReopenApprovalParams{
		Tenant: tenant, ApprovalID: rejectRequest.Approval.ID, Approve: false, Note: "tidak material", Audit: audit,
	})
	if err != nil {
		t.Fatalf("DecidePeriodReopenApproval(reject) error = %v", err)
	}
	if rejected.Approval.Status != domain.ApprovalStatusRejected ||
		rejected.Period.Status != domain.PeriodStatusClosed ||
		rejected.Period.ClosedAt == nil || !rejected.Period.ClosedAt.Equal(closedAt) ||
		rejected.Period.ClosedBy == nil || *rejected.Period.ClosedBy != closedBy ||
		rejected.Period.ReopenedAt != nil || rejected.Period.Version != 3 {
		t.Errorf("rejected = %+v", rejected)
	}
	rejectedPeriodEvents, err := repo.ListAuditEventsByEntity(ctx, tenant, "period", second.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity(rejected period) error = %v", err)
	}
	if len(rejectedPeriodEvents) != 3 ||
		rejectedPeriodEvents[1].Action != "period.reopen_request" ||
		rejectedPeriodEvents[2].Action != "period.reopen_rejected" {
		t.Errorf("rejected period events = %+v", rejectedPeriodEvents)
	}
	rejectedApprovalEvents, err := repo.ListAuditEventsByEntity(ctx, tenant, "approval", rejectRequest.Approval.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity(rejected approval) error = %v", err)
	}
	if len(rejectedApprovalEvents) != 2 ||
		rejectedApprovalEvents[0].Action != "approval.create" ||
		rejectedApprovalEvents[1].Action != "approval.decide" {
		t.Errorf("rejected approval events = %+v", rejectedApprovalEvents)
	}
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Reopen Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	if _, err := repo.DecidePeriodReopenApproval(ctx, repository.DecidePeriodReopenApprovalParams{
		Tenant: otherTenant, ApprovalID: request.Approval.ID, Approve: true, Audit: audit,
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("cross-org decide error = %v, want ErrNotFound", err)
	}
}

func TestListApprovalsFilters(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Approval List Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	createPending := func(amount int64) domain.ExceptionCase {
		t.Helper()
		created, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
			Tenant: tenant, ReasonCode: "BANK_FEE", EntityType: "bank_statement",
			EntityID: uuid.New(), AmountMinor: &amount, Currency: "IDR", Audit: testAuditInfo(),
		})
		if err != nil {
			t.Fatalf("CreateExceptionIfAbsent() error = %v", err)
		}
		if _, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
			Tenant: tenant, ID: created.ID, ResolutionType: domain.ExceptionResolutionRefund,
			ReasonCode: "BANK_FEE", Note: "review", Evidence: json.RawMessage(`{"ref":"1"}`),
			RequiresApproval: true, Audit: testAuditInfo(),
		}); err != nil {
			t.Fatalf("SubmitExceptionResolution() error = %v", err)
		}
		return created
	}
	createPending(10_000)
	createPending(20_000)
	entityType := domain.ApprovalEntityException
	status := domain.ApprovalStatusPending
	items, err := repo.ListApprovals(ctx, repository.ListApprovalsParams{
		Tenant: tenant, EntityType: &entityType, Status: &status, Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListApprovals() error = %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("approvals = %d, want 2", len(items))
	}
	approvedStatus := domain.ApprovalStatusApproved
	empty, err := repo.ListApprovals(ctx, repository.ListApprovalsParams{
		Tenant: tenant, Status: &approvedStatus, Limit: 10,
	})
	if err != nil || len(empty) != 0 {
		t.Errorf("approved approvals = %+v, err=%v", empty, err)
	}
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Approval List", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	empty, err = repo.ListApprovals(ctx, repository.ListApprovalsParams{Tenant: otherTenant, Limit: 10})
	if err != nil || len(empty) != 0 {
		t.Errorf("cross-org approvals = %+v, err=%v", empty, err)
	}
}
