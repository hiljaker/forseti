package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/matching"
	"github.com/hiljaker/forseti/internal/repository"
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
