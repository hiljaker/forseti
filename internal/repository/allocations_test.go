package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func allocationFixture(t *testing.T, repo *repository.Repository, tenant repository.Tenant, account domain.ProviderAccount, expectedAmount, transactionAmount int64) (domain.ExpectedPayment, domain.ProviderTransaction) {
	t.Helper()
	ctx := context.Background()
	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		ExpectedAmountMinor: expectedAmount,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}
	attempt, err := repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenant,
		ExpectedPaymentID:    expected.ID,
		AttemptRef:           "attempt-" + uuid.NewString(),
		PaymentMethod:        "va",
		RequestedAmountMinor: transactionAmount,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("CreatePaymentAttempt() error = %v", err)
	}
	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		PaymentAttemptID:      &attempt.ID,
		ProviderTransactionID: "tx-" + uuid.NewString(),
		AmountMinor:           transactionAmount,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	return expected, transaction
}

func createTransactionForExpected(t *testing.T, repo *repository.Repository, tenant repository.Tenant, account domain.ProviderAccount, expectedID uuid.UUID, amount int64) domain.ProviderTransaction {
	t.Helper()
	ctx := context.Background()
	attempt, err := repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenant,
		ExpectedPaymentID:    expectedID,
		AttemptRef:           "attempt-" + uuid.NewString(),
		PaymentMethod:        "qris",
		RequestedAmountMinor: amount,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("CreatePaymentAttempt() error = %v", err)
	}
	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		PaymentAttemptID:      &attempt.ID,
		ProviderTransactionID: "tx-" + uuid.NewString(),
		AmountMinor:           amount,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	return transaction
}

func allocationParams(tenant repository.Tenant, expected domain.ExpectedPayment, transaction domain.ProviderTransaction, amount int64) repository.CreateAllocationWithConstraintsParams {
	return repository.CreateAllocationWithConstraintsParams{
		Tenant:                tenant,
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           amount,
		Evidence:              []byte(`{"reference":"ORD-1"}`),
		ActorType:             domain.ActorTypeSystem,
		Status:                domain.AllocationStatusActive,
		Audit:                 testAuditInfo(),
	}
}

func TestAllocationPartialAndPaid(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Allocation Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	expected, transaction := allocationFixture(t, repo, tenant, account, 1000000, 1000000)
	secondTransaction := createTransactionForExpected(t, repo, tenant, account, expected.ID, 1000000)

	first, err := repo.CreateAllocationWithConstraints(ctx, allocationParams(tenant, expected, transaction, 400000))
	if err != nil {
		t.Fatalf("CreateAllocation(first) error = %v", err)
	}
	if first.ExpectedPayment.Status != domain.ExpectedPaymentStatusPartiallyPaid {
		t.Errorf("expected status = %q, want partially_paid", first.ExpectedPayment.Status)
	}
	if first.ExpectedPayment.AmountAllocatedMinor != 400000 {
		t.Errorf("allocated = %d, want 400000", first.ExpectedPayment.AmountAllocatedMinor)
	}
	if first.Transaction.ReconciliationStatus != domain.ReconciliationStatusPartiallyMatched {
		t.Errorf("transaction reconciliation = %q, want partially_matched", first.Transaction.ReconciliationStatus)
	}

	second, err := repo.CreateAllocationWithConstraints(ctx, allocationParams(tenant, expected, secondTransaction, 600000))
	if err != nil {
		t.Fatalf("CreateAllocation(second) error = %v", err)
	}
	if second.ExpectedPayment.Status != domain.ExpectedPaymentStatusPaid {
		t.Errorf("expected status = %q, want paid", second.ExpectedPayment.Status)
	}
	if second.ExpectedPayment.AmountUnallocatedMinor != 0 {
		t.Errorf("unallocated = %d, want 0", second.ExpectedPayment.AmountUnallocatedMinor)
	}
}

func TestAllocationOverpaymentException(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Overpay Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	expected, transaction := allocationFixture(t, repo, tenant, account, 1000000, 2000000)

	if _, err := repo.CreateAllocationWithConstraints(ctx, allocationParams(tenant, expected, transaction, 600000)); err != nil {
		t.Fatalf("CreateAllocation(first) error = %v", err)
	}
	result, err := repo.CreateAllocationWithConstraints(ctx, allocationParams(tenant, expected, transaction, 600000))
	var overpayment *repository.OverpaymentError
	if !errors.As(err, &overpayment) {
		t.Fatalf("error = %v, want OverpaymentError", err)
	}
	if result.Exception == nil {
		t.Fatal("result.Exception is nil")
	}
	exception, err := repo.GetExceptionCase(ctx, tenant, result.Exception.ID)
	if err != nil {
		t.Fatalf("GetExceptionCase() error = %v", err)
	}
	if exception.ReasonCode != "OVERPAYMENT" || exception.Status != domain.ExceptionStatusOpen {
		t.Errorf("exception = %+v", exception)
	}
	if exception.AmountMinor == nil || *exception.AmountMinor != 200000 {
		t.Errorf("exception amount = %v, want 200000", exception.AmountMinor)
	}

	var allocationCount int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM allocations WHERE organization_id = $1 AND expected_payment_id = $2`, org.ID, expected.ID).Scan(&allocationCount); err != nil {
		t.Fatalf("count allocations: %v", err)
	}
	if allocationCount != 1 {
		t.Errorf("allocations = %d, want 1", allocationCount)
	}

	expected, err = repo.GetExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("GetExpectedPayment() error = %v", err)
	}
	if expected.Status != domain.ExpectedPaymentStatusPartiallyPaid {
		t.Errorf("expected status = %q, want partially_paid", expected.Status)
	}
}

func TestAllocationOverTransaction(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Over Tx Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	expected, transaction := allocationFixture(t, repo, tenant, account, 2000000, 1000000)

	_, err = repo.CreateAllocationWithConstraints(ctx, allocationParams(tenant, expected, transaction, 1100000))
	if !errors.Is(err, repository.ErrOverAllocation) {
		t.Errorf("error = %v, want ErrOverAllocation", err)
	}
	var count int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM allocations WHERE organization_id = $1`, org.ID).Scan(&count); err != nil {
		t.Fatalf("count allocations: %v", err)
	}
	if count != 0 {
		t.Errorf("allocations = %d, want 0", count)
	}
}

func TestAllocationConcurrent(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Concurrent Alloc", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	expected, transaction := allocationFixture(t, repo, tenant, account, 1000000, 2000000)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, errs[index] = repo.CreateAllocationWithConstraints(ctx, allocationParams(tenant, expected, transaction, 600000))
		}(i)
	}
	wg.Wait()

	success := 0
	failure := 0
	for _, err := range errs {
		if err == nil {
			success++
		} else {
			failure++
		}
	}
	if success != 1 || failure != 1 {
		t.Errorf("success = %d, failure = %d, want 1/1; errors=%v", success, failure, errs)
	}
	var count int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM allocations WHERE organization_id = $1 AND expected_payment_id = $2`, org.ID, expected.ID).Scan(&count); err != nil {
		t.Fatalf("count allocations: %v", err)
	}
	if count != 1 {
		t.Errorf("allocations = %d, want 1", count)
	}
}
