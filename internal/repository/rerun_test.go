package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestRerunSnapshotRuleVersionsAndManualResolutionPreservation(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Rerun Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	period, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod() error = %v", err)
	}
	reference := "ORD-RERUN-" + uuid.NewString()
	dueAt := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		MerchantOrderRef:    reference,
		ExpectedAmountMinor: 1_000_000,
		Currency:            "IDR",
		DueAt:               dueAt,
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}
	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                      tenant,
		ProviderAccountID:           account.ID,
		ProviderTransactionID:       "tx-rerun-" + uuid.NewString(),
		ParentProviderTransactionID: reference,
		AmountMinor:                 1_000_000,
		Currency:                    "IDR",
		StatusRaw:                   "SUCCEEDED",
		OccurredAt:                  dueAt.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	rule, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:     tenant,
		Layer:      domain.RuleLayerPayment,
		Name:       "rerun-" + uuid.NewString(),
		Priority:   1,
		Conditions: []byte(`[{"field":"reference_match","operator":"eq","value":true}]`),
		MatchType:  domain.MatchTypeExact,
		Audit:      testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule() error = %v", err)
	}
	service := matching.NewRunService(repo)
	audit := matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	run1, err := service.CreateRun(ctx, tenant, audit, matching.CreateRunInput{
		ProviderAccountID: account.ID,
		PeriodID:          &period.ID,
		Layer:             domain.RuleLayerPayment,
		From:              from,
		To:                to,
	})
	if err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	if run1.RunNumber != 1 || len(run1.InputSnapshotHash) != 64 || run1.PeriodID == nil || *run1.PeriodID != period.ID {
		t.Fatalf("run1 = %+v", run1)
	}
	expectedHash, err := matching.RuleSetHash([]domain.MatchingRule{rule})
	if err != nil || run1.RuleSetHash != expectedHash {
		t.Errorf("rule set hash = %q, want %q (err=%v)", run1.RuleSetHash, expectedHash, err)
	}
	inputs, err := repo.ListRunInputs(ctx, tenant, run1.ID)
	if err != nil {
		t.Fatalf("ListRunInputs() error = %v", err)
	}
	if len(inputs) != 2 {
		t.Fatalf("run1 inputs = %+v, want 2", inputs)
	}
	sourceTypes := map[string]uuid.UUID{}
	for _, input := range inputs {
		if len(input.Checksum) != 64 {
			t.Errorf("input checksum = %q", input.Checksum)
		}
		sourceTypes[input.SourceType] = input.SourceID
	}
	if sourceTypes["expected_payment"] != expected.ID || sourceTypes["provider_transaction"] != transaction.ID {
		t.Errorf("input source ids = %+v", sourceTypes)
	}
	ruleVersions, err := repo.ListRunRuleVersions(ctx, tenant, run1.ID)
	if err != nil {
		t.Fatalf("ListRunRuleVersions() error = %v", err)
	}
	if len(ruleVersions) != 1 || ruleVersions[0].RuleID != rule.ID || ruleVersions[0].RuleVersion != rule.Version {
		t.Errorf("run1 rule versions = %+v", ruleVersions)
	}
	if err := service.ProcessRun(ctx, tenant, run1.ID); err != nil {
		t.Fatalf("ProcessRun(run1) error = %v", err)
	}
	completedRun1, err := repo.GetReconciliationRun(ctx, tenant, run1.ID)
	if err != nil {
		t.Fatalf("GetReconciliationRun(run1) error = %v", err)
	}
	if completedRun1.Status != domain.ReconciliationRunStatusCompleted {
		t.Errorf("run1 status = %s", completedRun1.Status)
	}

	entriesBefore, err := repo.ListFinancialEntriesByRange(ctx, tenant, "IDR", from, to)
	if err != nil {
		t.Fatalf("ListFinancialEntriesByRange() error = %v", err)
	}
	var allocationCountBefore int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM allocations WHERE organization_id = $1 AND status = 'active'`, tenant.OrganizationID()).Scan(&allocationCountBefore); err != nil {
		t.Fatalf("count allocations: %v", err)
	}
	exception, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant:      tenant,
		ReasonCode:  "BANK_FEE",
		EntityType:  "bank_statement",
		EntityID:    uuid.New(),
		Currency:    "IDR",
		EvaluatedAt: dueAt,
		Audit:       testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExceptionIfAbsent() error = %v", err)
	}
	if _, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
		Tenant: tenant, ID: exception.ID, ResolutionType: domain.ExceptionResolutionNoAction,
		ReasonCode: "BANK_FEE", Note: "manual resolution", Evidence: json.RawMessage(`{"ref":"manual"}`), Audit: testAuditInfo(),
	}); err != nil {
		t.Fatalf("SubmitExceptionResolution() error = %v", err)
	}

	run2, err := service.Rerun(ctx, tenant, audit, run1.ID)
	if err != nil {
		t.Fatalf("Rerun(run1) error = %v", err)
	}
	if run2.ID == run1.ID || run2.RunNumber != 2 || run2.RuleSetHash != run1.RuleSetHash ||
		run2.PeriodID == nil || *run2.PeriodID != period.ID {
		t.Errorf("run2 = %+v", run2)
	}
	if err := service.ProcessRun(ctx, tenant, run2.ID); err != nil {
		t.Fatalf("ProcessRun(run2) error = %v", err)
	}
	run2Inputs, err := repo.ListRunInputs(ctx, tenant, run2.ID)
	if err != nil {
		t.Fatalf("ListRunInputs(run2) error = %v", err)
	}
	if len(run2Inputs) != 0 {
		t.Errorf("run2 inputs = %+v, want 0 after run1 matched", run2Inputs)
	}
	entriesAfter, err := repo.ListFinancialEntriesByRange(ctx, tenant, "IDR", from, to)
	if err != nil {
		t.Fatalf("ListFinancialEntriesByRange(after) error = %v", err)
	}
	if len(entriesAfter) != len(entriesBefore) {
		t.Errorf("rerun changed financial entries: before=%d after=%d", len(entriesBefore), len(entriesAfter))
	}
	var allocationCountAfter int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM allocations WHERE organization_id = $1 AND status = 'active'`, tenant.OrganizationID()).Scan(&allocationCountAfter); err != nil {
		t.Fatalf("count allocations after: %v", err)
	}
	if allocationCountAfter != allocationCountBefore {
		t.Errorf("rerun changed allocations: before=%d after=%d", allocationCountBefore, allocationCountAfter)
	}
	preservedException, err := repo.GetExceptionCase(ctx, tenant, exception.ID)
	if err != nil {
		t.Fatalf("GetExceptionCase(resolved) error = %v", err)
	}
	if preservedException.Status != domain.ExceptionStatusClosed || preservedException.ResolutionType == nil ||
		*preservedException.ResolutionType != "no_action" {
		t.Errorf("manual resolution not preserved: %+v", preservedException)
	}
	stillRun1, err := repo.GetReconciliationRun(ctx, tenant, run1.ID)
	if err != nil {
		t.Fatalf("GetReconciliationRun(run1 after rerun) error = %v", err)
	}
	if stillRun1.Status != domain.ReconciliationRunStatusCompleted || stillRun1.RunNumber != 1 ||
		stillRun1.RuleSetHash != run1.RuleSetHash || stillRun1.InputSnapshotHash != run1.InputSnapshotHash {
		t.Errorf("run1 changed after rerun: %+v", stillRun1)
	}

	newRule, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:         tenant,
		Layer:          domain.RuleLayerPayment,
		Name:           rule.Name,
		Priority:       rule.Priority,
		Conditions:     rule.Conditions,
		MatchType:      rule.MatchType,
		ToleranceMinor: rule.ToleranceMinor + 1,
		Audit:          testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule(new version) error = %v", err)
	}
	run3, err := service.Rerun(ctx, tenant, audit, run1.ID)
	if err != nil {
		t.Fatalf("Rerun(run1 with new rule) error = %v", err)
	}
	if run3.RunNumber != 3 || run3.RuleSetHash == run1.RuleSetHash {
		t.Errorf("run3 = %+v, want run_number=3 and changed rule_set_hash", run3)
	}
	run3Rules, err := repo.ListRunRuleVersions(ctx, tenant, run3.ID)
	if err != nil || len(run3Rules) != 1 || run3Rules[0].RuleID != newRule.ID || run3Rules[0].RuleVersion != newRule.Version {
		t.Errorf("run3 rules = %+v err=%v", run3Rules, err)
	}
	run1Rules, err := repo.ListRunRuleVersions(ctx, tenant, run1.ID)
	if err != nil || len(run1Rules) != 1 || run1Rules[0].RuleID != rule.ID || run1Rules[0].RuleVersion != rule.Version {
		t.Errorf("run1 rules changed = %+v err=%v", run1Rules, err)
	}
	oldRules, err := repo.ListRunRules(ctx, tenant, run1.ID)
	if err != nil || len(oldRules) != 1 || oldRules[0].ID != rule.ID {
		t.Errorf("ListRunRules(run1) = %+v err=%v", oldRules, err)
	}

	closedPeriod, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(February) error = %v", err)
	}
	if _, err := repo.ClosePeriod(ctx, repository.ClosePeriodParams{Tenant: tenant, ID: closedPeriod.ID, Audit: testAuditInfo()}); err != nil {
		t.Fatalf("ClosePeriod(February) error = %v", err)
	}
	_, err = service.CreateRun(ctx, tenant, audit, matching.CreateRunInput{
		ProviderAccountID: account.ID,
		PeriodID:          &closedPeriod.ID,
		Layer:             domain.RuleLayerPayment,
		From:              time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		To:                time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
	})
	var validation *matching.ValidationError
	if !errors.As(err, &validation) {
		t.Errorf("CreateRun(closed period) error = %v, want ValidationError", err)
	}
}
