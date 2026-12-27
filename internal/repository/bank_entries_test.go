package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestBankRunMatchesPayoutRecord(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payoutRef := "PO-MATCH-" + uuid.NewString()
	payout, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		PayoutRef:         payoutRef,
		AmountMinor:       1_000_000,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreatePayout() error = %v", err)
	}
	createBankCredit(t, fixture, 1_000_000, payoutRef, fixture.occurredAt)
	createBankMatchingRule(t, fixture)

	run := processBankRun(t, repo, fixture)
	matches, err := repo.ListBankMatchesByRun(ctx, fixture.tenant, run.ID)
	if err != nil {
		t.Fatalf("ListBankMatchesByRun() error = %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(matches))
	}
	if matches[0].PayoutID == nil || *matches[0].PayoutID != payout.ID {
		t.Errorf("payout_id = %+v, want %s", matches[0].PayoutID, payout.ID)
	}
	if matches[0].FinancialEntryID != nil {
		t.Errorf("financial_entry_id = %+v, want nil for payout target", matches[0].FinancialEntryID)
	}
	payouts, err := repo.ListPayoutDebitsForMatching(ctx, fixture.tenant, fixture.account.ID, fixture.occurredAt.AddDate(0, 0, -1), fixture.occurredAt.AddDate(0, 0, 1))
	if err != nil {
		t.Fatalf("ListPayoutDebitsForMatching() error = %v", err)
	}
	if len(payouts) != 1 || payouts[0].MatchedMinor != 1_000_000 {
		t.Errorf("payout matching inputs = %+v", payouts)
	}
}

func TestBankRunSplitsOnePayoutAcrossCredits(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payoutRef := "PO-SPLIT-" + uuid.NewString()
	payout, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		PayoutRef:         payoutRef,
		AmountMinor:       1_000_000,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreatePayout() error = %v", err)
	}
	createBankCredit(t, fixture, 600_000, payoutRef, fixture.occurredAt)
	createBankCredit(t, fixture, 400_000, payoutRef, fixture.occurredAt)
	createBankMatchingRule(t, fixture)

	run := processBankRun(t, repo, fixture)
	matches, err := repo.ListBankMatchesByRun(ctx, fixture.tenant, run.ID)
	if err != nil {
		t.Fatalf("ListBankMatchesByRun() error = %v", err)
	}
	if len(matches) != 2 {
		t.Fatalf("matches = %d, want 2", len(matches))
	}
	var total int64
	for _, match := range matches {
		total += match.AmountMinor
		if match.PayoutID == nil || *match.PayoutID != payout.ID {
			t.Errorf("payout_id = %+v, want %s", match.PayoutID, payout.ID)
		}
	}
	if total != 1_000_000 {
		t.Errorf("matched total = %d, want 1000000", total)
	}
}

func TestBankEntriesListAndTotals(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	createBankEntry(t, fixture, domain.BankEntryTypeCredit, domain.BankDirectionIn, 1_000_000)
	createBankEntry(t, fixture, domain.BankEntryTypeFeeDebit, domain.BankDirectionOut, 5_000)
	createBankEntry(t, fixture, domain.BankEntryTypeReturnDebit, domain.BankDirectionOut, 100_000)
	createBankEntry(t, fixture, domain.BankEntryTypeAdjustmentCredit, domain.BankDirectionIn, 10_000)
	createBankEntry(t, fixture, domain.BankEntryTypeAdjustmentDebit, domain.BankDirectionOut, 2_000)

	feeType := domain.BankEntryTypeFeeDebit
	entries, err := repo.ListBankEntries(ctx, repository.ListBankEntriesParams{
		Tenant:        fixture.tenant,
		BankAccountID: &fixture.bank.ID,
		EntryType:     &feeType,
		From:          &fixture.occurredAt,
		To:            &fixture.occurredAt,
		Limit:         10,
	})
	if err != nil {
		t.Fatalf("ListBankEntries() error = %v", err)
	}
	if len(entries) != 1 || entries[0].AmountMinor != 5_000 {
		t.Errorf("fee entries = %+v", entries)
	}
	totals, err := repo.SumBankEntriesByType(ctx, fixture.tenant, fixture.bank.ID, fixture.occurredAt, fixture.occurredAt)
	if err != nil {
		t.Fatalf("SumBankEntriesByType() error = %v", err)
	}
	byType := make(map[domain.BankEntryType]int64, len(totals))
	for _, total := range totals {
		byType[total.EntryType] = total.Total
	}
	if byType[domain.BankEntryTypeCredit] != 1_000_000 ||
		byType[domain.BankEntryTypeFeeDebit] != 5_000 ||
		byType[domain.BankEntryTypeReturnDebit] != 100_000 ||
		byType[domain.BankEntryTypeAdjustmentCredit] != 10_000 ||
		byType[domain.BankEntryTypeAdjustmentDebit] != 2_000 {
		t.Errorf("totals = %+v", byType)
	}
}

func createBankCredit(t *testing.T, fixture payoutFixture, amount int64, reference string, effectiveDate time.Time) domain.BankEntry {
	t.Helper()
	entry, _, err := fixture.repo.CreateBankEntryIfAbsent(context.Background(), repository.CreateBankEntryParams{
		Tenant:        fixture.tenant,
		BankAccountID: fixture.bank.ID,
		EntryType:     domain.BankEntryTypeCredit,
		Direction:     domain.BankDirectionIn,
		AmountMinor:   amount,
		Currency:      "IDR",
		EffectiveDate: effectiveDate,
		Reference:     reference,
		Status:        "active",
	})
	if err != nil {
		t.Fatalf("CreateBankEntryIfAbsent(credit) error = %v", err)
	}
	return entry
}

func createBankEntry(t *testing.T, fixture payoutFixture, entryType domain.BankEntryType, direction domain.BankDirection, amount int64) domain.BankEntry {
	t.Helper()
	entry, _, err := fixture.repo.CreateBankEntryIfAbsent(context.Background(), repository.CreateBankEntryParams{
		Tenant:        fixture.tenant,
		BankAccountID: fixture.bank.ID,
		EntryType:     entryType,
		Direction:     direction,
		AmountMinor:   amount,
		Currency:      "IDR",
		EffectiveDate: fixture.occurredAt,
		Reference:     string(entryType) + "-" + uuid.NewString(),
		Status:        "active",
	})
	if err != nil {
		t.Fatalf("CreateBankEntryIfAbsent(%s) error = %v", entryType, err)
	}
	return entry
}

func createBankMatchingRule(t *testing.T, fixture payoutFixture) {
	t.Helper()
	_, err := fixture.repo.CreateMatchingRule(context.Background(), repository.CreateMatchingRuleParams{
		Tenant:     fixture.tenant,
		Layer:      domain.RuleLayerBank,
		Name:       "bank-reference-" + uuid.NewString(),
		Priority:   1,
		Conditions: []byte(`[{"field":"reference_match","operator":"eq","value":true}]`),
		MatchType:  domain.MatchTypeExact,
		Audit:      testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule(bank) error = %v", err)
	}
}

func processBankRun(t *testing.T, repo *repository.Repository, fixture payoutFixture) domain.ReconciliationRun {
	t.Helper()
	service := matching.NewRunService(repo)
	run, err := service.CreateRun(context.Background(), fixture.tenant, matching.AuditInfo{ActorType: domain.AuditActorSystem}, matching.CreateRunInput{
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     &fixture.bank.ID,
		Layer:             domain.RuleLayerBank,
		From:              fixture.occurredAt.AddDate(0, 0, -1),
		To:                fixture.occurredAt.AddDate(0, 0, 1),
	})
	if err != nil {
		t.Fatalf("CreateRun(bank) error = %v", err)
	}
	if err := service.ProcessRun(context.Background(), fixture.tenant, run.ID); err != nil {
		t.Fatalf("ProcessRun(bank) error = %v", err)
	}
	return run
}
