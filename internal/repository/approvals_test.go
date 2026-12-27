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

func manualMatchFixture(t *testing.T, repo *repository.Repository, threshold int64) (*matching.ManualService, repository.Tenant, domain.ExpectedPayment, domain.ProviderTransaction) {
	t.Helper()
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Manual Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		ExpectedAmountMinor: 1_000_000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}
	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		ProviderTransactionID: "tx-" + uuid.NewString(),
		AmountMinor:           1_000_000,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	return matching.NewManualService(repo, threshold), tenant, expected, transaction
}

func TestManualMatchAboveThresholdPendingUntilApproved(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	service, tenant, expected, transaction := manualMatchFixture(t, repo, 500_000)

	result, err := service.CreateManualMatch(ctx, tenant, matching.AuditInfo{
		ActorType: domain.AuditActorUser,
		ActorID:   testAuditInfo().ActorID,
	}, matching.CreateManualMatchInput{
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           1_000_000,
		Reason:                "bukti bank cocok",
	})
	if err != nil {
		t.Fatalf("CreateManualMatch() error = %v", err)
	}
	if result.Approval == nil {
		t.Fatal("approval is nil")
	}
	if result.Allocation.Status != domain.AllocationStatusPendingApproval {
		t.Fatalf("allocation status = %q, want pending_approval", result.Allocation.Status)
	}
	if _, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, "allocation:"+result.Allocation.ID.String()+":payment_credit"); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("pending allocation created financial entry: %v", err)
	}
	payment, err := repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if payment.AmountAllocatedMinor != 0 || payment.Status != domain.ExpectedPaymentStatusOpen {
		t.Errorf("pending allocation changed expected payment: %+v", payment)
	}
	tx, err := repo.GetProviderTransaction(ctx, tenant, transaction.ID)
	if err != nil {
		t.Fatalf("GetProviderTransaction() error = %v", err)
	}
	if tx.ReconciliationStatus != domain.ReconciliationStatusUnmatched {
		t.Errorf("pending allocation changed transaction: %q", tx.ReconciliationStatus)
	}

	decided, err := service.DecideApproval(ctx, tenant, matching.AuditInfo{
		ActorType: domain.AuditActorUser,
		ActorID:   testAuditInfo().ActorID,
	}, matching.DecideApprovalInput{ApprovalID: result.Approval.ID, Approve: true, Note: "ok"})
	if err != nil {
		t.Fatalf("DecideApproval() error = %v", err)
	}
	if decided.Approval.Status != domain.ApprovalStatusApproved || decided.Allocation.Status != domain.AllocationStatusActive {
		t.Errorf("decided = %+v", decided)
	}
	payment, err = repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if payment.Status != domain.ExpectedPaymentStatusPaid || payment.AmountAllocatedMinor != 1_000_000 {
		t.Errorf("approved allocation not applied: %+v", payment)
	}
	credit, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, "allocation:"+result.Allocation.ID.String()+":payment_credit")
	if err != nil {
		t.Fatalf("approved allocation has no payment credit: %v", err)
	}
	if credit.EntryType != domain.FinancialEntryPaymentCredit || credit.AmountMinor != 1_000_000 {
		t.Errorf("credit = %+v", credit)
	}
	tx, err = repo.GetProviderTransaction(ctx, tenant, transaction.ID)
	if err != nil {
		t.Fatalf("GetProviderTransaction() error = %v", err)
	}
	if tx.ReconciliationStatus != domain.ReconciliationStatusMatched {
		t.Errorf("transaction reconciliation = %q, want matched", tx.ReconciliationStatus)
	}

	if _, err := service.DecideApproval(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, matching.DecideApprovalInput{ApprovalID: result.Approval.ID, Approve: true}); !errors.Is(err, repository.ErrApprovalDecided) {
		t.Errorf("second DecideApproval() error = %v, want ErrApprovalDecided", err)
	}
}

func TestManualMatchBelowThresholdActive(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	service, tenant, expected, transaction := manualMatchFixture(t, repo, 2_000_000)

	result, err := service.CreateManualMatch(ctx, tenant, matching.AuditInfo{
		ActorType: domain.AuditActorUser,
		ActorID:   testAuditInfo().ActorID,
	}, matching.CreateManualMatchInput{
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           1_000_000,
		Reason:                "cocok",
	})
	if err != nil {
		t.Fatalf("CreateManualMatch() error = %v", err)
	}
	if result.Approval != nil {
		t.Fatal("approval should be nil below threshold")
	}
	if result.Allocation.Status != domain.AllocationStatusActive {
		t.Errorf("status = %q, want active", result.Allocation.Status)
	}
	payment, err := repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if payment.Status != domain.ExpectedPaymentStatusPaid {
		t.Errorf("status = %q, want paid", payment.Status)
	}
	if _, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, "allocation:"+result.Allocation.ID.String()+":payment_credit"); err != nil {
		t.Fatalf("active manual allocation has no payment credit: %v", err)
	}
}

func TestManualMatchRejectHasNoEffect(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	service, tenant, expected, transaction := manualMatchFixture(t, repo, 500_000)

	result, err := service.CreateManualMatch(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, matching.CreateManualMatchInput{
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           1_000_000,
		Reason:                "perlu review",
	})
	if err != nil {
		t.Fatalf("CreateManualMatch() error = %v", err)
	}
	decided, err := service.DecideApproval(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, matching.DecideApprovalInput{ApprovalID: result.Approval.ID, Approve: false})
	if err != nil {
		t.Fatalf("DecideApproval(reject) error = %v", err)
	}
	if decided.Approval.Status != domain.ApprovalStatusRejected || decided.Allocation.Status != domain.AllocationStatusRejected {
		t.Errorf("decided = %+v", decided)
	}
	payment, err := repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if payment.AmountAllocatedMinor != 0 || payment.Status != domain.ExpectedPaymentStatusOpen {
		t.Errorf("rejected allocation changed expected payment: %+v", payment)
	}
	if _, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, "allocation:"+result.Allocation.ID.String()+":payment_credit"); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("rejected allocation created financial entry: %v", err)
	}
}

func TestDecideApprovalConcurrentOnlyOnce(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	service, tenant, expected, transaction := manualMatchFixture(t, repo, 500_000)
	result, err := service.CreateManualMatch(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, matching.CreateManualMatchInput{
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           1_000_000,
		Reason:                "concurrent approval",
	})
	if err != nil {
		t.Fatalf("CreateManualMatch() error = %v", err)
	}

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for index := range errs {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, errs[index] = service.DecideApproval(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, matching.DecideApprovalInput{ApprovalID: result.Approval.ID, Approve: true})
		}(index)
	}
	wg.Wait()
	success := 0
	for _, err := range errs {
		if err == nil {
			success++
			continue
		}
		if !errors.Is(err, repository.ErrApprovalDecided) {
			t.Errorf("unexpected error = %v", err)
		}
	}
	if success != 1 {
		t.Errorf("success = %d, want 1", success)
	}
	payment, err := repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if payment.AmountAllocatedMinor != 1_000_000 {
		t.Errorf("allocated = %d, want 1000000", payment.AmountAllocatedMinor)
	}
}

func TestManualMatchCrossTenantApprovalNotFound(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	service, tenant, expected, transaction := manualMatchFixture(t, repo, 500_000)
	result, err := service.CreateManualMatch(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, matching.CreateManualMatchInput{
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           1_000_000,
		Reason:                "review",
	})
	if err != nil {
		t.Fatalf("CreateManualMatch() error = %v", err)
	}
	other, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(other.ID)
	_, err = service.DecideApproval(ctx, otherTenant, matching.AuditInfo{ActorType: domain.AuditActorUser, ActorID: testAuditInfo().ActorID}, matching.DecideApprovalInput{ApprovalID: result.Approval.ID, Approve: true})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("cross-tenant DecideApproval() error = %v, want ErrNotFound", err)
	}
}
