package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/settlement"
)

type batchFixture struct {
	tenant     repository.Tenant
	account    domain.ProviderAccount
	service    *settlement.Service
	occurredAt time.Time
}

func newBatchFixture(t *testing.T, repo *repository.Repository) batchFixture {
	t.Helper()
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Batch Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	feeScheduleFixture(t, repo, tenant, account, domain.FeeTimingAtSettlement)
	return batchFixture{tenant: tenant, account: account, service: settlement.NewService(repo), occurredAt: time.Now().UTC()}
}

func batchEntry(t *testing.T, repo *repository.Repository, fixture batchFixture, entryType domain.FinancialEntryType, direction domain.FinancialDirection, amount int64) domain.FinancialEntry {
	t.Helper()
	entry, err := repo.CreateFinancialEntry(context.Background(), repository.CreateFinancialEntryParams{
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
		SourceKey:         "test:batch:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry(%s) error = %v", entryType, err)
	}
	return entry
}

func TestCreateSettlementBatchAndVerify(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBatchFixture(t, repo)
	payment := batchEntry(t, repo, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := batchEntry(t, repo, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 25_000)
	tax := batchEntry(t, repo, fixture, domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 2_750)

	result, err := fixture.service.CreateBatch(context.Background(), fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
		ProviderAccountID: fixture.account.ID,
		BatchRef:          "BATCH-1",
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
	if result.Exception != nil {
		t.Errorf("unexpected exception = %+v", result.Exception)
	}
	if result.Batch.NetMinor != 972_250 || len(result.Lines) != 3 {
		t.Errorf("batch = %+v lines=%d", result.Batch, len(result.Lines))
	}
	if _, err := fixture.service.VerifyBatch(context.Background(), fixture.tenant, result.Batch.ID); err != nil {
		t.Fatalf("VerifyBatch() error = %v", err)
	}
}

func TestSettlementBatchFeeDiscrepancy(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBatchFixture(t, repo)
	payment := batchEntry(t, repo, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := batchEntry(t, repo, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 27_500)
	tax := batchEntry(t, repo, fixture, domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 3_025)

	result, err := fixture.service.CreateBatch(context.Background(), fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
		ProviderAccountID: fixture.account.ID,
		BatchRef:          "BATCH-DISCREPANCY",
		PeriodStart:       fixture.occurredAt.AddDate(0, 0, -1),
		PeriodEnd:         fixture.occurredAt,
		Currency:          "IDR",
		GrossMinor:        1_000_000,
		FeeMinor:          27_500,
		TaxMinor:          3_025,
		NetMinor:          969_475,
		OccurredAt:        fixture.occurredAt,
		Lines: []settlement.BatchLineInput{
			{FinancialEntryID: payment.ID, AmountMinor: 1_000_000, Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn},
			{FinancialEntryID: fee.ID, AmountMinor: 27_500, Type: domain.SettlementLineFeeDebit, Direction: domain.FinancialDirectionOut},
			{FinancialEntryID: tax.ID, AmountMinor: 3_025, Type: domain.SettlementLineTaxDebit, Direction: domain.FinancialDirectionOut},
		},
	})
	if err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if result.Exception == nil {
		t.Fatal("fee discrepancy exception missing")
	}
	if result.Exception.ReasonCode != "FEE_DISCREPANCY" || result.Exception.Layer != domain.ExceptionLayerSettlement {
		t.Errorf("exception = %+v", result.Exception)
	}
	if result.Exception.AmountMinor == nil || *result.Exception.AmountMinor != 2_500 {
		t.Errorf("variance = %v, want 2500", result.Exception.AmountMinor)
	}
}

func TestSettlementBatchRoundingAndCarryForward(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBatchFixture(t, repo)
	payment := batchEntry(t, repo, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := batchEntry(t, repo, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 25_000)
	tax := batchEntry(t, repo, fixture, domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 2_750)

	result, err := fixture.service.CreateBatch(context.Background(), fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
		ProviderAccountID: fixture.account.ID,
		PeriodStart:       fixture.occurredAt.AddDate(0, 0, -1),
		PeriodEnd:         fixture.occurredAt,
		Currency:          "IDR",
		GrossMinor:        1_000_000,
		FeeMinor:          25_000,
		TaxMinor:          2_750,
		NetMinor:          972_251,
		CarryForwardMinor: -50_000,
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
	if result.RoundingEntry == nil || result.RoundingEntry.AmountMinor != 1 || result.RoundingEntry.Direction != domain.FinancialDirectionIn {
		t.Errorf("rounding entry = %+v", result.RoundingEntry)
	}
	if result.Batch.CarryForwardMinor != -50_000 {
		t.Errorf("carry forward = %d, want -50000", result.Batch.CarryForwardMinor)
	}
	if _, err := fixture.service.VerifyBatch(context.Background(), fixture.tenant, result.Batch.ID); err != nil {
		t.Fatalf("VerifyBatch() error = %v", err)
	}
}

func TestSettlementBatchNegativeNetAndCarryForward(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBatchFixture(t, repo)
	payment := batchEntry(t, repo, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 100_000)
	fee := batchEntry(t, repo, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 150_000)
	result, err := fixture.service.CreateBatch(context.Background(), fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
		ProviderAccountID: fixture.account.ID,
		PeriodStart:       fixture.occurredAt.AddDate(0, 0, -1),
		PeriodEnd:         fixture.occurredAt,
		Currency:          "IDR",
		GrossMinor:        100_000,
		FeeMinor:          150_000,
		TaxMinor:          0,
		NetMinor:          -50_000,
		CarryForwardMinor: -50_000,
		OccurredAt:        fixture.occurredAt,
		Lines: []settlement.BatchLineInput{
			{FinancialEntryID: payment.ID, AmountMinor: 100_000, Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn},
			{FinancialEntryID: fee.ID, AmountMinor: 150_000, Type: domain.SettlementLineFeeDebit, Direction: domain.FinancialDirectionOut},
		},
	})
	if err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if result.Batch.NetMinor != -50_000 || result.Batch.CarryForwardMinor != -50_000 {
		t.Errorf("batch = %+v", result.Batch)
	}
	if _, err := fixture.service.VerifyBatch(context.Background(), fixture.tenant, result.Batch.ID); err != nil {
		t.Fatalf("VerifyBatch() error = %v", err)
	}
	entries, err := repo.ListFinancialEntriesByRange(context.Background(), fixture.tenant, "IDR", gmtPlus7Date(fixture.occurredAt), gmtPlus7Date(fixture.occurredAt))
	if err != nil {
		t.Fatalf("ListFinancialEntriesByRange() error = %v", err)
	}
	for _, entry := range entries {
		if entry.SourceKey == "carry_forward" {
			t.Error("carry forward must not be recorded as financial entry")
		}
	}
}

func TestSettlementBatchRejectsLineMismatch(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBatchFixture(t, repo)
	payment := batchEntry(t, repo, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := batchEntry(t, repo, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 25_000)
	tax := batchEntry(t, repo, fixture, domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 2_750)
	_, err := fixture.service.CreateBatch(context.Background(), fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
		ProviderAccountID: fixture.account.ID,
		PeriodStart:       fixture.occurredAt.AddDate(0, 0, -1),
		PeriodEnd:         fixture.occurredAt,
		Currency:          "IDR",
		GrossMinor:        1_000_000,
		FeeMinor:          25_000,
		TaxMinor:          2_750,
		NetMinor:          972_250,
		OccurredAt:        fixture.occurredAt,
		Lines: []settlement.BatchLineInput{
			{FinancialEntryID: payment.ID, AmountMinor: 500_000, Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn},
			{FinancialEntryID: fee.ID, AmountMinor: 25_000, Type: domain.SettlementLineFeeDebit, Direction: domain.FinancialDirectionOut},
			{FinancialEntryID: tax.ID, AmountMinor: 2_750, Type: domain.SettlementLineTaxDebit, Direction: domain.FinancialDirectionOut},
		},
	})
	if !errors.Is(err, settlement.ErrBatchLineMismatch) {
		t.Errorf("CreateBatch() error = %v, want ErrBatchLineMismatch", err)
	}
}

func TestSettlementBatchRejectsLargeNetVariance(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBatchFixture(t, repo)
	payment := batchEntry(t, repo, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := batchEntry(t, repo, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 25_000)
	tax := batchEntry(t, repo, fixture, domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 2_750)
	_, err := fixture.service.CreateBatch(context.Background(), fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
		ProviderAccountID: fixture.account.ID,
		PeriodStart:       fixture.occurredAt.AddDate(0, 0, -1),
		PeriodEnd:         fixture.occurredAt,
		Currency:          "IDR",
		GrossMinor:        1_000_000,
		FeeMinor:          25_000,
		TaxMinor:          2_750,
		NetMinor:          970_000,
		OccurredAt:        fixture.occurredAt,
		Lines: []settlement.BatchLineInput{
			{FinancialEntryID: payment.ID, AmountMinor: 1_000_000, Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn},
			{FinancialEntryID: fee.ID, AmountMinor: 25_000, Type: domain.SettlementLineFeeDebit, Direction: domain.FinancialDirectionOut},
			{FinancialEntryID: tax.ID, AmountMinor: 2_750, Type: domain.SettlementLineTaxDebit, Direction: domain.FinancialDirectionOut},
		},
	})
	if !errors.Is(err, settlement.ErrBatchNetMismatch) {
		t.Errorf("CreateBatch() error = %v, want ErrBatchNetMismatch", err)
	}
}
