package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestCreatePayoutBetaOpensSuspense(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()

	payout, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		PayoutRef:         "PO-SUSPENSE-1",
		AmountMinor:       100_000,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreatePayout() error = %v", err)
	}
	if payout.AllocationStatus != domain.PayoutAllocationUnallocated || payout.UnallocatedAmountMinor != 100_000 {
		t.Errorf("payout allocation = %+v", payout)
	}
	var count int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM exception_cases WHERE organization_id = $1 AND type = 'unallocated_payout' AND entity_id = $2 AND status = 'open'`, fixture.tenant.OrganizationID(), payout.ID).Scan(&count); err != nil {
		t.Fatalf("query exception: %v", err)
	}
	if count != 1 {
		t.Errorf("open suspense exceptions = %d, want 1", count)
	}
}

func TestAllocatePayoutPartialAndFull(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payout := createBetaPayout(t, fixture, 100_000)
	transaction := payoutTransaction(t, fixture, 100_000)

	first, err := repo.AllocatePayout(ctx, repository.AllocatePayoutParams{
		Tenant:                fixture.tenant,
		PayoutID:              payout.ID,
		ProviderTransactionID: &transaction.ID,
		AmountMinor:           40_000,
		ActorType:             domain.AuditActorUser,
		ActorID:               testAuditInfo().ActorID,
		Audit:                 testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("AllocatePayout(first) error = %v", err)
	}
	if first.Payout.AllocationStatus != domain.PayoutAllocationPartiallyAllocated ||
		first.Payout.AllocatedAmountMinor != 40_000 ||
		first.Payout.UnallocatedAmountMinor != 60_000 {
		t.Errorf("payout after first allocation = %+v", first.Payout)
	}
	if first.Exception == nil || first.Exception.AmountMinor == nil || *first.Exception.AmountMinor != 60_000 {
		t.Errorf("exception = %+v, want 60000", first.Exception)
	}
	if _, err := repo.AllocatePayout(ctx, repository.AllocatePayoutParams{
		Tenant:                fixture.tenant,
		PayoutID:              payout.ID,
		ProviderTransactionID: &transaction.ID,
		AmountMinor:           70_000,
		ActorType:             domain.AuditActorUser,
		ActorID:               testAuditInfo().ActorID,
		Audit:                 testAuditInfo(),
	}); !errors.Is(err, repository.ErrOverAllocation) {
		t.Errorf("AllocatePayout(over) error = %v, want ErrOverAllocation", err)
	}

	second, err := repo.AllocatePayout(ctx, repository.AllocatePayoutParams{
		Tenant:                fixture.tenant,
		PayoutID:              payout.ID,
		ProviderTransactionID: &transaction.ID,
		AmountMinor:           20_000,
		ActorType:             domain.AuditActorUser,
		ActorID:               testAuditInfo().ActorID,
		Audit:                 testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("AllocatePayout(second) error = %v", err)
	}
	if second.Payout.AllocationStatus != domain.PayoutAllocationPartiallyAllocated ||
		second.Payout.AllocatedAmountMinor != 60_000 ||
		second.Payout.UnallocatedAmountMinor != 40_000 {
		t.Errorf("payout after second allocation = %+v", second.Payout)
	}

	final, err := repo.AllocatePayout(ctx, repository.AllocatePayoutParams{
		Tenant:                fixture.tenant,
		PayoutID:              payout.ID,
		ProviderTransactionID: &transaction.ID,
		AmountMinor:           40_000,
		ActorType:             domain.AuditActorUser,
		ActorID:               testAuditInfo().ActorID,
		Audit:                 testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("AllocatePayout(final) error = %v", err)
	}
	if final.Payout.AllocationStatus != domain.PayoutAllocationAllocated ||
		final.Payout.AllocatedAmountMinor != 100_000 ||
		final.Payout.UnallocatedAmountMinor != 0 {
		t.Errorf("payout after final allocation = %+v", final.Payout)
	}
	var open int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM exception_cases WHERE organization_id = $1 AND type = 'unallocated_payout' AND entity_id = $2 AND status = 'open'`, fixture.tenant.OrganizationID(), payout.ID).Scan(&open); err != nil {
		t.Fatalf("query exception: %v", err)
	}
	if open != 0 {
		t.Errorf("open suspense exceptions = %d, want 0", open)
	}
}

func TestAllocatePayoutRejectsTargetOverflow(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payout := createBetaPayout(t, fixture, 100_000)
	transaction := payoutTransaction(t, fixture, 30_000)
	if _, err := repo.AllocatePayout(ctx, repository.AllocatePayoutParams{
		Tenant:                fixture.tenant,
		PayoutID:              payout.ID,
		ProviderTransactionID: &transaction.ID,
		AmountMinor:           30_001,
		ActorType:             domain.AuditActorUser,
		ActorID:               testAuditInfo().ActorID,
		Audit:                 testAuditInfo(),
	}); !errors.Is(err, repository.ErrOverAllocation) {
		t.Errorf("AllocatePayout(target overflow) error = %v, want ErrOverAllocation", err)
	}
}

func TestAllocatePayoutConcurrentDoesNotOverAllocate(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payout := createBetaPayout(t, fixture, 100_000)
	transaction := payoutTransaction(t, fixture, 100_000)

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, err := repo.AllocatePayout(ctx, repository.AllocatePayoutParams{
				Tenant:                fixture.tenant,
				PayoutID:              payout.ID,
				ProviderTransactionID: &transaction.ID,
				AmountMinor:           60_000,
				ActorType:             domain.AuditActorUser,
				ActorID:               testAuditInfo().ActorID,
				Audit:                 testAuditInfo(),
			})
			results[index] = err
		}(i)
	}
	wg.Wait()

	success := 0
	over := 0
	for _, err := range results {
		switch {
		case err == nil:
			success++
		case errors.Is(err, repository.ErrOverAllocation):
			over++
		default:
			t.Fatalf("unexpected error = %v", err)
		}
	}
	if success != 1 || over != 1 {
		t.Errorf("success=%d over=%d, want 1/1", success, over)
	}
	loaded, err := repo.GetPayout(ctx, fixture.tenant, payout.ID)
	if err != nil {
		t.Fatalf("GetPayout() error = %v", err)
	}
	if loaded.AllocatedAmountMinor != 60_000 || loaded.UnallocatedAmountMinor != 40_000 {
		t.Errorf("payout = %+v, want 60000 allocated", loaded)
	}
}

func TestAllocatePayoutRejectsForeignTarget(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payout := createBetaPayout(t, fixture, 100_000)

	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	otherAccount := newProviderAccount(t, repo, otherTenant)
	otherTransaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                otherTenant,
		ProviderAccountID:     otherAccount.ID,
		ProviderTransactionID: "tx-" + uuid.NewString(),
		AmountMinor:           100_000,
		Currency:              "IDR",
		StatusRaw:             "paid",
		OccurredAt:            fixture.occurredAt,
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction(other) error = %v", err)
	}
	if _, err := repo.AllocatePayout(ctx, repository.AllocatePayoutParams{
		Tenant:                fixture.tenant,
		PayoutID:              payout.ID,
		ProviderTransactionID: &otherTransaction.ID,
		AmountMinor:           10_000,
		ActorType:             domain.AuditActorUser,
		ActorID:               testAuditInfo().ActorID,
		Audit:                 testAuditInfo(),
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("AllocatePayout(foreign target) error = %v, want ErrNotFound", err)
	}
}

func createBetaPayout(t *testing.T, fixture payoutFixture, amount int64) domain.Payout {
	t.Helper()
	payout, err := fixture.repo.CreatePayout(context.Background(), repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		PayoutRef:         "PO-BETA-" + uuid.NewString(),
		AmountMinor:       amount,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreatePayout(beta) error = %v", err)
	}
	return payout
}

func payoutTransaction(t *testing.T, fixture payoutFixture, amount int64) domain.ProviderTransaction {
	t.Helper()
	transaction, err := fixture.repo.CreateProviderTransaction(context.Background(), repository.CreateProviderTransactionParams{
		Tenant:                fixture.tenant,
		ProviderAccountID:     fixture.account.ID,
		ProviderTransactionID: "tx-" + uuid.NewString(),
		AmountMinor:           amount,
		Currency:              "IDR",
		StatusRaw:             "paid",
		OccurredAt:            fixture.occurredAt,
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	return transaction
}
