package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

func candidateFixture(t *testing.T, repo *repository.Repository) (repository.Tenant, domain.ProviderAccount, domain.ExpectedPayment, domain.ProviderTransaction, domain.ReconciliationRun, *matching.ManualService, *matching.CandidateService) {
	t.Helper()
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Candidate Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		MerchantOrderRef:    "ORD-A-" + uuid.NewString(),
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
		ProviderTransactionID:       "tx-candidate-" + uuid.NewString(),
		ParentProviderTransactionID: "ORD-B-" + uuid.NewString(),
		AmountMinor:                 900_000,
		Currency:                    "IDR",
		StatusRaw:                   "SUCCEEDED",
		OccurredAt:                  time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	if _, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:     tenant,
		Layer:      domain.RuleLayerPayment,
		Name:       "candidate-" + uuid.NewString(),
		Priority:   1,
		Conditions: []byte(`[{"field":"currency_match","operator":"eq","value":true}]`),
		MatchType:  domain.MatchTypeCandidate,
		Audit:      testAuditInfo(),
	}); err != nil {
		t.Fatalf("CreateMatchingRule() error = %v", err)
	}
	runService := matching.NewRunService(repo)
	now := time.Now().UTC()
	run, err := runService.CreateRun(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, matching.CreateRunInput{
		ProviderAccountID: account.ID,
		Layer:             domain.RuleLayerPayment,
		From:              now.AddDate(0, 0, -1),
		To:                now.AddDate(0, 0, 1),
	})
	if err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	if err := runService.ProcessRun(ctx, tenant, run.ID); err != nil {
		t.Fatalf("ProcessRun() error = %v", err)
	}
	manual := matching.NewManualService(repo, 2_000_000)
	candidates := matching.NewCandidateService(repo, manual)
	return tenant, account, expected, transaction, run, manual, candidates
}

func TestCandidateGenerationAndAccept(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	tenant, _, expected, _, run, _, service := candidateFixture(t, repo)

	candidates, err := service.List(ctx, tenant, repository.ListCandidatesParams{RunID: &run.ID, Status: "open"})
	if err != nil {
		t.Fatalf("ListCandidates() error = %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("candidates = %d, want 1", len(candidates))
	}
	candidate := candidates[0]
	if candidate.LeftEntityID != expected.ID || candidate.Score <= 0 {
		t.Errorf("candidate = %+v", candidate)
	}

	result, err := service.Accept(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, candidate.ID)
	if err != nil {
		t.Fatalf("Accept() error = %v", err)
	}
	if result.Candidate == nil || result.Candidate.Status != domain.CandidateStatusAccepted {
		t.Fatalf("result candidate = %+v", result.Candidate)
	}
	if result.Allocation.Status != domain.AllocationStatusActive || result.Allocation.AmountMinor != 900_000 {
		t.Errorf("allocation = %+v", result.Allocation)
	}
	payment, err := repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if payment.AmountAllocatedMinor != 900_000 || payment.Status != domain.ExpectedPaymentStatusPartiallyPaid {
		t.Errorf("payment = %+v", payment)
	}
	if _, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, "allocation:"+result.Allocation.ID.String()+":payment_credit"); err != nil {
		t.Fatalf("candidate accept has no payment credit: %v", err)
	}
	if _, err := service.Accept(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, candidate.ID); !errors.Is(err, repository.ErrCandidateNotOpen) {
		t.Errorf("second Accept() error = %v, want ErrCandidateNotOpen", err)
	}
}

func TestCandidateReject(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	tenant, _, expected, _, run, _, service := candidateFixture(t, repo)
	candidates, err := service.List(ctx, tenant, repository.ListCandidatesParams{RunID: &run.ID, Status: "open"})
	if err != nil {
		t.Fatalf("ListCandidates() error = %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("candidates = %d, want 1", len(candidates))
	}
	rejected, err := service.Reject(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, candidates[0].ID)
	if err != nil {
		t.Fatalf("Reject() error = %v", err)
	}
	if rejected.Status != domain.CandidateStatusRejected {
		t.Errorf("status = %q, want rejected", rejected.Status)
	}
	payment, err := repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if payment.AmountAllocatedMinor != 0 || payment.Status != domain.ExpectedPaymentStatusOpen {
		t.Errorf("reject changed payment: %+v", payment)
	}
}

func TestCandidateCrossTenantNotFound(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	_, _, _, _, _, _, service := candidateFixture(t, repo)
	other, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(other.ID)
	if _, err := service.Get(ctx, otherTenant, uuid.New()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetCandidate(cross-org) error = %v, want ErrNotFound", err)
	}
}
