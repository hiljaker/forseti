package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestClassifyLateDataAdjustmentAndReopen(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Late Data Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	january, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(January) error = %v", err)
	}
	closedJanuary, err := repo.ClosePeriod(ctx, repository.ClosePeriodParams{
		Tenant: tenant, ID: january.ID, Audit: testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ClosePeriod(January) error = %v", err)
	}
	if closedJanuary.Period.Status != domain.PeriodStatusClosed {
		t.Fatalf("january status = %s", closedJanuary.Period.Status)
	}
	february, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(February) error = %v", err)
	}
	jan15 := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	originalEntry, err := repo.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		EntryType:         domain.FinancialEntryPaymentCredit,
		Direction:         domain.FinancialDirectionIn,
		AmountMinor:       50_000_000,
		Currency:          "IDR",
		OccurredAt:        jan15.Add(3 * time.Hour),
		EffectiveDate:     jan15,
		Source:            domain.FinancialEntrySourceManual,
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         "late-data-original:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry(original) error = %v", err)
	}
	policy := domain.LateDataMaterialityPolicy{AmountMinor: 10_000_000, PercentBps: 100, RecordCount: 10}
	audit := testAuditInfo()

	small, err := repo.ClassifyLateData(ctx, repository.ClassifyLateDataParams{
		Tenant:                   tenant,
		OriginalPeriodID:         january.ID,
		OriginalFinancialEntryID: originalEntry.ID,
		AmountMinor:              100_000,
		Direction:                domain.FinancialDirectionIn,
		RecordCount:              1,
		Reason:                   "data terlambat kecil",
		Evidence:                 json.RawMessage(`{"source":"report"}`),
		Policy:                   policy,
		Audit:                    audit,
	})
	if err != nil {
		t.Fatalf("ClassifyLateData(small) error = %v", err)
	}
	if small.Classification != domain.LateDataClassificationPriorPeriodAdjustment || small.Materiality.Material ||
		small.Adjustment == nil || small.Reopen != nil {
		t.Fatalf("small result = %+v", small)
	}
	if small.Materiality.PeriodGrossMinor != 50_000_000 || small.Materiality.PercentThresholdMet {
		t.Errorf("materiality = %+v", small.Materiality)
	}
	adjustment := *small.Adjustment
	if adjustment.OriginalPeriodID != january.ID || adjustment.TargetPeriodID != february.ID ||
		adjustment.OriginalFinancialEntryID != originalEntry.ID || adjustment.ProviderAccountID != account.ID ||
		adjustment.AmountMinor != 100_000 || adjustment.Currency != "IDR" || adjustment.Direction != domain.FinancialDirectionIn ||
		adjustment.Reason != "data terlambat kecil" {
		t.Errorf("adjustment = %+v", adjustment)
	}
	if adjustment.CreatedBy == nil || audit.ActorID == nil || *adjustment.CreatedBy != *audit.ActorID {
		t.Errorf("adjustment created_by = %v", adjustment.CreatedBy)
	}
	adjustmentEntry, err := repo.GetFinancialEntry(ctx, tenant, adjustment.FinancialEntryID)
	if err != nil {
		t.Fatalf("GetFinancialEntry(adjustment) error = %v", err)
	}
	if adjustmentEntry.EntryType != domain.FinancialEntryAdjustmentCredit ||
		adjustmentEntry.Direction != domain.FinancialDirectionIn ||
		adjustmentEntry.AmountMinor != 100_000 || adjustmentEntry.Currency != "IDR" ||
		adjustmentEntry.Source != domain.FinancialEntrySourceManual ||
		adjustmentEntry.Status != domain.FinancialEntryStatusActive ||
		!domain.PeriodContainsDate(february, adjustmentEntry.EffectiveDate) {
		t.Errorf("adjustment entry = %+v", adjustmentEntry)
	}
	if !strings.Contains(string(adjustmentEntry.Provenance), january.ID.String()) ||
		!strings.Contains(string(adjustmentEntry.Provenance), originalEntry.ID.String()) {
		t.Errorf("adjustment provenance = %s", adjustmentEntry.Provenance)
	}
	afterAdjustment, err := repo.GetPeriod(ctx, tenant, january.ID)
	if err != nil {
		t.Fatalf("GetPeriod(january) error = %v", err)
	}
	if afterAdjustment.Status != domain.PeriodStatusClosed || afterAdjustment.Version != closedJanuary.Period.Version {
		t.Errorf("original period changed: %+v", afterAdjustment)
	}
	originalAfter, err := repo.GetFinancialEntry(ctx, tenant, originalEntry.ID)
	if err != nil || originalAfter.AmountMinor != 50_000_000 || originalAfter.Status != domain.FinancialEntryStatusActive {
		t.Errorf("original entry changed: %+v err=%v", originalAfter, err)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "prior_period_adjustment", adjustment.ID)
	if err != nil || len(events) != 1 || events[0].Action != "prior_period_adjustment.create" {
		t.Fatalf("adjustment audit events = %+v err=%v", events, err)
	}
	if !strings.Contains(string(events[0].After), january.ID.String()) || !strings.Contains(string(events[0].After), adjustment.FinancialEntryID.String()) {
		t.Errorf("adjustment audit after = %s", events[0].After)
	}

	outsideEntry, err := repo.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		EntryType:         domain.FinancialEntryPaymentCredit,
		Direction:         domain.FinancialDirectionIn,
		AmountMinor:       1_000_000,
		Currency:          "IDR",
		OccurredAt:        time.Date(2026, 2, 1, 1, 0, 0, 0, time.UTC),
		EffectiveDate:     time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		Source:            domain.FinancialEntrySourceManual,
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         "late-data-outside:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry(outside) error = %v", err)
	}
	if _, err := repo.ClassifyLateData(ctx, repository.ClassifyLateDataParams{
		Tenant: tenant, OriginalPeriodID: january.ID, OriginalFinancialEntryID: outsideEntry.ID,
		AmountMinor: 100_000, Direction: domain.FinancialDirectionIn, RecordCount: 1,
		Reason: "di luar periode", Policy: policy, Audit: audit,
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("late data outside original period error = %v, want ErrInvalidReference", err)
	}

	material, err := repo.ClassifyLateData(ctx, repository.ClassifyLateDataParams{
		Tenant:                   tenant,
		OriginalPeriodID:         january.ID,
		OriginalFinancialEntryID: originalEntry.ID,
		AmountMinor:              10_000_000,
		Direction:                domain.FinancialDirectionOut,
		RecordCount:              1,
		Reason:                   "data material",
		Evidence:                 json.RawMessage(`{"source":"provider"}`),
		Policy:                   policy,
		Audit:                    audit,
	})
	if err != nil {
		t.Fatalf("ClassifyLateData(material) error = %v", err)
	}
	if material.Classification != domain.LateDataClassificationReopenCandidate || !material.Materiality.AmountThresholdMet ||
		material.Adjustment != nil || material.Reopen == nil {
		t.Fatalf("material result = %+v", material)
	}
	if material.Reopen.Period.Status != domain.PeriodStatusPendingReopen ||
		material.Reopen.Approval.Status != domain.ApprovalStatusPending ||
		material.Reopen.Approval.EntityType != domain.ApprovalEntityPeriodReopen {
		t.Errorf("reopen = %+v", material.Reopen)
	}
	loaded, err := repo.GetPeriod(ctx, tenant, january.ID)
	if err != nil || loaded.Status != domain.PeriodStatusPendingReopen || loaded.Version != closedJanuary.Period.Version+1 {
		t.Errorf("loaded january = %+v err=%v", loaded, err)
	}
	if _, err := repo.ClassifyLateData(ctx, repository.ClassifyLateDataParams{
		Tenant: tenant, OriginalPeriodID: january.ID, OriginalFinancialEntryID: originalEntry.ID,
		AmountMinor: 100_000, Direction: domain.FinancialDirectionIn, RecordCount: 1,
		Reason: "already pending", Policy: policy, Audit: audit,
	}); !errors.Is(err, repository.ErrPeriodLateDataNotAllowed) {
		t.Errorf("late data on pending period error = %v, want ErrPeriodLateDataNotAllowed", err)
	}
	if _, err := repo.ClassifyLateData(ctx, repository.ClassifyLateDataParams{
		Tenant: tenant, OriginalPeriodID: february.ID, OriginalFinancialEntryID: outsideEntry.ID,
		AmountMinor: 100_000, Direction: domain.FinancialDirectionIn, RecordCount: 1,
		Reason: "open period", Policy: policy, Audit: audit,
	}); !errors.Is(err, repository.ErrPeriodLateDataNotAllowed) {
		t.Errorf("late data on open period error = %v, want ErrPeriodLateDataNotAllowed", err)
	}

	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "No Open Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	otherAccount := newProviderAccount(t, repo, otherTenant)
	otherPeriod, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    otherTenant,
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(other) error = %v", err)
	}
	if _, err := repo.ClosePeriod(ctx, repository.ClosePeriodParams{Tenant: otherTenant, ID: otherPeriod.ID, Audit: testAuditInfo()}); err != nil {
		t.Fatalf("ClosePeriod(other) error = %v", err)
	}
	otherEntry, err := repo.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
		Tenant: otherTenant, ProviderAccountID: otherAccount.ID,
		EntryType: domain.FinancialEntryPaymentCredit, Direction: domain.FinancialDirectionIn,
		AmountMinor: 1_000_000, Currency: "IDR", OccurredAt: jan15, EffectiveDate: jan15,
		Source: domain.FinancialEntrySourceManual, Status: domain.FinancialEntryStatusActive,
		SourceKey: "late-data-other:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry(other) error = %v", err)
	}
	if _, err := repo.ClassifyLateData(ctx, repository.ClassifyLateDataParams{
		Tenant: otherTenant, OriginalPeriodID: otherPeriod.ID, OriginalFinancialEntryID: otherEntry.ID,
		AmountMinor: 100_000, Direction: domain.FinancialDirectionIn, RecordCount: 1,
		Reason: "tanpa periode open", Policy: policy, Audit: audit,
	}); !errors.Is(err, repository.ErrNoOpenPeriodForLateData) {
		t.Errorf("late data without open period error = %v, want ErrNoOpenPeriodForLateData", err)
	}
	if _, err := repo.ClassifyLateData(ctx, repository.ClassifyLateDataParams{
		Tenant: otherTenant, OriginalPeriodID: january.ID, OriginalFinancialEntryID: originalEntry.ID,
		AmountMinor: 100_000, Direction: domain.FinancialDirectionIn, RecordCount: 1,
		Reason: "cross org", Policy: policy, Audit: audit,
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("cross-org late data error = %v, want ErrNotFound", err)
	}
}
