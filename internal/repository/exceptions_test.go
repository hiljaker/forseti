package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestCreateExceptionUsesCatalogAndAudit(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Exception Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	entityID := uuid.New()
	amount := int64(1_000_000)
	created, wasCreated, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant:      tenant,
		ReasonCode:  "MISSING_PROVIDER_RECORD",
		EntityType:  "expected_payment",
		EntityID:    entityID,
		AmountMinor: &amount,
		Currency:    "IDR",
		Evidence:    json.RawMessage(`{"ref":"ORD-1"}`),
		Severity:    domain.ExceptionSeverityPolicy{CriticalAmountMinor: 10_000_000, HighAmountMinor: 1_000_000},
		Audit:       testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExceptionIfAbsent() error = %v", err)
	}
	if !wasCreated || created.Status != domain.ExceptionStatusOpen {
		t.Fatalf("created = %+v wasCreated=%v", created, wasCreated)
	}
	if created.Layer != domain.ExceptionLayerPayment || created.Type != "missing_provider_record" || created.ReasonCode != "MISSING_PROVIDER_RECORD" {
		t.Errorf("catalog fields = %+v", created)
	}
	if created.Severity != domain.ExceptionSeverityHigh || created.DueAt == nil {
		t.Errorf("severity/due = %s/%v", created.Severity, created.DueAt)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "exception", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 1 || events[0].Action != "exception.create" {
		t.Errorf("audit events = %+v", events)
	}
	var actions int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM exception_actions WHERE organization_id = $1 AND exception_id = $2 AND action = 'create'`, tenant.OrganizationID(), created.ID).Scan(&actions); err != nil {
		t.Fatalf("query actions: %v", err)
	}
	if actions != 1 {
		t.Errorf("create actions = %d, want 1", actions)
	}

	duplicate, wasCreated, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant:      tenant,
		ReasonCode:  "MISSING_PROVIDER_RECORD",
		EntityType:  "expected_payment",
		EntityID:    entityID,
		AmountMinor: &amount,
		Currency:    "IDR",
		Audit:       testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExceptionIfAbsent(duplicate) error = %v", err)
	}
	if wasCreated || duplicate.ID != created.ID {
		t.Errorf("duplicate = %+v wasCreated=%v, want existing %s", duplicate, wasCreated, created.ID)
	}
}

func TestCreateExceptionPendingWindow(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Window Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	now := time.Now().UTC()
	windowEnd := now.Add(time.Hour)
	_, _, err = repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant:       tenant,
		ReasonCode:   "MISSING_PROVIDER_RECORD",
		EntityType:   "expected_payment",
		EntityID:     uuid.New(),
		Currency:     "IDR",
		WindowEndsAt: &windowEnd,
		EvaluatedAt:  now,
		Audit:        testAuditInfo(),
	})
	if !errors.Is(err, repository.ErrPendingWindow) {
		t.Fatalf("CreateExceptionIfAbsent(within window) error = %v, want ErrPendingWindow", err)
	}
	created, wasCreated, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant:       tenant,
		ReasonCode:   "MISSING_PROVIDER_RECORD",
		EntityType:   "expected_payment",
		EntityID:     uuid.New(),
		Currency:     "IDR",
		WindowEndsAt: &windowEnd,
		EvaluatedAt:  now.Add(2 * time.Hour),
		Audit:        testAuditInfo(),
	})
	if err != nil || !wasCreated {
		t.Fatalf("CreateExceptionIfAbsent(after window) created=%v err=%v", wasCreated, err)
	}
	if created.Severity != domain.ExceptionSeverityHigh {
		t.Errorf("severity = %s, want high", created.Severity)
	}
}

func TestPaymentRunCreatesMissingProviderExceptionOnlyAfterDue(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	tenant, account, _, _, rule := runFixture(t, repo)
	now := time.Now().UTC()
	overdue, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		MerchantOrderRef:    "ORD-OVERDUE-" + uuid.NewString(),
		ExpectedAmountMinor: 250_000,
		Currency:            "IDR",
		DueAt:               now.Add(-2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment(overdue) error = %v", err)
	}
	pending, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		MerchantOrderRef:    "ORD-PENDING-" + uuid.NewString(),
		ExpectedAmountMinor: 300_000,
		Currency:            "IDR",
		DueAt:               now.Add(2 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment(pending) error = %v", err)
	}
	run := createRun(t, repo, tenant, account, rule)
	service := matching.NewRunService(repo)
	if err := service.ProcessRun(ctx, tenant, run.ID); err != nil {
		t.Fatalf("ProcessRun() error = %v", err)
	}
	var overdueCount int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM exception_cases WHERE organization_id = $1 AND entity_id = $2 AND reason_code = 'MISSING_PROVIDER_RECORD'`, tenant.OrganizationID(), overdue.ID).Scan(&overdueCount); err != nil {
		t.Fatalf("query overdue exception: %v", err)
	}
	if overdueCount != 1 {
		t.Errorf("overdue exceptions = %d, want 1", overdueCount)
	}
	var pendingCount int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM exception_cases WHERE organization_id = $1 AND entity_id = $2`, tenant.OrganizationID(), pending.ID).Scan(&pendingCount); err != nil {
		t.Fatalf("query pending exception: %v", err)
	}
	if pendingCount != 0 {
		t.Errorf("pending exceptions = %d, want 0", pendingCount)
	}
	loaded, err := repo.GetReconciliationRun(ctx, tenant, run.ID)
	if err != nil {
		t.Fatalf("GetReconciliationRun() error = %v", err)
	}
	if loaded.ExceptionCount != 1 {
		t.Errorf("run exception_count = %d, want 1", loaded.ExceptionCount)
	}
}

func TestListExceptionsFiltersAndAnalystScope(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "List Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	userA := uuid.New()
	userB := uuid.New()
	create := func(tnt repository.Tenant, reason string) domain.ExceptionCase {
		t.Helper()
		created, wasCreated, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
			Tenant:     tnt,
			ReasonCode: reason,
			EntityType: "expected_payment",
			EntityID:   uuid.New(),
			Currency:   "IDR",
			Audit:      testAuditInfo(),
		})
		if err != nil || !wasCreated {
			t.Fatalf("CreateExceptionIfAbsent(%s) created=%v err=%v", reason, wasCreated, err)
		}
		return created
	}
	base := time.Date(2026, 1, 10, 2, 0, 0, 0, time.UTC)
	e1 := create(tenant, "MISSING_PROVIDER_RECORD")
	e2 := create(tenant, "PAYOUT_MISMATCH")
	e3 := create(tenant, "FEE_DISCREPANCY")
	other := create(otherTenant, "MISSING_PROVIDER_RECORD")
	updates := []struct {
		id       uuid.UUID
		assignee *uuid.UUID
		status   domain.ExceptionStatus
		openedAt time.Time
	}{
		{id: e1.ID, status: domain.ExceptionStatusOpen, openedAt: base},
		{id: e2.ID, assignee: &userA, status: domain.ExceptionStatusAssigned, openedAt: base.Add(time.Minute)},
		{id: e3.ID, assignee: &userB, status: domain.ExceptionStatusInReview, openedAt: base.Add(2 * time.Minute)},
	}
	for _, update := range updates {
		if _, err := testPool.Exec(ctx, `UPDATE exception_cases SET assignee_id = $1, status = $2, opened_at = $3 WHERE organization_id = $4 AND id = $5`,
			update.assignee, string(update.status), update.openedAt, tenant.OrganizationID(), update.id); err != nil {
			t.Fatalf("update exception %s: %v", update.id, err)
		}
	}

	listIDs := func(params repository.ListExceptionsParams) []uuid.UUID {
		t.Helper()
		params.Tenant = tenant
		items, err := repo.ListExceptions(ctx, params)
		if err != nil {
			t.Fatalf("ListExceptions() error = %v", err)
		}
		ids := make([]uuid.UUID, 0, len(items))
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		return ids
	}
	analystA := repository.ListExceptionsParams{RestrictToAssignee: true, ViewerUserID: &userA, Limit: 10}
	if ids := listIDs(analystA); len(ids) != 2 || ids[0] != e2.ID || ids[1] != e1.ID {
		t.Errorf("analyst A sees %v, want [%s %s]", ids, e2.ID, e1.ID)
	}
	layerPayment := domain.ExceptionLayerPayment
	analystLayer := analystA
	analystLayer.Layer = &layerPayment
	if ids := listIDs(analystLayer); len(ids) != 1 || ids[0] != e1.ID {
		t.Errorf("analyst A layer payment sees %v, want [%s]", ids, e1.ID)
	}
	supervisor := repository.ListExceptionsParams{Limit: 10}
	if ids := listIDs(supervisor); len(ids) != 3 || ids[0] != e3.ID || ids[1] != e2.ID || ids[2] != e1.ID {
		t.Errorf("supervisor sees %v, want [%s %s %s]", ids, e3.ID, e2.ID, e1.ID)
	}
	layerBank := domain.ExceptionLayerBank
	supervisorBank := supervisor
	supervisorBank.Layer = &layerBank
	if ids := listIDs(supervisorBank); len(ids) != 1 || ids[0] != e2.ID {
		t.Errorf("layer bank sees %v, want [%s]", ids, e2.ID)
	}
	severityMedium := domain.ExceptionSeverityMedium
	supervisorMedium := supervisor
	supervisorMedium.Severity = &severityMedium
	if ids := listIDs(supervisorMedium); len(ids) != 1 || ids[0] != e3.ID {
		t.Errorf("severity medium sees %v, want [%s]", ids, e3.ID)
	}
	statusAssigned := domain.ExceptionStatusAssigned
	supervisorAssigned := supervisor
	supervisorAssigned.Status = &statusAssigned
	if ids := listIDs(supervisorAssigned); len(ids) != 1 || ids[0] != e2.ID {
		t.Errorf("status assigned sees %v, want [%s]", ids, e2.ID)
	}
	exceptionType := "missing_provider_record"
	supervisorType := supervisor
	supervisorType.Type = &exceptionType
	if ids := listIDs(supervisorType); len(ids) != 1 || ids[0] != e1.ID {
		t.Errorf("type filter sees %v, want [%s]", ids, e1.ID)
	}
	assigneeB := supervisor
	assigneeB.AssigneeID = &userB
	if ids := listIDs(assigneeB); len(ids) != 1 || ids[0] != e3.ID {
		t.Errorf("assignee filter sees %v, want [%s]", ids, e3.ID)
	}
	analystFilterB := analystA
	analystFilterB.AssigneeID = &userB
	if ids := listIDs(analystFilterB); len(ids) != 0 {
		t.Errorf("analyst A filtering assignee B sees %v, want none", ids)
	}
	first, err := repo.ListExceptions(ctx, repository.ListExceptionsParams{
		Tenant: tenant, Limit: 2,
	})
	if err != nil {
		t.Fatalf("ListExceptions(first page) error = %v", err)
	}
	if len(first) != 2 || first[0].ID != e3.ID || first[1].ID != e2.ID {
		t.Fatalf("first page = %+v", first)
	}
	second, err := repo.ListExceptions(ctx, repository.ListExceptionsParams{
		Tenant:         tenant,
		Limit:          2,
		BeforeOpenedAt: &first[1].OpenedAt,
		BeforeID:       &first[1].ID,
	})
	if err != nil {
		t.Fatalf("ListExceptions(second page) error = %v", err)
	}
	if len(second) != 1 || second[0].ID != e1.ID {
		t.Errorf("second page = %+v, want [%s]", second, e1.ID)
	}
	if _, err := repo.GetExceptionCase(ctx, tenant, other.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetExceptionCase(cross-org) error = %v, want ErrNotFound", err)
	}
}

func TestAssignExceptionAuditsAndReassigns(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Assign Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Assign Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	createUser := func(tnt repository.Tenant, role domain.RoleName) domain.User {
		t.Helper()
		user, err := repo.CreateUser(ctx, repository.CreateUserParams{
			Tenant:       tnt,
			Email:        string(role) + "-" + uuid.NewString() + "@example.test",
			PasswordHash: "hash",
			Name:         "User",
		})
		if err != nil {
			t.Fatalf("CreateUser() error = %v", err)
		}
		if err := repo.AssignRole(ctx, tnt, user.ID, role); err != nil {
			t.Fatalf("AssignRole() error = %v", err)
		}
		return user
	}
	analyst1 := createUser(tenant, domain.RoleAnalyst)
	analyst2 := createUser(tenant, domain.RoleAnalyst)
	created, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant:     tenant,
		ReasonCode: "MISSING_PROVIDER_RECORD",
		EntityType: "expected_payment",
		EntityID:   uuid.New(),
		Currency:   "IDR",
		Audit:      testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExceptionIfAbsent() error = %v", err)
	}
	audit := testAuditInfo()
	first, err := repo.AssignException(ctx, repository.AssignExceptionParams{
		Tenant:     tenant,
		ID:         created.ID,
		AssigneeID: analyst1.ID,
		Note:       "take it",
		Audit:      audit,
	})
	if err != nil {
		t.Fatalf("AssignException(first) error = %v", err)
	}
	if first.Status != domain.ExceptionStatusAssigned || first.AssigneeID == nil || *first.AssigneeID != analyst1.ID {
		t.Errorf("first = %+v", first)
	}
	actions, err := repo.ListExceptionActions(ctx, tenant, created.ID)
	if err != nil {
		t.Fatalf("ListExceptionActions() error = %v", err)
	}
	if len(actions) != 2 || actions[1].Action != "assign" || actions[1].Note != "take it" {
		t.Fatalf("actions = %+v", actions)
	}
	var after map[string]any
	if err := json.Unmarshal(actions[1].After, &after); err != nil {
		t.Fatalf("unmarshal action after: %v", err)
	}
	if after["assignee_id"] != analyst1.ID.String() || after["status"] != "assigned" {
		t.Errorf("action after = %v", after)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "exception", created.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 2 || events[1].Action != "exception.assign" || events[1].Reason != "take it" {
		t.Fatalf("audit events = %+v", events)
	}

	second, err := repo.AssignException(ctx, repository.AssignExceptionParams{
		Tenant:     tenant,
		ID:         created.ID,
		AssigneeID: analyst2.ID,
		Note:       "reassign",
		Audit:      audit,
	})
	if err != nil {
		t.Fatalf("AssignException(reassign) error = %v", err)
	}
	if second.AssigneeID == nil || *second.AssigneeID != analyst2.ID {
		t.Errorf("second = %+v", second)
	}
	actions, _ = repo.ListExceptionActions(ctx, tenant, created.ID)
	if len(actions) != 3 {
		t.Fatalf("actions after reassign = %d, want 3", len(actions))
	}
	var before map[string]any
	if err := json.Unmarshal(actions[2].Before, &before); err != nil {
		t.Fatalf("unmarshal reassign before: %v", err)
	}
	if before["assignee_id"] != analyst1.ID.String() {
		t.Errorf("reassign before = %v, want assignee %s", before, analyst1.ID)
	}

	idempotent, err := repo.AssignException(ctx, repository.AssignExceptionParams{
		Tenant:     tenant,
		ID:         created.ID,
		AssigneeID: analyst2.ID,
		Note:       "again",
		Audit:      audit,
	})
	if err != nil || idempotent.AssigneeID == nil || *idempotent.AssigneeID != analyst2.ID {
		t.Fatalf("AssignException(idempotent) = %+v, err=%v", idempotent, err)
	}
	actions, _ = repo.ListExceptionActions(ctx, tenant, created.ID)
	events, _ = repo.ListAuditEventsByEntity(ctx, tenant, "exception", created.ID)
	if len(actions) != 3 || len(events) != 3 {
		t.Errorf("idempotent added action/audit: actions=%d events=%d", len(actions), len(events))
	}

	if _, err := testPool.Exec(ctx, `UPDATE exception_cases SET status = 'closed' WHERE organization_id = $1 AND id = $2`, tenant.OrganizationID(), created.ID); err != nil {
		t.Fatalf("close exception: %v", err)
	}
	if _, err := repo.AssignException(ctx, repository.AssignExceptionParams{
		Tenant: tenant, ID: created.ID, AssigneeID: analyst1.ID, Audit: audit,
	}); !errors.Is(err, repository.ErrExceptionAssignmentNotAllowed) {
		t.Errorf("AssignException(closed) error = %v, want ErrExceptionAssignmentNotAllowed", err)
	}
	if _, err := repo.AssignException(ctx, repository.AssignExceptionParams{
		Tenant: otherTenant, ID: created.ID, AssigneeID: analyst1.ID, Audit: audit,
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("AssignException(cross-org) error = %v, want ErrNotFound", err)
	}
}

func TestRawExceptionCreationSetsDueAt(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Due Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	expected, transaction := allocationFixture(t, repo, tenant, account, 1_000_000, 2_000_000)
	if _, err := repo.CreateAllocationWithConstraints(ctx, allocationParams(tenant, expected, transaction, 600_000)); err != nil {
		t.Fatalf("CreateAllocation(first) error = %v", err)
	}
	_, err = repo.CreateAllocationWithConstraints(ctx, allocationParams(tenant, expected, transaction, 600_000))
	var overpayment *repository.OverpaymentError
	if !errors.As(err, &overpayment) {
		t.Fatalf("CreateAllocation(overpay) error = %v, want OverpaymentError", err)
	}
	exception := overpayment.Exception
	if exception.DueAt == nil {
		t.Fatal("overpayment exception due_at is nil")
	}
	want := domain.ExceptionDueAt(exception.OpenedAt, exception.Severity)
	if !exception.DueAt.Equal(want) {
		t.Errorf("due_at = %s, want %s", exception.DueAt, want)
	}
}

func TestSubmitExceptionResolutionClosureAndApproval(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Resolve Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Resolve Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	originalEvidence := json.RawMessage(`{"original":"keep"}`)
	createException := func(tnt repository.Tenant, amount int64) domain.ExceptionCase {
		t.Helper()
		created, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
			Tenant:      tnt,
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
		return created
	}
	audit := testAuditInfo()
	direct := createException(tenant, 50_000)
	directResult, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant:         tenant,
		ID:             direct.ID,
		ResolutionType: domain.ExceptionResolutionAutoMatched,
		ReasonCode:     "BANK_FEE",
		Note:           "cocok dengan bukti",
		Evidence:       json.RawMessage(`{"bank_entry_id":"be-1"}`),
		Audit:          audit,
	})
	if err != nil {
		t.Fatalf("SubmitExceptionResolution(direct) error = %v", err)
	}
	closed := directResult.Exception
	if closed.Status != domain.ExceptionStatusClosed || closed.ResolvedAt == nil || closed.ClosedAt == nil {
		t.Errorf("closed exception = %+v", closed)
	}
	if closed.ResolutionType == nil || *closed.ResolutionType != "auto_matched" ||
		closed.ResolutionReasonCode == nil || *closed.ResolutionReasonCode != "BANK_FEE" ||
		closed.ResolutionNote == nil || *closed.ResolutionNote != "cocok dengan bukti" {
		t.Errorf("resolution fields = %+v", closed)
	}
	if !json.Valid(closed.ResolutionEvidence) || !strings.Contains(string(closed.ResolutionEvidence), "be-1") {
		t.Errorf("resolution evidence = %s", closed.ResolutionEvidence)
	}
	if closed.AmountMinor == nil || *closed.AmountMinor != 50_000 || !json.Valid(closed.Evidence) || !strings.Contains(string(closed.Evidence), "original") {
		t.Errorf("original exception values changed: amount=%v evidence=%s", closed.AmountMinor, closed.Evidence)
	}
	if _, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant: tenant, ID: direct.ID, ResolutionType: domain.ExceptionResolutionAutoMatched,
		ReasonCode: "BANK_FEE", Note: "again", Evidence: json.RawMessage(`{"ref":"x"}`), Audit: audit,
	}); !errors.Is(err, repository.ErrExceptionResolutionNotAllowed) {
		t.Errorf("resolve closed exception error = %v, want ErrExceptionResolutionNotAllowed", err)
	}
	actions, err := repo.ListExceptionActions(ctx, tenant, direct.ID)
	if err != nil {
		t.Fatalf("ListExceptionActions() error = %v", err)
	}
	if len(actions) != 2 || actions[1].Action != "resolve" || actions[1].Note != "cocok dengan bukti" {
		t.Fatalf("actions = %+v", actions)
	}
	var actionAfter map[string]any
	if err := json.Unmarshal(actions[1].After, &actionAfter); err != nil {
		t.Fatalf("unmarshal action after: %v", err)
	}
	if actionAfter["resolution_type"] != "auto_matched" || actionAfter["resolution_reason_code"] != "BANK_FEE" {
		t.Errorf("action after = %v", actionAfter)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "exception", direct.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 2 || events[1].Action != "exception.resolve" || events[1].Reason != "cocok dengan bukti" {
		t.Fatalf("audit events = %+v", events)
	}

	pending := createException(tenant, 75_000)
	approvalAudit := testAuditInfo()
	pendingResult, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant:           tenant,
		ID:               pending.ID,
		ResolutionType:   domain.ExceptionResolutionRefund,
		ReasonCode:       "BANK_FEE",
		Note:             "refund diperlukan",
		Evidence:         json.RawMessage(`{"refund_ref":"RF-1"}`),
		RequiresApproval: true,
		Audit:            approvalAudit,
	})
	if err != nil {
		t.Fatalf("SubmitExceptionResolution(pending) error = %v", err)
	}
	if pendingResult.Exception.Status != domain.ExceptionStatusPendingApproval || pendingResult.Exception.ResolutionType != nil {
		t.Errorf("pending exception = %+v", pendingResult.Exception)
	}
	if pendingResult.Approval == nil || pendingResult.Approval.Status != domain.ApprovalStatusPending ||
		pendingResult.Approval.EntityType != domain.ApprovalEntityException || pendingResult.Approval.EntityID != pending.ID {
		t.Fatalf("approval = %+v", pendingResult.Approval)
	}
	if pendingResult.Approval.RequestedBy == nil || approvalAudit.ActorID == nil || *pendingResult.Approval.RequestedBy != *approvalAudit.ActorID {
		t.Errorf("approval requested_by = %v", pendingResult.Approval.RequestedBy)
	}
	var approvalPayload map[string]any
	if err := json.Unmarshal(pendingResult.Approval.Payload, &approvalPayload); err != nil {
		t.Fatalf("unmarshal approval payload: %v", err)
	}
	if approvalPayload["resolution_type"] != "refund" || approvalPayload["reason_code"] != "BANK_FEE" {
		t.Errorf("approval payload = %v", approvalPayload)
	}
	if pendingResult.Approval.Note != "refund diperlukan" {
		t.Errorf("approval note = %q", pendingResult.Approval.Note)
	}
	loadedPending, err := repo.GetExceptionCase(ctx, tenant, pending.ID)
	if err != nil {
		t.Fatalf("GetExceptionCase(pending) error = %v", err)
	}
	if loadedPending.Status != domain.ExceptionStatusPendingApproval || loadedPending.ResolutionType != nil ||
		!strings.Contains(string(loadedPending.Evidence), "original") {
		t.Errorf("loaded pending = %+v", loadedPending)
	}
	if _, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant: tenant, ID: pending.ID, ResolutionType: domain.ExceptionResolutionRefund,
		ReasonCode: "BANK_FEE", Note: "again", Evidence: json.RawMessage(`{"ref":"2"}`),
		RequiresApproval: true, Audit: audit,
	}); !errors.Is(err, repository.ErrExceptionResolutionNotAllowed) {
		t.Errorf("resolve pending exception error = %v, want ErrExceptionResolutionNotAllowed", err)
	}
	pendingActions, _ := repo.ListExceptionActions(ctx, tenant, pending.ID)
	if len(pendingActions) != 2 || pendingActions[1].Action != "request_approval" {
		t.Errorf("pending actions = %+v", pendingActions)
	}
	approvalEvents, err := repo.ListAuditEventsByEntity(ctx, tenant, "approval", pendingResult.Approval.ID)
	if err != nil || len(approvalEvents) != 1 || approvalEvents[0].Action != "approval.create" {
		t.Errorf("approval audit events = %+v, err=%v", approvalEvents, err)
	}

	escalatedException := createException(tenant, 25_000)
	if _, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant: tenant, ID: escalatedException.ID, ResolutionType: domain.ExceptionResolutionAutoMatched,
		ReasonCode: "BANK_FEE", Note: "tanpa bukti", Evidence: json.RawMessage(`{}`), Audit: audit,
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("resolve without evidence error = %v, want ErrInvalidReference", err)
	}
	escalated, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant: tenant, ID: escalatedException.ID, ResolutionType: domain.ExceptionResolutionEscalate,
		ReasonCode: "BANK_FEE", Note: "naik ke supervisor", Audit: audit,
	})
	if err != nil {
		t.Fatalf("SubmitExceptionResolution(escalate) error = %v", err)
	}
	if escalated.Exception.Status != domain.ExceptionStatusInReview || escalated.Exception.ResolvedAt != nil || escalated.Exception.ClosedAt != nil {
		t.Errorf("escalated exception = %+v", escalated.Exception)
	}
	if escalated.Exception.ResolutionType == nil || *escalated.Exception.ResolutionType != "escalate" {
		t.Errorf("escalated resolution type = %v", escalated.Exception.ResolutionType)
	}
	if _, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant: otherTenant, ID: escalatedException.ID, ResolutionType: domain.ExceptionResolutionEscalate,
		ReasonCode: "BANK_FEE", Note: "cross org", Audit: audit,
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("cross-org resolution error = %v, want ErrNotFound", err)
	}
}

func TestListExceptionActionsAndBankGetters(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Detail Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	created, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant:     tenant,
		ReasonCode: "MISSING_PROVIDER_RECORD",
		EntityType: "expected_payment",
		EntityID:   uuid.New(),
		Currency:   "IDR",
		Audit:      testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExceptionIfAbsent() error = %v", err)
	}
	actions, err := repo.ListExceptionActions(ctx, tenant, created.ID)
	if err != nil {
		t.Fatalf("ListExceptionActions() error = %v", err)
	}
	if len(actions) != 1 || actions[0].Action != "create" {
		t.Errorf("actions = %+v", actions)
	}
	if _, err := repo.GetBankStatement(ctx, tenant, uuid.New()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetBankStatement(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetBankStatementEntry(ctx, tenant, uuid.New()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetBankStatementEntry(missing) error = %v, want ErrNotFound", err)
	}
}
