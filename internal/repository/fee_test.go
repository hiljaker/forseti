package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/settlement"
)

func feeScheduleFixture(t *testing.T, repo *repository.Repository, tenant repository.Tenant, account domain.ProviderAccount, timing domain.FeeTiming) domain.FeeSchedule {
	t.Helper()
	ctx := context.Background()
	schedule, err := repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Percentage:        domain.Rate("0.0250"),
		FixedFeeMinor:     0,
		VATRate:           domain.Rate("0.1100"),
		WithholdingRate:   domain.Rate("0.0000"),
		WithholdingBasis:  domain.WithholdingBasisGross,
		FeeTiming:         timing,
		FeeToleranceMinor: 100,
		EffectiveFrom:     time.Now().UTC().AddDate(0, 0, -1),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateFeeSchedule() error = %v", err)
	}
	return schedule
}

func feeTransaction(t *testing.T, repo *repository.Repository, tenant repository.Tenant, account domain.ProviderAccount) domain.ProviderTransaction {
	t.Helper()
	transaction, err := repo.CreateProviderTransaction(context.Background(), repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		ProviderTransactionID: "tx-fee-" + uuid.NewString(),
		AmountMinor:           1_000_000,
		Currency:              "IDR",
		StatusRaw:             "SETTLED",
		SettlementStatus:      domain.SettlementStatusSettled,
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	return transaction
}

func TestApplyFeeAtSettlementIdempotent(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Fee Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	schedule := feeScheduleFixture(t, repo, tenant, account, domain.FeeTimingAtSettlement)
	transaction := feeTransaction(t, repo, tenant, account)
	service := settlement.NewService(repo)
	occurredAt := time.Now().UTC()

	if err := service.ApplyFeeAtSettlement(ctx, tenant, account.ID, transaction.ID, 1_000_000, "IDR", occurredAt); err != nil {
		t.Fatalf("ApplyFeeAtSettlement() error = %v", err)
	}
	sourceKey := "fee:" + transaction.ID.String() + ":" + schedule.ID.String() + ":fee_debit"
	entry, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, sourceKey)
	if err != nil {
		t.Fatalf("GetFinancialEntryBySourceKey() error = %v", err)
	}
	if entry.EntryType != domain.FinancialEntryFeeDebit || entry.AmountMinor != 25_000 {
		t.Errorf("entry = %+v", entry)
	}
	vatKey := "tax:" + transaction.ID.String() + ":" + schedule.ID.String() + ":vat_on_fee"
	vat, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, vatKey)
	if err != nil {
		t.Fatalf("VAT entry missing: %v", err)
	}
	if vat.EntryType != domain.FinancialEntryTaxDebit || vat.AmountMinor != 2_750 {
		t.Errorf("VAT entry = %+v", vat)
	}
	pphKey := "tax:" + transaction.ID.String() + ":" + schedule.ID.String() + ":withholding_tax"
	if _, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, pphKey); err == nil {
		t.Error("PPh entry created for zero rate")
	}
	if err := service.ApplyFeeAtSettlement(ctx, tenant, account.ID, transaction.ID, 1_000_000, "IDR", occurredAt); err != nil {
		t.Fatalf("second ApplyFeeAtSettlement() error = %v", err)
	}
	entries, err := repo.ListFinancialEntriesByRange(ctx, tenant, "IDR", gmtPlus7Date(occurredAt), gmtPlus7Date(occurredAt))
	if err != nil {
		t.Fatalf("ListFinancialEntriesByRange() error = %v", err)
	}
	count := 0
	for _, item := range entries {
		if item.EntryType == domain.FinancialEntryFeeDebit {
			count++
		}
	}
	if count != 1 {
		t.Errorf("fee entries = %d, want 1", count)
	}
}

func TestApplyFeeProducesNetSettlement(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Net Fee Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	feeScheduleFixture(t, repo, tenant, account, domain.FeeTimingAtSettlement)
	transaction := feeTransaction(t, repo, tenant, account)
	occurredAt := time.Now().UTC()
	service := settlement.NewService(repo)
	if err := service.ApplyFeeAtSettlement(ctx, tenant, account.ID, transaction.ID, 1_000_000, "IDR", occurredAt); err != nil {
		t.Fatalf("ApplyFeeAtSettlement() error = %v", err)
	}
	if _, err := repo.CreateFinancialEntryIfAbsent(ctx, repository.CreateFinancialEntryParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		ProviderTransactionID: &transaction.ID,
		EntryType:             domain.FinancialEntryPaymentCredit,
		Direction:             domain.FinancialDirectionIn,
		AmountMinor:           1_000_000,
		Currency:              "IDR",
		OccurredAt:            occurredAt,
		EffectiveDate:         gmtPlus7Date(occurredAt),
		Source:                domain.FinancialEntrySourceProvider,
		Status:                domain.FinancialEntryStatusActive,
		SourceKey:             "test:gross:" + transaction.ID.String(),
	}); err != nil {
		t.Fatalf("CreateFinancialEntry(gross) error = %v", err)
	}
	net, err := service.Net(ctx, tenant, "IDR", occurredAt, occurredAt)
	if err != nil {
		t.Fatalf("Net() error = %v", err)
	}
	if net.Net != 972_250 {
		t.Errorf("net = %d, want 972250; breakdown=%+v", net.Net, net)
	}
}

func TestApplyFeeCreatesWithholdingTax(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "PPh Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	schedule, err := repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Percentage:        domain.Rate("0.0250"),
		VATRate:           domain.Rate("0.1100"),
		WithholdingRate:   domain.Rate("0.0200"),
		WithholdingBasis:  domain.WithholdingBasisGross,
		FeeTiming:         domain.FeeTimingAtSettlement,
		EffectiveFrom:     time.Now().UTC().AddDate(0, 0, -1),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateFeeSchedule() error = %v", err)
	}
	transaction := feeTransaction(t, repo, tenant, account)
	occurredAt := time.Now().UTC()
	if err := settlement.NewService(repo).ApplyFeeAtSettlement(ctx, tenant, account.ID, transaction.ID, 1_000_000, "IDR", occurredAt); err != nil {
		t.Fatalf("ApplyFeeAtSettlement() error = %v", err)
	}
	pphKey := "tax:" + transaction.ID.String() + ":" + schedule.ID.String() + ":withholding_tax"
	pph, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, pphKey)
	if err != nil {
		t.Fatalf("PPh entry missing: %v", err)
	}
	if pph.AmountMinor != 20_000 {
		t.Errorf("PPh amount = %d, want 20000", pph.AmountMinor)
	}
}

func TestBetaFeeAtPayoutProducesNetSettlement(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Beta Fee Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	feeScheduleFixture(t, repo, tenant, account, domain.FeeTimingAtPayout)
	transaction := feeTransaction(t, repo, tenant, account)
	occurredAt := time.Now().UTC()
	service := settlement.NewService(repo)

	if err := service.ApplyFeeAtSettlement(ctx, tenant, account.ID, transaction.ID, 1_000_000, "IDR", occurredAt); err != nil {
		t.Fatalf("ApplyFeeAtSettlement() error = %v", err)
	}
	if _, err := repo.CreateFinancialEntryIfAbsent(ctx, repository.CreateFinancialEntryParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		ProviderTransactionID: &transaction.ID,
		EntryType:             domain.FinancialEntryPaymentCredit,
		Direction:             domain.FinancialDirectionIn,
		AmountMinor:           1_000_000,
		Currency:              "IDR",
		OccurredAt:            occurredAt,
		EffectiveDate:         gmtPlus7Date(occurredAt),
		Source:                domain.FinancialEntrySourceProvider,
		Status:                domain.FinancialEntryStatusActive,
		SourceKey:             "test:beta-gross:" + transaction.ID.String(),
	}); err != nil {
		t.Fatalf("CreateFinancialEntry(gross) error = %v", err)
	}
	payout, err := repo.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		EntryType:         domain.FinancialEntryPayoutDebit,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       1_000_000,
		Currency:          "IDR",
		OccurredAt:        occurredAt,
		EffectiveDate:     gmtPlus7Date(occurredAt),
		Source:            domain.FinancialEntrySourceManual,
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         "test:beta-payout:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry(payout) error = %v", err)
	}
	if err := service.ApplyFeeAtPayout(ctx, tenant, payout, 1_000_000); err != nil {
		t.Fatalf("ApplyFeeAtPayout() error = %v", err)
	}
	net, err := service.Net(ctx, tenant, "IDR", occurredAt, occurredAt)
	if err != nil {
		t.Fatalf("Net() error = %v", err)
	}
	if net.Net != 972_250 {
		t.Errorf("net = %d, want 972250; breakdown=%+v", net.Net, net)
	}
	if net.Fees != 25_000 || net.Taxes != 2_750 {
		t.Errorf("fee/tax = %+v", net)
	}
}

func TestApplyFeeAtSettlementSkipsPayoutTiming(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Payout Fee Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	schedule := feeScheduleFixture(t, repo, tenant, account, domain.FeeTimingAtPayout)
	transaction := feeTransaction(t, repo, tenant, account)
	service := settlement.NewService(repo)
	occurredAt := time.Now().UTC()

	if err := service.ApplyFeeAtSettlement(ctx, tenant, account.ID, transaction.ID, 1_000_000, "IDR", occurredAt); err != nil {
		t.Fatalf("ApplyFeeAtSettlement() error = %v", err)
	}
	sourceKey := "fee:" + transaction.ID.String() + ":" + schedule.ID.String() + ":fee_debit"
	if _, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, sourceKey); err == nil {
		t.Error("fee at payout schedule created settlement fee")
	}

	payout, err := repo.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		EntryType:         domain.FinancialEntryPayoutDebit,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       1_000_000,
		Currency:          "IDR",
		OccurredAt:        occurredAt,
		EffectiveDate:     gmtPlus7Date(occurredAt),
		Source:            domain.FinancialEntrySourceManual,
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         "test:payout:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry(payout) error = %v", err)
	}
	if err := service.ApplyFeeAtPayout(ctx, tenant, payout, 1_000_000); err != nil {
		t.Fatalf("ApplyFeeAtPayout() error = %v", err)
	}
	payoutKey := "fee:" + payout.ID.String() + ":" + schedule.ID.String() + ":fee_debit"
	if _, err := repo.GetFinancialEntryBySourceKey(ctx, tenant, payoutKey); err != nil {
		t.Fatalf("payout fee entry missing: %v", err)
	}
}
