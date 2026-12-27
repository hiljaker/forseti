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
	"github.com/hiljaker/forsetti/internal/settlement"
)

type payoutFixture struct {
	repo       *repository.Repository
	tenant     repository.Tenant
	account    domain.ProviderAccount
	bank       domain.BankAccount
	occurredAt time.Time
}

func newPayoutFixture(t *testing.T, repo *repository.Repository) payoutFixture {
	t.Helper()
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Payout Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	bank, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank Payout",
		AccountNumberMasked: "****4242",
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}
	return payoutFixture{repo: repo, tenant: tenant, account: account, bank: bank, occurredAt: time.Now().UTC()}
}

func TestCreatePayoutAlphaLinksReserveAndLedger(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()

	payout := createAlphaPayout(t, fixture, 922_250)
	if payout.AmountMinor != 922_250 {
		t.Errorf("amount = %d, want 922250", payout.AmountMinor)
	}
	if payout.Status != domain.PayoutStatusExpected || payout.AllocationStatus != domain.PayoutAllocationAllocated {
		t.Errorf("payout status/allocation = %s/%s", payout.Status, payout.AllocationStatus)
	}
	if payout.UnallocatedAmountMinor != 0 || payout.AllocatedAmountMinor != payout.AmountMinor {
		t.Errorf("allocation = %d/%d", payout.AllocatedAmountMinor, payout.UnallocatedAmountMinor)
	}
	allocations, err := repo.ListPayoutAllocations(ctx, fixture.tenant, payout.ID)
	if err != nil {
		t.Fatalf("ListPayoutAllocations() error = %v", err)
	}
	if len(allocations) != 1 || allocations[0].SettlementBatchID == nil || *allocations[0].SettlementBatchID != *payout.SettlementBatchID {
		t.Errorf("allocations = %+v, want one batch allocation", allocations)
	}
	if payout.SettlementBatchID == nil {
		t.Fatal("settlement_batch_id is nil")
	}

	entry, err := repo.GetFinancialEntry(ctx, fixture.tenant, payout.FinancialEntryID)
	if err != nil {
		t.Fatalf("GetFinancialEntry() error = %v", err)
	}
	if entry.EntryType != domain.FinancialEntryPayoutDebit || entry.AmountMinor != payout.AmountMinor {
		t.Errorf("entry = %+v, want payout_debit %d", entry, payout.AmountMinor)
	}
	if entry.SourceKey != "payout:"+payout.ID.String() {
		t.Errorf("source_key = %q", entry.SourceKey)
	}

	movements, err := repo.ListReserveMovements(ctx, repository.ListReserveMovementsParams{
		Tenant: fixture.tenant,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("ListReserveMovements() error = %v", err)
	}
	if len(movements) != 1 {
		t.Fatalf("movements = %d, want 1 hold", len(movements))
	}
	if movements[0].PayoutID == nil || *movements[0].PayoutID != payout.ID {
		t.Errorf("hold payout_id = %+v, want %s", movements[0].PayoutID, payout.ID)
	}

	if _, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		SettlementBatchID: payout.SettlementBatchID,
		PayoutRef:         "PO-ALPHA-2-" + uuid.NewString(),
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceReport,
		Audit:             testAuditInfo(),
	}); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("CreatePayout(duplicate batch) error = %v, want ErrConflict", err)
	}
}

func TestCreatePayoutBetaWithoutBatch(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()

	payout, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		PayoutRef:         "PO-BETA-1",
		AmountMinor:       150_000,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreatePayout() error = %v", err)
	}
	if payout.SettlementBatchID != nil {
		t.Errorf("settlement_batch_id = %v, want nil", payout.SettlementBatchID)
	}
	if payout.AmountMinor != 150_000 || payout.UnallocatedAmountMinor != 150_000 {
		t.Errorf("payout = %+v", payout)
	}
	entry, err := repo.GetFinancialEntry(ctx, fixture.tenant, payout.FinancialEntryID)
	if err != nil {
		t.Fatalf("GetFinancialEntry() error = %v", err)
	}
	if entry.AmountMinor != 150_000 {
		t.Errorf("entry amount = %d, want 150000", entry.AmountMinor)
	}
}

func TestCreatePayoutRejectsForeignBankAccount(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()

	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	otherBank, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              otherTenant,
		BankName:            "Other Bank",
		AccountNumberMasked: "****0000",
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount(other) error = %v", err)
	}

	if _, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     otherBank.ID,
		PayoutRef:         "PO-X",
		AmountMinor:       1_000,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("CreatePayout(foreign bank) error = %v, want ErrNotFound", err)
	}
}

func TestCreatePayoutIdempotent(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	build := func(domain.Payout) (int, []byte) { return 201, []byte(`{"ok":true}`) }

	params := repository.CreatePayoutIdempotentParams{
		CreatePayoutParams: repository.CreatePayoutParams{
			Tenant:            fixture.tenant,
			ProviderAccountID: fixture.account.ID,
			BankAccountID:     fixture.bank.ID,
			PayoutRef:         "PO-IDEM-1",
			AmountMinor:       10_000,
			Currency:          "IDR",
			OccurredAt:        fixture.occurredAt,
			Source:            domain.FinancialEntrySourceManual,
			Audit:             testAuditInfo(),
		},
		Key:           "idem-key-1",
		RequestHash:   "hash-1",
		ExpiresAt:     time.Now().Add(time.Hour),
		BuildResponse: build,
	}
	first, err := repo.CreatePayoutIdempotent(ctx, params)
	if err != nil {
		t.Fatalf("CreatePayoutIdempotent(first) error = %v", err)
	}
	if first.Replayed || first.Payout.ID == uuid.Nil {
		t.Fatalf("first = %+v", first)
	}
	second, err := repo.CreatePayoutIdempotent(ctx, params)
	if err != nil {
		t.Fatalf("CreatePayoutIdempotent(second) error = %v", err)
	}
	if !second.Replayed || second.Payout.ID != uuid.Nil || !json.Valid(second.Body) {
		t.Errorf("second = %+v, want replay", second)
	}
	params.RequestHash = "hash-2"
	if _, err := repo.CreatePayoutIdempotent(ctx, params); !errors.Is(err, repository.ErrIdempotencyConflict) {
		t.Errorf("CreatePayoutIdempotent(different hash) error = %v, want ErrIdempotencyConflict", err)
	}
}

func TestUpdatePayoutStatusLifecycle(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()

	payout, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		PayoutRef:         "PO-STATUS-1",
		AmountMinor:       20_000,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreatePayout() error = %v", err)
	}
	if _, err := repo.UpdatePayoutStatus(ctx, repository.UpdatePayoutStatusParams{
		Tenant: fixture.tenant,
		ID:     payout.ID,
		Status: domain.PayoutStatusPaidOut,
		Audit:  testAuditInfo(),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("UpdatePayoutStatus(expected->paid_out) error = %v, want ErrInvalidReference", err)
	}
	initiated, err := repo.UpdatePayoutStatus(ctx, repository.UpdatePayoutStatusParams{
		Tenant: fixture.tenant,
		ID:     payout.ID,
		Status: domain.PayoutStatusInitiated,
		Audit:  testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("UpdatePayoutStatus(initiated) error = %v", err)
	}
	if initiated.Status != domain.PayoutStatusInitiated {
		t.Errorf("status = %s", initiated.Status)
	}
	paid, err := repo.UpdatePayoutStatus(ctx, repository.UpdatePayoutStatusParams{
		Tenant: fixture.tenant,
		ID:     payout.ID,
		Status: domain.PayoutStatusPaidOut,
		Audit:  testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("UpdatePayoutStatus(paid_out) error = %v", err)
	}
	if paid.PaidAt == nil {
		t.Error("paid_at is nil")
	}

	events, err := repo.ListAuditEventsByEntity(ctx, fixture.tenant, "payout", payout.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 3 {
		t.Errorf("audit events = %d, want 3", len(events))
	}
	for _, event := range events {
		if len(event.After) > 0 && !json.Valid(event.After) {
			t.Errorf("invalid audit after: %s", event.After)
		}
	}
}

func TestCreatePayoutRejectsNegativeFormula(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	createPayoutReservePolicy(t, fixture)
	payment := payoutBatchEntry(t, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := payoutBatchEntry(t, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 1_000_000)
	result, err := settlement.NewService(repo).CreateBatch(ctx, fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
		ProviderAccountID: fixture.account.ID,
		BatchRef:          "BATCH-NEG-" + uuid.NewString(),
		PeriodStart:       fixture.occurredAt.AddDate(0, 0, -1),
		PeriodEnd:         fixture.occurredAt,
		Currency:          "IDR",
		GrossMinor:        1_000_000,
		FeeMinor:          1_000_000,
		NetMinor:          0,
		OccurredAt:        fixture.occurredAt,
		Lines: []settlement.BatchLineInput{
			{FinancialEntryID: payment.ID, AmountMinor: 1_000_000, Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn},
			{FinancialEntryID: fee.ID, AmountMinor: 1_000_000, Type: domain.SettlementLineFeeDebit, Direction: domain.FinancialDirectionOut},
		},
	})
	if err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if result.ReserveHold == nil {
		t.Fatal("reserve hold is nil")
	}
	if _, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		SettlementBatchID: &result.Batch.ID,
		PayoutRef:         "PO-NEG-1",
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceReport,
		Audit:             testAuditInfo(),
	}); !errors.Is(err, repository.ErrNegativePayout) {
		t.Errorf("CreatePayout(negative) error = %v, want ErrNegativePayout", err)
	}
}

func createAlphaPayout(t *testing.T, fixture payoutFixture, expectedAmount int64) domain.Payout {
	t.Helper()
	ctx := context.Background()
	createPayoutReservePolicy(t, fixture)
	payment := payoutBatchEntry(t, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := payoutBatchEntry(t, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 25_000)
	tax := payoutBatchEntry(t, fixture, domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 2_750)
	result, err := settlement.NewService(fixture.repo).CreateBatch(ctx, fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
		ProviderAccountID: fixture.account.ID,
		BatchRef:          "BATCH-ALPHA-" + uuid.NewString(),
		PeriodStart:       fixture.occurredAt.AddDate(0, 0, -1),
		PeriodEnd:         fixture.occurredAt,
		Currency:          "IDR",
		GrossMinor:        1_000_000,
		FeeMinor:          25_000,
		TaxMinor:          2_750,
		NetMinor:          972_250,
		OccurredAt:        fixture.occurredAt,
		Lines: []settlement.BatchLineInput{
			{FinancialEntryID: payment.ID, AmountMinor: 1_000_000, Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn},
			{FinancialEntryID: fee.ID, AmountMinor: 25_000, Type: domain.SettlementLineFeeDebit, Direction: domain.FinancialDirectionOut},
			{FinancialEntryID: tax.ID, AmountMinor: 2_750, Type: domain.SettlementLineTaxDebit, Direction: domain.FinancialDirectionOut},
		},
	})
	if err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if result.ReserveHold == nil || result.ReserveHold.AmountMinor != 50_000 {
		t.Fatalf("reserve hold = %+v, want 50000", result.ReserveHold)
	}
	payout, err := fixture.repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		SettlementBatchID: &result.Batch.ID,
		PayoutRef:         "PO-ALPHA-" + uuid.NewString(),
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceReport,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreatePayout() error = %v", err)
	}
	if payout.AmountMinor != expectedAmount {
		t.Fatalf("payout amount = %d, want %d", payout.AmountMinor, expectedAmount)
	}
	return payout
}

func createPayoutReservePolicy(t *testing.T, fixture payoutFixture) {
	t.Helper()
	_, err := fixture.repo.CreateReservePolicy(context.Background(), repository.CreateReservePolicyParams{
		Tenant:               fixture.tenant,
		ProviderAccountID:    fixture.account.ID,
		Basis:                domain.ReserveBasisGross,
		Rate:                 domain.Rate("0.0500"),
		ReleaseDelayDays:     90,
		ReleaseFrequency:     domain.ReleaseFrequencyMonthly,
		MinimumBalanceMinor:  0,
		AllowedNegativeMinor: 0,
		EffectiveFrom:        fixture.occurredAt.AddDate(0, 0, -30),
		Audit:                testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy() error = %v", err)
	}
}

func payoutBatchEntry(t *testing.T, fixture payoutFixture, entryType domain.FinancialEntryType, direction domain.FinancialDirection, amount int64) domain.FinancialEntry {
	t.Helper()
	entry, err := fixture.repo.CreateFinancialEntry(context.Background(), repository.CreateFinancialEntryParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		EntryType:         entryType,
		Direction:         direction,
		AmountMinor:       amount,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		EffectiveDate:     fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         "test:payout:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry() error = %v", err)
	}
	return entry
}
