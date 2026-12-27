package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

func runFixture(t *testing.T, repo *repository.Repository) (repository.Tenant, domain.ProviderAccount, domain.ExpectedPayment, domain.ProviderTransaction, domain.MatchingRule) {
	t.Helper()
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Run Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	reference := "ORD-" + uuid.NewString()
	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		MerchantOrderRef:    reference,
		ExpectedAmountMinor: 1_000_000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}
	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                      tenant,
		ProviderAccountID:           account.ID,
		ProviderTransactionID:       "tx-" + uuid.NewString(),
		ParentProviderTransactionID: reference,
		AmountMinor:                 1_000_000,
		Currency:                    "IDR",
		StatusRaw:                   "SUCCEEDED",
		OccurredAt:                  time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	rule, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:     tenant,
		Layer:      domain.RuleLayerPayment,
		Name:       "reference-" + uuid.NewString(),
		Priority:   1,
		Conditions: []byte(`[{"field":"reference_match","operator":"eq","value":true}]`),
		MatchType:  domain.MatchTypeExact,
		Audit:      testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule() error = %v", err)
	}
	return tenant, account, expected, transaction, rule
}

func createRun(t *testing.T, repo *repository.Repository, tenant repository.Tenant, account domain.ProviderAccount, rules ...domain.MatchingRule) domain.ReconciliationRun {
	t.Helper()
	now := time.Now().UTC()
	run, err := repo.CreateReconciliationRun(context.Background(), repository.CreateReconciliationRunParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Layer:             domain.RuleLayerPayment,
		RangeFrom:         now.AddDate(0, 0, -1),
		RangeTo:           now.AddDate(0, 0, 1),
		RuleSetHash:       "hash-" + uuid.NewString(),
		Rules:             rules,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReconciliationRun() error = %v", err)
	}
	return run
}

func TestReconciliationRunCreateMatchAndSummary(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	tenant, account, expected, transaction, rule := runFixture(t, repo)
	run := createRun(t, repo, tenant, account, rule)

	rules, err := repo.ListRunRules(ctx, tenant, run.ID)
	if err != nil {
		t.Fatalf("ListRunRules() error = %v", err)
	}
	if len(rules) != 1 || rules[0].ID != rule.ID {
		t.Fatalf("rules = %+v", rules)
	}
	running, started, err := repo.MarkReconciliationRunRunning(ctx, tenant, run.ID)
	if err != nil {
		t.Fatalf("MarkReconciliationRunRunning() error = %v", err)
	}
	if !started || running.Status != domain.ReconciliationRunStatusRunning {
		t.Fatalf("running = %+v started=%v", running, started)
	}
	if _, started, err := repo.MarkReconciliationRunRunning(ctx, tenant, run.ID); err != nil || started {
		t.Fatalf("second MarkRunning started=%v err=%v", started, err)
	}

	result, err := repo.CreateMatchGroupWithAllocations(ctx, repository.CreateMatchGroupWithAllocationsParams{
		Tenant:            tenant,
		RunID:             run.ID,
		Layer:             domain.RuleLayerPayment,
		RuleID:            rule.ID,
		RuleVersion:       rule.Version,
		Evidence:          []byte(`{"reference":"match"}`),
		ExpectedPaymentID: expected.ID,
		Allocations: []repository.MatchAllocation{{
			ProviderTransactionID: transaction.ID,
			AmountMinor:           1_000_000,
			Evidence:              []byte(`{"amount":1000000}`),
		}},
		Audit: repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "test"},
	})
	if err != nil {
		t.Fatalf("CreateMatchGroupWithAllocations() error = %v", err)
	}
	if result.Group.RunID != run.ID || result.Group.Status != domain.MatchGroupStatusMatched {
		t.Errorf("group = %+v", result.Group)
	}
	if len(result.Allocations) != 1 || result.Allocations[0].MatchGroupID == nil {
		t.Fatalf("allocations = %+v", result.Allocations)
	}
	if result.ExpectedPayment.Status != domain.ExpectedPaymentStatusPaid {
		t.Errorf("expected status = %q, want paid", result.ExpectedPayment.Status)
	}
	if result.Transactions[0].ReconciliationStatus != domain.ReconciliationStatusMatched {
		t.Errorf("transaction reconciliation = %q, want matched", result.Transactions[0].ReconciliationStatus)
	}

	if _, err := repo.CompleteReconciliationRun(ctx, tenant, run.ID, 0, repository.AuditInfo{ActorType: domain.AuditActorSystem}); err != nil {
		t.Fatalf("CompleteReconciliationRun() error = %v", err)
	}
	summary, err := repo.GetRunSummary(ctx, tenant, run.ID)
	if err != nil {
		t.Fatalf("GetRunSummary() error = %v", err)
	}
	if summary.ExpectedTotalMinor != 1_000_000 || summary.AllocatedMinor != 1_000_000 {
		t.Errorf("summary = %+v", summary)
	}
	if summary.MatchRate != 100 {
		t.Errorf("match rate = %v, want 100", summary.MatchRate)
	}
}

func TestRunServiceProcessesDeterministicMatch(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	tenant, account, expected, transaction, rule := runFixture(t, repo)
	service := matching.NewRunService(repo)
	now := time.Now().UTC()

	run, err := service.CreateRun(ctx, tenant, matching.AuditInfo{
		ActorType: domain.AuditActorUser,
		ActorID:   testAuditInfo().ActorID,
		RequestID: "test-run",
	}, matching.CreateRunInput{
		ProviderAccountID: account.ID,
		Layer:             domain.RuleLayerPayment,
		From:              now.AddDate(0, 0, -1),
		To:                now.AddDate(0, 0, 1),
	})
	if err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	if err := service.ProcessRun(ctx, tenant, run.ID); err != nil {
		t.Fatalf("ProcessRun() error = %v", err)
	}
	completed, err := repo.GetReconciliationRun(ctx, tenant, run.ID)
	if err != nil {
		t.Fatalf("GetReconciliationRun() error = %v", err)
	}
	if completed.Status != domain.ReconciliationRunStatusCompleted {
		t.Fatalf("status = %q, want completed", completed.Status)
	}
	summary, err := repo.GetRunSummary(ctx, tenant, run.ID)
	if err != nil {
		t.Fatalf("GetRunSummary() error = %v", err)
	}
	if summary.AllocatedMinor != 1_000_000 || summary.MatchedExpectedCount != 1 {
		t.Errorf("summary = %+v", summary)
	}
	payment, err := repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if payment.Status != domain.ExpectedPaymentStatusPaid {
		t.Errorf("expected status = %q, want paid", payment.Status)
	}
	tx, err := repo.GetProviderTransaction(ctx, tenant, transaction.ID)
	if err != nil {
		t.Fatalf("GetProviderTransaction() error = %v", err)
	}
	if tx.ReconciliationStatus != domain.ReconciliationStatusMatched {
		t.Errorf("transaction reconciliation = %q, want matched", tx.ReconciliationStatus)
	}
	allocations, err := repo.ListAllocationsByExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("ListAllocationsByExpectedPayment() error = %v", err)
	}
	if len(allocations) != 1 {
		t.Fatalf("allocations = %d, want 1", len(allocations))
	}
	credit, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, "allocation:"+allocations[0].ID.String()+":payment_credit")
	if err != nil {
		t.Fatalf("auto match has no payment credit: %v", err)
	}
	if credit.AmountMinor != 1_000_000 {
		t.Errorf("credit amount = %d, want 1000000", credit.AmountMinor)
	}
	if rule.ID == uuid.Nil {
		t.Error("rule id is nil")
	}
}

func TestRunServiceRejectsNoActiveRules(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "No Rule Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	service := matching.NewRunService(repo)
	now := time.Now().UTC()
	_, err = service.CreateRun(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser}, matching.CreateRunInput{
		ProviderAccountID: account.ID,
		From:              now.AddDate(0, 0, -1),
		To:                now.AddDate(0, 0, 1),
	})
	if !errors.Is(err, matching.ErrNoActiveRules) {
		t.Fatalf("CreateRun() error = %v, want ErrNoActiveRules", err)
	}
}

func TestRunServiceRejectsInvalidRange(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Range Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	service := matching.NewRunService(repo)
	now := time.Now().UTC()
	_, err = service.CreateRun(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser}, matching.CreateRunInput{
		ProviderAccountID: account.ID,
		From:              now,
		To:                now.AddDate(0, 0, -1),
	})
	var validation *matching.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("CreateRun() error = %v, want ValidationError", err)
	}
}

func TestReconciliationRunTenantIsolation(t *testing.T) {
	repo := newTestRepository(t)
	tenant, account, _, _, rule := runFixture(t, repo)
	run := createRun(t, repo, tenant, account, rule)

	other, err := repo.CreateOrganization(context.Background(), repository.CreateOrganizationParams{Name: "Other", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(other.ID)
	if _, err := repo.GetReconciliationRun(context.Background(), otherTenant, run.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetReconciliationRun(cross-org) error = %v, want ErrNotFound", err)
	}
}

func TestCreateMatchGroupRejectsOverAllocationConcurrently(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	tenant, account, expected, transaction, rule := runFixture(t, repo)
	run := createRun(t, repo, tenant, account, rule)

	params := repository.CreateMatchGroupWithAllocationsParams{
		Tenant:            tenant,
		RunID:             run.ID,
		Layer:             domain.RuleLayerPayment,
		RuleID:            rule.ID,
		RuleVersion:       rule.Version,
		ExpectedPaymentID: expected.ID,
		Allocations: []repository.MatchAllocation{{
			ProviderTransactionID: transaction.ID,
			AmountMinor:           600_000,
		}},
		Audit: repository.AuditInfo{ActorType: domain.AuditActorSystem},
	}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for index := range errs {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, errs[index] = repo.CreateMatchGroupWithAllocations(ctx, params)
		}(index)
	}
	wg.Wait()
	success := 0
	for _, err := range errs {
		if err == nil {
			success++
			continue
		}
		if !errors.Is(err, repository.ErrOverAllocation) {
			t.Errorf("unexpected error = %v", err)
		}
	}
	if success != 1 {
		t.Errorf("success = %d, want 1", success)
	}
}
