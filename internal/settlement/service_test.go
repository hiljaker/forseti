package settlement

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	entries          []domain.FinancialEntry
	createdEntries   []repository.CreateFinancialEntryParams
	feeSchedule      domain.FeeSchedule
	feeScheduleErr   error
	reservePolicy    domain.ReservePolicy
	reservePolicyErr error
	createdBatch     repository.CreateSettlementBatchParams
	batchDetail      domain.SettlementBatchDetail
	batchLines       map[domain.SettlementLineType]int64
}

func (f *fakeStore) CreateFinancialEntry(_ context.Context, params repository.CreateFinancialEntryParams) (domain.FinancialEntry, error) {
	f.createdEntries = append(f.createdEntries, params)
	return domain.FinancialEntry{ID: uuid.New(), EntryType: params.EntryType, AmountMinor: params.AmountMinor}, nil
}

func (f *fakeStore) CreateFinancialEntryIfAbsent(_ context.Context, params repository.CreateFinancialEntryParams) (domain.FinancialEntry, error) {
	f.createdEntries = append(f.createdEntries, params)
	return domain.FinancialEntry{ID: uuid.New(), EntryType: params.EntryType, AmountMinor: params.AmountMinor}, nil
}

func (f *fakeStore) GetFinancialEntryBySourceKey(context.Context, repository.Tenant, string) (domain.FinancialEntry, error) {
	return domain.FinancialEntry{}, repository.ErrNotFound
}

func (f *fakeStore) ListFinancialEntriesByRange(_ context.Context, _ repository.Tenant, _ string, _, _ time.Time) ([]domain.FinancialEntry, error) {
	return f.entries, nil
}

func (f *fakeStore) GetActiveFeeScheduleAtDate(context.Context, repository.Tenant, uuid.UUID, time.Time) (domain.FeeSchedule, error) {
	if f.feeScheduleErr != nil {
		return domain.FeeSchedule{}, f.feeScheduleErr
	}
	if f.feeSchedule.ID == uuid.Nil {
		return domain.FeeSchedule{}, repository.ErrNotFound
	}
	return f.feeSchedule, nil
}

func (f *fakeStore) GetReservePolicyAtDate(context.Context, repository.Tenant, uuid.UUID, time.Time) (domain.ReservePolicy, error) {
	if f.reservePolicyErr != nil {
		return domain.ReservePolicy{}, f.reservePolicyErr
	}
	if f.reservePolicy.ID == uuid.Nil {
		return domain.ReservePolicy{}, repository.ErrNotFound
	}
	return f.reservePolicy, nil
}

func (f *fakeStore) CreateSettlementBatch(_ context.Context, params repository.CreateSettlementBatchParams) (repository.CreateSettlementBatchResult, error) {
	f.createdBatch = params
	return repository.CreateSettlementBatchResult{Batch: domain.SettlementBatch{ID: uuid.New(), NetMinor: params.NetMinor}}, nil
}

func (f *fakeStore) GetSettlementBatch(context.Context, repository.Tenant, uuid.UUID) (domain.SettlementBatchDetail, error) {
	return f.batchDetail, nil
}

func (f *fakeStore) ListSettlementBatches(context.Context, repository.ListSettlementBatchesParams) ([]domain.SettlementBatch, error) {
	return nil, nil
}

func (f *fakeStore) SumSettlementLinesByType(context.Context, repository.Tenant, uuid.UUID) (map[domain.SettlementLineType]int64, error) {
	return f.batchLines, nil
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func TestServiceRecordValidationAndDefaults(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	tenant := testTenant(t)
	occurredAt := time.Date(2026, 1, 1, 18, 30, 0, 0, time.UTC)

	entry, err := service.Record(context.Background(), tenant, RecordInput{
		ProviderAccountID: uuid.New(),
		EntryType:         domain.FinancialEntryPaymentCredit,
		Direction:         domain.FinancialDirectionIn,
		AmountMinor:       1000,
		Currency:          " idr ",
		OccurredAt:        occurredAt,
		Source:            domain.FinancialEntrySourceProvider,
		SourceKey:         "payment:1",
	})
	if err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	if entry.AmountMinor != 1000 || len(store.createdEntries) != 1 {
		t.Fatalf("entry = %+v, created = %+v", entry, store.createdEntries)
	}
	created := store.createdEntries[0]
	if created.Currency != "IDR" || created.SourceKey != "payment:1" {
		t.Errorf("created = %+v", created)
	}
	// 18:30 UTC is 01:30 GMT+7 next day.
	if got := created.EffectiveDate.Format("2006-01-02"); got != "2026-01-02" {
		t.Errorf("effective date = %s, want 2026-01-02", got)
	}

	explicit := time.Date(2026, 1, 3, 10, 0, 0, 0, time.UTC)
	store.createdEntries = nil
	if _, err := service.Record(context.Background(), tenant, RecordInput{
		ProviderAccountID: uuid.New(),
		EntryType:         domain.FinancialEntryAdjustmentCredit,
		Direction:         domain.FinancialDirectionIn,
		AmountMinor:       500,
		Currency:          "IDR",
		OccurredAt:        occurredAt,
		EffectiveDate:     &explicit,
		Source:            domain.FinancialEntrySourceManual,
		SourceKey:         "adjustment:1",
		Provenance:        json.RawMessage(`{"ok":true}`),
	}); err != nil {
		t.Fatalf("Record(explicit date) error = %v", err)
	}
	if got := store.createdEntries[0].EffectiveDate.Format("2006-01-02"); got != "2026-01-03" {
		t.Errorf("explicit effective date = %s, want 2026-01-03", got)
	}

	invalid := []RecordInput{
		{EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn, AmountMinor: 10, Currency: "IDR", OccurredAt: occurredAt, Source: domain.FinancialEntrySourceProvider, SourceKey: "k"},
		{ProviderAccountID: uuid.New(), EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn, AmountMinor: 0, Currency: "IDR", OccurredAt: occurredAt, Source: domain.FinancialEntrySourceProvider, SourceKey: "k"},
		{ProviderAccountID: uuid.New(), EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionOut, AmountMinor: 10, Currency: "IDR", OccurredAt: occurredAt, Source: domain.FinancialEntrySourceProvider, SourceKey: "k"},
		{ProviderAccountID: uuid.New(), EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn, AmountMinor: 10, Currency: "I", OccurredAt: occurredAt, Source: domain.FinancialEntrySourceProvider, SourceKey: "k"},
		{ProviderAccountID: uuid.New(), EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn, AmountMinor: 10, Currency: "IDR", OccurredAt: time.Time{}, Source: domain.FinancialEntrySourceProvider, SourceKey: "k"},
		{ProviderAccountID: uuid.New(), EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn, AmountMinor: 10, Currency: "IDR", OccurredAt: occurredAt, Source: "unknown", SourceKey: "k"},
		{ProviderAccountID: uuid.New(), EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn, AmountMinor: 10, Currency: "IDR", OccurredAt: occurredAt, Source: domain.FinancialEntrySourceProvider, SourceKey: ""},
		{ProviderAccountID: uuid.New(), EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn, AmountMinor: 10, Currency: "IDR", OccurredAt: occurredAt, Source: domain.FinancialEntrySourceProvider, SourceKey: "k", Provenance: json.RawMessage("{bad")},
	}
	for index, input := range invalid {
		if _, err := service.Record(context.Background(), tenant, input); err == nil {
			t.Errorf("invalid input #%d accepted", index)
		}
	}
}

func TestServiceNetAndListRange(t *testing.T) {
	orgID := uuid.New()
	store := &fakeStore{entries: []domain.FinancialEntry{
		{OrganizationID: orgID, EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn, AmountMinor: 1_000_000, Currency: "IDR", Status: domain.FinancialEntryStatusActive},
		{OrganizationID: orgID, EntryType: domain.FinancialEntryFeeDebit, Direction: domain.FinancialDirectionOut, AmountMinor: 25_000, Currency: "IDR", Status: domain.FinancialEntryStatusActive},
	}}
	service := NewService(store)
	net, err := service.Net(context.Background(), testTenant(t), "idr", time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Net() error = %v", err)
	}
	if net.Net != 975_000 {
		t.Errorf("net = %d, want 975000", net.Net)
	}
}

func TestCreateBatchValidationAndCalculations(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	tenant := testTenant(t)
	providerID := uuid.New()
	occurredAt := time.Date(2026, 1, 31, 5, 0, 0, 0, time.UTC)
	lines := []BatchLineInput{
		{FinancialEntryID: uuid.New(), AmountMinor: 1_000_000, Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn},
		{FinancialEntryID: uuid.New(), AmountMinor: 25_000, Type: domain.SettlementLineFeeDebit, Direction: domain.FinancialDirectionOut},
		{FinancialEntryID: uuid.New(), AmountMinor: 2_750, Type: domain.SettlementLineTaxDebit, Direction: domain.FinancialDirectionOut},
	}

	invalid := []CreateBatchInput{
		{ProviderAccountID: providerID, Currency: "IDR", GrossMinor: 0, Lines: lines},
		{ProviderAccountID: uuid.Nil, Currency: "IDR", GrossMinor: 1_000_000, Lines: lines},
		{ProviderAccountID: providerID, Currency: "ID", GrossMinor: 1_000_000, Lines: lines},
		{ProviderAccountID: providerID, Currency: "IDR", GrossMinor: 1_000_000, FeeMinor: 0, TaxMinor: 0, Lines: lines},
	}
	for index, input := range invalid {
		if _, err := service.CreateBatch(context.Background(), tenant, repository.AuditInfo{}, input); err == nil {
			t.Errorf("invalid batch #%d accepted", index)
		}
	}

	// Net mismatch beyond rounding tolerance (1 minor) is rejected.
	if _, err := service.CreateBatch(context.Background(), tenant, repository.AuditInfo{}, CreateBatchInput{
		ProviderAccountID: providerID, Currency: "IDR", GrossMinor: 1_000_000, FeeMinor: 25_000, TaxMinor: 2_750, NetMinor: 972_000, Lines: lines,
	}); !errors.Is(err, ErrBatchNetMismatch) {
		t.Errorf("net mismatch error = %v, want ErrBatchNetMismatch", err)
	}

	store.feeSchedule = domain.FeeSchedule{
		ID: uuid.New(), Version: 2, Percentage: domain.Rate("0.0250"),
		FeeTiming: domain.FeeTimingAtSettlement, FeeToleranceMinor: 100,
		EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		VATRate:       domain.Rate("0.1100"), WithholdingRate: domain.Rate("0.0000"),
		WithholdingBasis: domain.WithholdingBasisGross,
	}
	store.reservePolicy = domain.ReservePolicy{
		ID: uuid.New(), Version: 1, Basis: domain.ReserveBasisGross, Rate: domain.Rate("0.0500"), ReleaseDelayDays: 90,
	}

	_, err := service.CreateBatch(context.Background(), tenant, repository.AuditInfo{}, CreateBatchInput{
		ProviderAccountID: providerID,
		BatchRef:          " BATCH-1 ",
		PeriodStart:       time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		PeriodEnd:         time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Currency:          " idr ",
		GrossMinor:        1_000_000,
		FeeMinor:          25_000,
		TaxMinor:          2_750,
		NetMinor:          972_251, // +1 rounding adjustment
		OccurredAt:        occurredAt,
		Lines:             lines,
	})
	if err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if store.createdBatch.Currency != "IDR" || store.createdBatch.BatchRef != "BATCH-1" {
		t.Errorf("stored batch = %+v", store.createdBatch)
	}
	if store.createdBatch.Rounding == nil || store.createdBatch.Rounding.AmountMinor != 1 || store.createdBatch.Rounding.Direction != domain.FinancialDirectionIn {
		t.Errorf("rounding = %+v", store.createdBatch.Rounding)
	}
	if store.createdBatch.ReserveHold == nil || store.createdBatch.ReserveHold.AmountMinor != 50_000 {
		t.Errorf("reserve hold = %+v", store.createdBatch.ReserveHold)
	}
	if store.createdBatch.Discrepancy != nil {
		t.Errorf("discrepancy should be nil within tolerance: %+v", store.createdBatch.Discrepancy)
	}

	store.feeSchedule.FeeToleranceMinor = 0
	store.reservePolicy.ID = uuid.Nil
	if _, err := service.CreateBatch(context.Background(), tenant, repository.AuditInfo{}, CreateBatchInput{
		ProviderAccountID: providerID, Currency: "IDR", GrossMinor: 1_000_000, FeeMinor: 27_500, TaxMinor: 2_750, NetMinor: 969_750, Lines: lines,
	}); err == nil {
		t.Fatal("expected line mismatch after fee change")
	}
	// Adjust lines to match actual fee 27,500; variance vs expected 25,000 generates discrepancy.
	lines[1].AmountMinor = 27_500
	_, err = service.CreateBatch(context.Background(), tenant, repository.AuditInfo{}, CreateBatchInput{
		ProviderAccountID: providerID, Currency: "IDR", GrossMinor: 1_000_000, FeeMinor: 27_500, TaxMinor: 2_750, NetMinor: 969_750, OccurredAt: occurredAt, Lines: lines,
	})
	if err != nil {
		t.Fatalf("CreateBatch(discrepancy) error = %v", err)
	}
	if store.createdBatch.Discrepancy == nil || store.createdBatch.Discrepancy.VarianceMinor != 2_500 || store.createdBatch.Discrepancy.ExpectedFeeMinor != 25_000 || store.createdBatch.Discrepancy.ActualFeeMinor != 27_500 {
		t.Errorf("discrepancy = %+v", store.createdBatch.Discrepancy)
	}
	if store.createdBatch.ReserveHold != nil {
		t.Errorf("reserve hold should be nil without policy: %+v", store.createdBatch.ReserveHold)
	}
}

func TestVerifyBatch(t *testing.T) {
	batchID := uuid.New()
	store := &fakeStore{
		batchDetail: domain.SettlementBatchDetail{
			Batch: domain.SettlementBatch{ID: batchID, GrossMinor: 1_000_000, FeeMinor: 25_000, TaxMinor: 2_750, NetMinor: 972_255},
			Lines: []domain.SettlementLine{
				{Type: domain.SettlementLineAdjustment, Direction: domain.FinancialDirectionIn, AmountMinor: 10},
				{Type: domain.SettlementLineRoundingAdjustment, Direction: domain.FinancialDirectionOut, AmountMinor: 5},
			},
		},
		batchLines: map[domain.SettlementLineType]int64{
			domain.SettlementLinePaymentCredit: 1_000_000,
			domain.SettlementLineFeeDebit:      25_000,
			domain.SettlementLineTaxDebit:      2_750,
		},
	}
	service := NewService(store)
	detail, err := service.VerifyBatch(context.Background(), testTenant(t), batchID)
	if err != nil {
		t.Fatalf("VerifyBatch() error = %v", err)
	}
	if detail.Batch.ID != batchID {
		t.Errorf("detail = %+v", detail)
	}
	store.batchDetail.Batch.NetMinor = 972_244
	if _, err := service.VerifyBatch(context.Background(), testTenant(t), batchID); !errors.Is(err, ErrBatchLineMismatch) {
		t.Errorf("VerifyBatch mismatch error = %v, want ErrBatchLineMismatch", err)
	}
}

func TestApplyFeeAtSettlementAndPayout(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	tenant := testTenant(t)
	occurredAt := time.Date(2026, 1, 31, 5, 0, 0, 0, time.UTC)

	// No schedule: no-op.
	if err := service.ApplyFeeAtSettlement(context.Background(), tenant, uuid.New(), uuid.New(), 1_000_000, "IDR", occurredAt); err != nil {
		t.Fatalf("ApplyFeeAtSettlement(no schedule) error = %v", err)
	}
	if len(store.createdEntries) != 0 {
		t.Errorf("entries created without schedule: %+v", store.createdEntries)
	}

	store.feeSchedule = domain.FeeSchedule{
		ID: uuid.New(), Version: 1, Percentage: domain.Rate("0.0250"), FixedFeeMinor: 1_000,
		VATRate: domain.Rate("0.1100"), WithholdingRate: domain.Rate("0.0200"), WithholdingBasis: domain.WithholdingBasisGross,
		FeeTiming: domain.FeeTimingAtSettlement, FeeToleranceMinor: 0,
		EffectiveFrom: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	// Wrong timing for payout call is no-op.
	payoutEntry := domain.FinancialEntry{ID: uuid.New(), ProviderAccountID: uuid.New(), EntryType: domain.FinancialEntryPayoutDebit, Direction: domain.FinancialDirectionOut, Currency: "IDR", OccurredAt: occurredAt}
	if err := service.ApplyFeeAtPayout(context.Background(), tenant, payoutEntry, 1_000_000); err != nil {
		t.Fatalf("ApplyFeeAtPayout(wrong timing) error = %v", err)
	}
	if len(store.createdEntries) != 0 {
		t.Errorf("wrong timing should not create entries")
	}
	if err := service.ApplyFeeAtPayout(context.Background(), tenant, domain.FinancialEntry{EntryType: domain.FinancialEntryPaymentCredit}, 1_000_000); !errors.Is(err, ErrInvalidFeeInput) {
		t.Errorf("invalid payout entry error = %v, want ErrInvalidFeeInput", err)
	}

	if err := service.ApplyFeeAtSettlement(context.Background(), tenant, uuid.New(), uuid.New(), 1_000_000, "IDR", occurredAt); err != nil {
		t.Fatalf("ApplyFeeAtSettlement() error = %v", err)
	}
	// Fee = 25,000 + 1,000 fixed = 26,000; VAT 11% = 2,860; PPh 2% gross = 20,000.
	if len(store.createdEntries) != 3 {
		t.Fatalf("created entries = %d, want 3: %+v", len(store.createdEntries), store.createdEntries)
	}
	if store.createdEntries[0].AmountMinor != 26_000 || store.createdEntries[1].AmountMinor != 2_860 || store.createdEntries[2].AmountMinor != 20_000 {
		t.Errorf("entry amounts = %d/%d/%d", store.createdEntries[0].AmountMinor, store.createdEntries[1].AmountMinor, store.createdEntries[2].AmountMinor)
	}
	if store.createdEntries[0].SourceKey == "" || store.createdEntries[0].SourceKey == store.createdEntries[1].SourceKey {
		t.Errorf("source keys should be unique: %+v", store.createdEntries)
	}

	// Fee at payout timing.
	store.createdEntries = nil
	store.feeSchedule.FeeTiming = domain.FeeTimingAtPayout
	payoutEntry.ProviderTransactionID = nil
	if err := service.ApplyFeeAtPayout(context.Background(), tenant, payoutEntry, 1_000_000); err != nil {
		t.Fatalf("ApplyFeeAtPayout() error = %v", err)
	}
	if len(store.createdEntries) != 3 {
		t.Errorf("payout fee entries = %d, want 3", len(store.createdEntries))
	}
}

func TestTaxesAndRoundingEdgeCases(t *testing.T) {
	if _, err := CalculateTaxes(domain.FeeSchedule{}, 0, 0); !errors.Is(err, ErrInvalidFeeInput) {
		t.Errorf("zero gross error = %v", err)
	}
	schedule := domain.FeeSchedule{VATRate: domain.Rate("1.5000"), WithholdingRate: domain.Rate("0.0000")}
	if _, err := CalculateTaxes(schedule, 1000, 10); !errors.Is(err, ErrInvalidFeeInput) {
		t.Errorf("invalid VAT rate error = %v", err)
	}
	schedule = domain.FeeSchedule{VATRate: domain.Rate("0.1100"), WithholdingRate: domain.Rate("0.0200"), WithholdingBasis: "invalid"}
	if _, err := CalculateTaxes(schedule, 1000, 10); !errors.Is(err, ErrInvalidFeeInput) {
		t.Errorf("invalid withholding basis error = %v", err)
	}
	schedule = domain.FeeSchedule{VATRate: domain.Rate("0.1100"), WithholdingRate: domain.Rate("0.0200"), WithholdingBasis: domain.WithholdingBasisFee}
	taxes, err := CalculateTaxes(schedule, 1_000_000, 25_000)
	if err != nil {
		t.Fatalf("CalculateTaxes(fee basis) error = %v", err)
	}
	if taxes.VATMinor != 2_750 || taxes.PPhMinor != 500 || taxes.PPhBasisMinor != 25_000 {
		t.Errorf("taxes = %+v", taxes)
	}
	if _, err := ReserveReleaseEligibleDate(time.Now(), -1); !errors.Is(err, ErrInvalidReserveInput) {
		t.Errorf("negative delay error = %v", err)
	}
	if _, err := CalculatePayout(PayoutInput{NetMinor: 100, HoldsMinor: -1}); !errors.Is(err, ErrInvalidReserveInput) {
		t.Errorf("negative holds error = %v", err)
	}
	if _, err := CalculatePayout(PayoutInput{NetMinor: math.MaxInt64, CarryForwardMinor: 1}); err == nil {
		t.Error("overflow carry forward should error")
	}
}
