package repository_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/reporting"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestReportingExportExceptionsCSV(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Export Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Export Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	account := newProviderAccount(t, repo, tenant)
	localNow := time.Now().UTC().Add(7 * time.Hour)
	day := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.UTC)
	occurredAt := day.Add(time.Hour)
	period, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: tenant, StartDate: day, EndDate: day,
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod() error = %v", err)
	}
	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant: tenant, ProviderAccountID: account.ID,
		MerchantOrderRef: "EXP-" + uuid.NewString(), ExpectedAmountMinor: 1_000_000,
		Currency: "IDR", DueAt: occurredAt,
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}
	criticalAmount := int64(250_000)
	critical, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant: tenant, ReasonCode: "DUPLICATE_TRANSACTION", EntityType: "expected_payment",
		EntityID: expected.ID, AmountMinor: &criticalAmount, Currency: "IDR",
		EvaluatedAt: occurredAt, Audit: testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExceptionIfAbsent(critical) error = %v", err)
	}
	mediumAmount := int64(50_000)
	medium, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant: tenant, ReasonCode: "FEE_DISCREPANCY", EntityType: "settlement_batch",
		EntityID: uuid.New(), AmountMinor: &mediumAmount, Currency: "IDR",
		EvaluatedAt: occurredAt, Audit: testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExceptionIfAbsent(medium) error = %v", err)
	}
	open := domain.ExceptionStatusOpen
	criticalSeverity := domain.ExceptionSeverityCritical
	fromTime, toTime := domain.PeriodRangeUTC(period)
	baseFilter := repository.ReportFilterParams{Tenant: tenant, PeriodID: &period.ID, FromTime: &fromTime, ToTime: &toTime}
	rows, err := repo.ListExceptionsForReportExport(ctx, repository.ReportExportFilterParams{
		ReportFilterParams: repository.ReportFilterParams{
			Tenant: tenant, PeriodID: &period.ID, ProviderAccountID: &account.ID, FromTime: &fromTime, ToTime: &toTime,
		},
		Status: &open, Severity: &criticalSeverity,
	})
	if err != nil {
		t.Fatalf("ListExceptionsForReportExport() error = %v", err)
	}
	if len(rows) != 1 || rows[0].ID != critical.ID {
		t.Errorf("filtered export rows = %+v, want only critical %s", rows, critical.ID)
	}
	allRows, err := repo.ListExceptionsForReportExport(ctx, repository.ReportExportFilterParams{ReportFilterParams: baseFilter})
	if err != nil || len(allRows) != 2 {
		t.Errorf("all export rows = %d err=%v, want 2", len(allRows), err)
	}
	otherRows, err := repo.ListExceptionsForReportExport(ctx, repository.ReportExportFilterParams{
		ReportFilterParams: repository.ReportFilterParams{Tenant: otherTenant, PeriodID: &period.ID, FromTime: &fromTime, ToTime: &toTime},
	})
	if err != nil || len(otherRows) != 0 {
		t.Errorf("cross-org export rows = %d err=%v, want 0", len(otherRows), err)
	}

	service := reporting.NewService(repo)
	result, err := service.Export(ctx, tenant, reporting.ExportInput{
		Type: "exceptions", Format: "csv", PeriodID: &period.ID, ProviderAccountID: &account.ID,
		Status: "open", Severity: "critical",
	})
	if err != nil {
		t.Fatalf("Export() error = %v", err)
	}
	text := string(result.Body)
	if !strings.Contains(text, critical.ID.String()) || strings.Contains(text, medium.ID.String()) ||
		strings.Contains(strings.Split(text, "\n")[0], "evidence") {
		t.Errorf("CSV body = %s", text)
	}
	if !strings.Contains(text, "1-3d") && !strings.Contains(text, "0-1d") && !strings.Contains(text, ">7d") {
		t.Errorf("CSV missing aging bucket: %s", text)
	}
}

func TestReportingSummaryAgingVarianceAndBankStatus(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	localNow := time.Now().UTC().Add(7 * time.Hour)
	day := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, time.UTC)
	occurredAt := day.Add(time.Hour)
	period, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    fixture.tenant,
		StartDate: day,
		EndDate:   day,
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod() error = %v", err)
	}

	expectedA, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant: fixture.tenant, ProviderAccountID: fixture.account.ID,
		MerchantOrderRef: "REP-A-" + uuid.NewString(), ExpectedAmountMinor: 1_000_000,
		Currency: "IDR", DueAt: occurredAt,
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment(A) error = %v", err)
	}
	expectedB, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant: fixture.tenant, ProviderAccountID: fixture.account.ID,
		MerchantOrderRef: "REP-B-" + uuid.NewString(), ExpectedAmountMinor: 500_000,
		Currency: "IDR", DueAt: occurredAt,
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment(B) error = %v", err)
	}
	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant: fixture.tenant, ProviderAccountID: fixture.account.ID,
		ProviderTransactionID: "rep-tx-" + uuid.NewString(), AmountMinor: 1_000_000,
		Currency: "IDR", StatusRaw: "SUCCEEDED", OccurredAt: occurredAt,
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	if _, err := repo.CreateAllocationWithConstraints(ctx, repository.CreateAllocationWithConstraintsParams{
		Tenant: fixture.tenant, ExpectedPaymentID: expectedA.ID, ProviderTransactionID: transaction.ID,
		AmountMinor: 1_000_000, ActorType: domain.ActorTypeSystem, Status: domain.AllocationStatusActive,
		Evidence: json.RawMessage(`{}`), Audit: testAuditInfo(),
	}); err != nil {
		t.Fatalf("CreateAllocationWithConstraints() error = %v", err)
	}
	exceptionAmount := int64(500_000)
	if _, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
		Tenant: fixture.tenant, ReasonCode: "MISSING_PROVIDER_RECORD", EntityType: "expected_payment",
		EntityID: expectedB.ID, AmountMinor: &exceptionAmount, Currency: "IDR",
		Evidence: json.RawMessage(`{}`), EvaluatedAt: occurredAt, Audit: testAuditInfo(),
	}); err != nil {
		t.Fatalf("CreateExceptionIfAbsent() error = %v", err)
	}
	batchEntry, err := repo.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
		Tenant: fixture.tenant, ProviderAccountID: fixture.account.ID,
		EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn,
		AmountMinor: 2_000_000, Currency: "IDR", OccurredAt: occurredAt, EffectiveDate: day,
		Source: domain.FinancialEntrySourceManual, Status: domain.FinancialEntryStatusActive,
		SourceKey: "report-batch-line:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry(batch line) error = %v", err)
	}
	if _, err := repo.CreateSettlementBatch(ctx, repository.CreateSettlementBatchParams{
		Tenant: fixture.tenant, ProviderAccountID: fixture.account.ID,
		BatchRef: "REPORT-BATCH-" + uuid.NewString(), PeriodStart: day, PeriodEnd: day,
		Currency: "IDR", GrossMinor: 2_000_000, FeeMinor: 55_000, TaxMinor: 0, NetMinor: 1_945_000,
		OccurredAt: occurredAt,
		Lines: []repository.SettlementLineInput{{
			FinancialEntryID: batchEntry.ID, AmountMinor: 2_000_000,
			Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn,
		}},
		Discrepancy: &repository.SettlementBatchDiscrepancy{
			ExpectedFeeMinor: 50_000, ActualFeeMinor: 55_000, VarianceMinor: 5_000, ToleranceMinor: 0,
			Evidence: json.RawMessage(`{"expected_fee_minor":50000,"actual_fee_minor":55000,"variance_minor":5000}`),
		},
		Audit: testAuditInfo(),
	}); err != nil {
		t.Fatalf("CreateSettlementBatch() error = %v", err)
	}
	createBankEntry := func(entryType domain.BankEntryType, direction domain.BankDirection, amount int64) {
		t.Helper()
		if _, _, err := repo.CreateBankEntryIfAbsent(ctx, repository.CreateBankEntryParams{
			Tenant: fixture.tenant, BankAccountID: fixture.bank.ID,
			EntryType: entryType, Direction: direction, AmountMinor: amount, Currency: "IDR",
			EffectiveDate: day, Reference: string(entryType) + "-" + uuid.NewString(), Status: "active",
		}); err != nil {
			t.Fatalf("CreateBankEntryIfAbsent(%s) error = %v", entryType, err)
		}
	}
	createBankEntry(domain.BankEntryTypeCredit, domain.BankDirectionIn, 1_000_000)
	createBankEntry(domain.BankEntryTypeFeeDebit, domain.BankDirectionOut, 5_000)
	createBankEntry(domain.BankEntryTypeReturnDebit, domain.BankDirectionOut, 100_000)
	createBankEntry(domain.BankEntryTypeAdjustmentCredit, domain.BankDirectionIn, 10_000)
	createBankEntry(domain.BankEntryTypeAdjustmentDebit, domain.BankDirectionOut, 2_000)
	run, err := repo.CreateReconciliationRun(ctx, repository.CreateReconciliationRunParams{
		Tenant: fixture.tenant, ProviderAccountID: fixture.account.ID, PeriodID: &period.ID,
		Layer: domain.RuleLayerPayment, RangeFrom: day, RangeTo: day,
		RuleSetHash: "report-rule-hash", Audit: testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReconciliationRun() error = %v", err)
	}

	service := reporting.NewService(repo)
	filter := reporting.Filter{PeriodID: &period.ID}
	summary, err := service.Summary(ctx, fixture.tenant, filter)
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}
	if summary.ExpectedMinor != 1_500_000 || summary.MatchedMinor != 1_000_000 || summary.PendingMinor != 500_000 ||
		summary.MatchRate != 66.67 {
		t.Errorf("summary payment = %+v", summary)
	}
	if summary.ExceptionCount != 2 || summary.ExceptionMinor != 505_000 {
		t.Errorf("summary exceptions = count %d amount %d", summary.ExceptionCount, summary.ExceptionMinor)
	}
	if summary.BankAwaitingMinor != 1_000_000 {
		t.Errorf("bank awaiting = %d, want 1000000", summary.BankAwaitingMinor)
	}
	if summary.LastRun == nil || summary.LastRun.ID != run.ID || summary.LastRun.RunNumber != 1 ||
		summary.LastRun.RuleSetHash != "report-rule-hash" || summary.LastRun.Layer != "payment" {
		t.Errorf("last run = %+v", summary.LastRun)
	}
	if len(summary.Layers) != 3 {
		t.Fatalf("layers = %+v", summary.Layers)
	}
	if summary.Layers[1].GrossMinor != 2_000_000 || summary.Layers[1].FeeMinor != 55_000 ||
		summary.Layers[1].NetMinor != 1_945_000 || summary.Layers[1].BatchCount != 1 {
		t.Errorf("settlement layer = %+v", summary.Layers[1])
	}

	providerFilter := reporting.Filter{PeriodID: &period.ID, ProviderAccountID: &fixture.account.ID}
	providerSummary, err := service.Summary(ctx, fixture.tenant, providerFilter)
	if err != nil {
		t.Fatalf("Summary(provider) error = %v", err)
	}
	if providerSummary.ExpectedMinor != 1_500_000 || len(providerSummary.Layers) != 3 ||
		providerSummary.Layers[1].NetMinor != 1_945_000 {
		t.Errorf("provider summary = %+v", providerSummary)
	}

	aging, err := service.ExceptionAging(ctx, fixture.tenant, filter)
	if err != nil {
		t.Fatalf("ExceptionAging() error = %v", err)
	}
	if aging.Total != 2 || len(aging.Buckets) != 4 || aging.Buckets[0].Bucket != "0-1d" || aging.Buckets[0].Count != 2 {
		t.Errorf("aging = %+v", aging)
	}
	if len(aging.BySeverity) != 4 || len(aging.ByLayer) != 3 {
		t.Errorf("aging groups = %+v", aging)
	}

	variance, err := service.SettlementVariance(ctx, fixture.tenant, filter)
	if err != nil {
		t.Fatalf("SettlementVariance() error = %v", err)
	}
	if variance.TotalBatches != 1 || variance.TotalVarianceMinor != 5_000 ||
		variance.Batches[0].VarianceMinor != 5_000 || variance.Batches[0].ExpectedFeeMinor == nil ||
		*variance.Batches[0].ExpectedFeeMinor != 50_000 {
		t.Errorf("variance = %+v", variance)
	}

	bankStatus, err := service.BankStatus(ctx, fixture.tenant, filter)
	if err != nil {
		t.Fatalf("BankStatus() error = %v", err)
	}
	if len(bankStatus.BankAccounts) != 1 {
		t.Fatalf("bank status = %+v", bankStatus)
	}
	account := bankStatus.BankAccounts[0]
	if account.BankCreditMinor != 1_000_000 || account.BankFeeMinor != 5_000 ||
		account.BankReturnMinor != 100_000 || account.AdjustmentCreditMinor != 10_000 ||
		account.AdjustmentDebitMinor != 2_000 || account.NetBankCreditMinor != 903_000 ||
		account.MatchedMinor != 0 || account.AwaitingMinor != 1_000_000 {
		t.Errorf("bank account status = %+v", account)
	}
	if bankStatus.Totals.NetBankCreditMinor != 903_000 || bankStatus.Totals.AwaitingMinor != 1_000_000 {
		t.Errorf("bank totals = %+v", bankStatus.Totals)
	}
}
