package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	period      domain.Period
	periodErr   error
	provider    domain.ProviderAccount
	providerErr error
	bankAccount domain.BankAccount
	bankErr     error

	paymentSummary    repository.PaymentReportSummary
	settlementSummary repository.SettlementReportSummary
	bankSummary       repository.BankReportSummary
	exceptionLayers   []repository.ExceptionLayerSummary
	openExceptions    []repository.OpenExceptionReportRow
	latestRun         *domain.ReconciliationRun
	varianceRows      []repository.SettlementVarianceRow
	bankRows          []repository.BankAccountStatusRow
	exportExceptions  []domain.ExceptionCase
	err               error

	lastParams       repository.ReportFilterParams
	lastExportParams repository.ReportExportFilterParams
	lastCalls        int
}

func (f *fakeStore) GetPeriod(context.Context, repository.Tenant, uuid.UUID) (domain.Period, error) {
	return f.period, f.periodErr
}
func (f *fakeStore) GetProviderAccount(context.Context, repository.Tenant, uuid.UUID) (domain.ProviderAccount, error) {
	return f.provider, f.providerErr
}
func (f *fakeStore) GetBankAccount(context.Context, repository.Tenant, uuid.UUID) (domain.BankAccount, error) {
	return f.bankAccount, f.bankErr
}
func (f *fakeStore) ReportPaymentSummary(_ context.Context, params repository.ReportFilterParams) (repository.PaymentReportSummary, error) {
	f.lastParams = params
	f.lastCalls++
	return f.paymentSummary, f.err
}
func (f *fakeStore) ReportSettlementSummary(_ context.Context, params repository.ReportFilterParams) (repository.SettlementReportSummary, error) {
	f.lastParams = params
	f.lastCalls++
	return f.settlementSummary, f.err
}
func (f *fakeStore) ReportBankSummary(_ context.Context, params repository.ReportFilterParams) (repository.BankReportSummary, error) {
	f.lastParams = params
	f.lastCalls++
	return f.bankSummary, f.err
}
func (f *fakeStore) ReportExceptionSummaryByLayer(_ context.Context, params repository.ReportFilterParams) ([]repository.ExceptionLayerSummary, error) {
	f.lastParams = params
	f.lastCalls++
	return f.exceptionLayers, f.err
}
func (f *fakeStore) ListOpenExceptionsForReport(_ context.Context, params repository.ReportFilterParams) ([]repository.OpenExceptionReportRow, error) {
	f.lastParams = params
	f.lastCalls++
	return f.openExceptions, f.err
}
func (f *fakeStore) ReportLatestRun(_ context.Context, params repository.ReportFilterParams) (*domain.ReconciliationRun, error) {
	f.lastParams = params
	f.lastCalls++
	return f.latestRun, f.err
}
func (f *fakeStore) ListSettlementVarianceRows(_ context.Context, params repository.ReportFilterParams) ([]repository.SettlementVarianceRow, error) {
	f.lastParams = params
	f.lastCalls++
	return f.varianceRows, f.err
}
func (f *fakeStore) ListBankAccountStatusRows(_ context.Context, params repository.ReportFilterParams) ([]repository.BankAccountStatusRow, error) {
	f.lastParams = params
	f.lastCalls++
	return f.bankRows, f.err
}
func (f *fakeStore) ListExceptionsForReportExport(_ context.Context, params repository.ReportExportFilterParams) ([]domain.ExceptionCase, error) {
	f.lastParams = params.ReportFilterParams
	f.lastExportParams = params
	f.lastCalls++
	return f.exportExceptions, f.err
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func TestResolveScopeValidation(t *testing.T) {
	store := &fakeStore{periodErr: repository.ErrNotFound, providerErr: repository.ErrNotFound, bankErr: repository.ErrNotFound}
	service := NewService(store)
	periodID := uuid.New()
	providerID := uuid.New()
	bankID := uuid.New()
	_, err := service.Summary(context.Background(), testTenant(t), Filter{
		PeriodID: &periodID, ProviderAccountID: &providerID, BankAccountID: &bankID, Layer: "invalid",
	})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("Summary() error = %v, want ValidationError", err)
	}
	fields := make(map[string]bool, len(validation.Fields))
	for _, field := range validation.Fields {
		fields[field.Field] = true
	}
	for _, expected := range []string{"layer", "period_id", "provider_account_id", "bank_account_id"} {
		if !fields[expected] {
			t.Errorf("missing validation field %q; fields=%+v", expected, validation.Fields)
		}
	}
}

func TestSummaryReport(t *testing.T) {
	now := time.Date(2026, 1, 15, 10, 0, 0, 0, time.UTC)
	finished := now.Add(time.Minute)
	periodID := uuid.New()
	store := &fakeStore{
		period: domain.Period{
			ID:        periodID,
			StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		},
		paymentSummary:    repository.PaymentReportSummary{ExpectedMinor: 1_000_000, MatchedMinor: 600_000, PendingMinor: 400_000},
		settlementSummary: repository.SettlementReportSummary{GrossMinor: 2_000_000, FeeMinor: 50_000, TaxMinor: 5_500, NetMinor: 1_944_500, BatchCount: 2},
		bankSummary:       repository.BankReportSummary{CreditMinor: 900_000, MatchedMinor: 300_000},
		exceptionLayers: []repository.ExceptionLayerSummary{
			{Layer: domain.ExceptionLayerPayment, OpenCount: 2, OpenAmountMinor: 50_000},
			{Layer: domain.ExceptionLayerBank, OpenCount: 1, OpenAmountMinor: 20_000},
		},
		latestRun: &domain.ReconciliationRun{
			ID: uuid.New(), Layer: domain.RuleLayerPayment, Status: domain.ReconciliationRunStatusCompleted,
			RunNumber: 2, RuleSetHash: "rule-hash", InputSnapshotHash: "input-hash",
			RangeFrom: now, RangeTo: now, CreatedAt: now, FinishedAt: &finished,
		},
	}
	service := NewService(store)
	report, err := service.Summary(context.Background(), testTenant(t), Filter{PeriodID: &periodID})
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}
	if report.ExpectedMinor != 1_000_000 || report.MatchedMinor != 600_000 || report.PendingMinor != 400_000 ||
		report.ExceptionCount != 3 || report.ExceptionMinor != 70_000 || report.BankAwaitingMinor != 600_000 ||
		report.MatchRate != 60 {
		t.Errorf("report = %+v", report)
	}
	if report.LastRun == nil || report.LastRun.RunNumber != 2 {
		t.Errorf("last run = %+v", report.LastRun)
	}
	if len(report.Layers) != 3 {
		t.Fatalf("layers = %+v", report.Layers)
	}
	if report.Layers[0].OpenExceptionCount != 2 || report.Layers[1].NetMinor != 1_944_500 ||
		report.Layers[2].BankAwaitingMinor != 600_000 {
		t.Errorf("layers = %+v", report.Layers)
	}
	if store.lastParams.PeriodID == nil || *store.lastParams.PeriodID != periodID {
		t.Errorf("period filter = %v", store.lastParams.PeriodID)
	}

	store.lastCalls = 0
	paymentLayer := "payment"
	if _, err := service.Summary(context.Background(), testTenant(t), Filter{Layer: paymentLayer}); err != nil {
		t.Fatalf("Summary(layer) error = %v", err)
	}
	if store.lastParams.Layer == nil || *store.lastParams.Layer != domain.RuleLayerPayment {
		t.Errorf("layer param = %v", store.lastParams.Layer)
	}
}

func TestExportExceptionsCSV(t *testing.T) {
	periodID := uuid.New()
	now := time.Now().UTC()
	amount := int64(500_000)
	exception := domain.ExceptionCase{
		ID: uuid.New(), Layer: domain.ExceptionLayerPayment, Type: "missing_provider_record",
		ReasonCode: "MISSING_PROVIDER_RECORD", Severity: domain.ExceptionSeverityHigh,
		Status: domain.ExceptionStatusOpen, EntityType: "expected_payment", EntityID: uuid.New(),
		AmountMinor: &amount, Currency: "IDR", OpenedAt: now.Add(-30 * time.Hour),
	}
	store := &fakeStore{
		period:           domain.Period{ID: periodID, StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)},
		exportExceptions: []domain.ExceptionCase{exception},
	}
	service := NewService(store)
	result, err := service.Export(context.Background(), testTenant(t), ExportInput{
		Type: "exceptions", Format: "csv", PeriodID: &periodID, Status: "open", Severity: "high",
	})
	if err != nil {
		t.Fatalf("Export() error = %v", err)
	}
	if result.ContentType != "text/csv; charset=utf-8" || !strings.HasPrefix(result.Filename, "exceptions-") || !strings.HasSuffix(result.Filename, ".csv") {
		t.Errorf("result metadata = %+v", result)
	}
	records, err := csv.NewReader(bytes.NewReader(result.Body)).ReadAll()
	if err != nil {
		t.Fatalf("invalid CSV: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("csv rows = %d, want 2: %q", len(records), result.Body)
	}
	header := strings.Join(records[0], ",")
	if strings.Contains(header, "evidence") || !strings.Contains(header, "aging_bucket") {
		t.Errorf("header = %s", header)
	}
	row := records[1]
	if row[0] != exception.ID.String() || row[4] != "high" || row[6] != "expected_payment" || row[8] != "500000" || row[19] != "1-3d" {
		t.Errorf("row = %v", row)
	}
	if store.lastExportParams.Status == nil || *store.lastExportParams.Status != domain.ExceptionStatusOpen ||
		store.lastExportParams.Severity == nil || *store.lastExportParams.Severity != domain.ExceptionSeverityHigh {
		t.Errorf("export filters = %+v", store.lastExportParams)
	}

	var validation *ValidationError
	_, err = service.Export(context.Background(), testTenant(t), ExportInput{Type: "unknown", Format: "pdf", Status: "bad", Severity: "bad"})
	if !errors.As(err, &validation) || len(validation.Fields) != 4 {
		t.Fatalf("Export(invalid) error = %v, want 4 validation fields", err)
	}
}

func TestExportOtherReportTypesCSV(t *testing.T) {
	store := &fakeStore{
		settlementSummary: repository.SettlementReportSummary{},
		bankRows: []repository.BankAccountStatusRow{{
			BankAccountID: uuid.New(), BankName: "Bank", Currency: "IDR",
			BankCreditMinor: 1_000_000, MatchedMinor: 400_000,
		}},
	}
	service := NewService(store)
	bankResult, err := service.Export(context.Background(), testTenant(t), ExportInput{Type: "bank-status", Format: "csv"})
	if err != nil {
		t.Fatalf("Export(bank-status) error = %v", err)
	}
	records, err := csv.NewReader(bytes.NewReader(bankResult.Body)).ReadAll()
	if err != nil || len(records) != 2 || records[1][8] != "1000000" || records[1][10] != "600000" {
		t.Errorf("bank CSV records = %v err=%v", records, err)
	}
	agingResult, err := service.Export(context.Background(), testTenant(t), ExportInput{Type: "exception-aging", Format: "csv"})
	if err != nil {
		t.Fatalf("Export(exception-aging) error = %v", err)
	}
	records, err = csv.NewReader(bytes.NewReader(agingResult.Body)).ReadAll()
	if err != nil || len(records) < 5 || records[0][0] != "group" {
		t.Errorf("aging CSV records = %v err=%v", records, err)
	}
}

func TestExceptionAgingReport(t *testing.T) {
	now := time.Now().UTC()
	store := &fakeStore{openExceptions: []repository.OpenExceptionReportRow{
		{ID: uuid.New(), Layer: domain.ExceptionLayerPayment, Severity: domain.ExceptionSeverityHigh, OpenedAt: now.Add(-2 * time.Hour)},
		{ID: uuid.New(), Layer: domain.ExceptionLayerPayment, Severity: domain.ExceptionSeverityMedium, OpenedAt: now.Add(-30 * time.Hour)},
		{ID: uuid.New(), Layer: domain.ExceptionLayerBank, Severity: domain.ExceptionSeverityCritical, OpenedAt: now.Add(-5 * 24 * time.Hour)},
		{ID: uuid.New(), Layer: domain.ExceptionLayerSettlement, Severity: domain.ExceptionSeverityLow, OpenedAt: now.Add(-10 * 24 * time.Hour)},
	}}
	report, err := NewService(store).ExceptionAging(context.Background(), testTenant(t), Filter{})
	if err != nil {
		t.Fatalf("ExceptionAging() error = %v", err)
	}
	if report.Total != 4 || len(report.Buckets) != 4 {
		t.Fatalf("report = %+v", report)
	}
	for index, bucket := range []string{"0-1d", "1-3d", "3-7d", ">7d"} {
		if report.Buckets[index].Bucket != bucket || report.Buckets[index].Count != 1 {
			t.Errorf("bucket[%d] = %+v", index, report.Buckets[index])
		}
	}
	if len(report.BySeverity) != 4 || report.BySeverity[0].Severity != "critical" || report.BySeverity[0].Count != 1 {
		t.Errorf("by severity = %+v", report.BySeverity)
	}
	if len(report.ByLayer) != 3 || report.ByLayer[0].Count != 2 || report.ByLayer[1].Count != 1 || report.ByLayer[2].Count != 1 {
		t.Errorf("by layer = %+v", report.ByLayer)
	}
}

func TestSettlementVarianceAndBankStatusReports(t *testing.T) {
	expectedFee := int64(50_000)
	actualFee := int64(55_000)
	store := &fakeStore{
		varianceRows: []repository.SettlementVarianceRow{{
			ID: uuid.New(), ProviderAccountID: uuid.New(),
			PeriodStart: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			PeriodEnd:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
			Currency:    "IDR", GrossMinor: 2_000_000, FeeMinor: 55_000, NetMinor: 1_945_000,
			Status: "open", OccurredAt: time.Now().UTC(),
			DiscrepancyEvidence: []byte(`{"expected_fee_minor":50000,"actual_fee_minor":55000}`),
		}},
		bankRows: []repository.BankAccountStatusRow{{
			BankAccountID: uuid.New(), BankName: "Bank", Currency: "IDR",
			BankCreditMinor: 1_000_000, BankFeeMinor: 5_000, BankReturnMinor: 100_000,
			AdjustmentCreditMinor: 10_000, AdjustmentDebitMinor: 2_000, MatchedMinor: 400_000,
		}},
	}
	service := NewService(store)
	variance, err := service.SettlementVariance(context.Background(), testTenant(t), Filter{})
	if err != nil {
		t.Fatalf("SettlementVariance() error = %v", err)
	}
	if variance.TotalBatches != 1 || variance.TotalVarianceMinor != 5_000 || variance.Batches[0].VarianceMinor != 5_000 ||
		variance.Batches[0].ExpectedFeeMinor == nil || *variance.Batches[0].ExpectedFeeMinor != expectedFee ||
		variance.Batches[0].ActualFeeMinor == nil || *variance.Batches[0].ActualFeeMinor != actualFee {
		t.Errorf("variance = %+v", variance)
	}
	store.lastCalls = 0
	paymentLayer := "payment"
	emptyVariance, err := service.SettlementVariance(context.Background(), testTenant(t), Filter{Layer: paymentLayer})
	if err != nil || len(emptyVariance.Batches) != 0 || store.lastCalls != 0 {
		t.Errorf("variance layer filter = %+v err=%v calls=%d", emptyVariance, err, store.lastCalls)
	}

	bankStatus, err := service.BankStatus(context.Background(), testTenant(t), Filter{})
	if err != nil {
		t.Fatalf("BankStatus() error = %v", err)
	}
	if len(bankStatus.BankAccounts) != 1 {
		t.Fatalf("bank status = %+v", bankStatus)
	}
	account := bankStatus.BankAccounts[0]
	if account.NetBankCreditMinor != 903_000 || account.AwaitingMinor != 600_000 {
		t.Errorf("account = %+v", account)
	}
	if bankStatus.Totals.NetBankCreditMinor != 903_000 || bankStatus.Totals.AwaitingMinor != 600_000 {
		t.Errorf("totals = %+v", bankStatus.Totals)
	}
	settlementLayer := "settlement"
	emptyBank, err := service.BankStatus(context.Background(), testTenant(t), Filter{Layer: settlementLayer})
	if err != nil || len(emptyBank.BankAccounts) != 0 {
		t.Errorf("bank status layer filter = %+v err=%v", emptyBank, err)
	}
}
