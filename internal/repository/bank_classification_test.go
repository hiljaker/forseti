package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestClassifyBankEntryFeeAndReturn(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payout := createBetaPayout(t, fixture, 100_000)
	advancePayoutToPaidOut(t, repo, fixture, payout.ID)
	entry := createBankEntry(t, fixture, domain.BankEntryTypeAdjustmentDebit, domain.BankDirectionOut, 100_000)

	classified, err := repo.ClassifyBankEntry(ctx, repository.ClassifyBankEntryParams{
		Tenant:    fixture.tenant,
		ID:        entry.ID,
		EntryType: domain.BankEntryTypeFeeDebit,
		Reason:    "bank transfer fee",
		Audit:     testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ClassifyBankEntry(fee) error = %v", err)
	}
	if classified.EntryType != domain.BankEntryTypeFeeDebit {
		t.Errorf("entry type = %s, want bank_fee_debit", classified.EntryType)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, fixture.tenant, "bank_entry", entry.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 1 || events[0].Action != "bank_entry.classify" {
		t.Errorf("audit events = %+v", events)
	}

	returned, err := repo.ClassifyBankEntry(ctx, repository.ClassifyBankEntryParams{
		Tenant:    fixture.tenant,
		ID:        entry.ID,
		EntryType: domain.BankEntryTypeReturnDebit,
		PayoutID:  &payout.ID,
		Reason:    "bank returned payout",
		Audit:     testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ClassifyBankEntry(return) error = %v", err)
	}
	if returned.EntryType != domain.BankEntryTypeReturnDebit {
		t.Errorf("entry type = %s", returned.EntryType)
	}
	loaded, err := repo.GetPayout(ctx, fixture.tenant, payout.ID)
	if err != nil {
		t.Fatalf("GetPayout() error = %v", err)
	}
	if loaded.Status != domain.PayoutStatusReturned {
		t.Errorf("payout status = %s, want returned", loaded.Status)
	}
	balance, err := repo.GetPayoutCarryForwardBalance(ctx, fixture.tenant, fixture.account.ID, "IDR")
	if err != nil {
		t.Fatalf("GetPayoutCarryForwardBalance() error = %v", err)
	}
	if balance != 100_000 {
		t.Errorf("carry balance = %d, want 100000", balance)
	}
}

func TestClassifyBankEntryRejectsInvalidDirection(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	credit := payoutBankCredit(t, fixture, 100_000)
	if _, err := repo.ClassifyBankEntry(ctx, repository.ClassifyBankEntryParams{
		Tenant:    fixture.tenant,
		ID:        credit.ID,
		EntryType: domain.BankEntryTypeFeeDebit,
		Reason:    "wrong direction",
		Audit:     testAuditInfo(),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("ClassifyBankEntry(credit->fee) error = %v, want ErrInvalidReference", err)
	}
	entry := createBankEntry(t, fixture, domain.BankEntryTypeAdjustmentDebit, domain.BankDirectionOut, 10_000)
	if _, err := repo.ClassifyBankEntry(ctx, repository.ClassifyBankEntryParams{
		Tenant:    fixture.tenant,
		ID:        entry.ID,
		EntryType: domain.BankEntryTypeReturnDebit,
		Reason:    "return without payout",
		Audit:     testAuditInfo(),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("ClassifyBankEntry(return without payout) error = %v, want ErrInvalidReference", err)
	}
}

func TestCheckBankStatementBalancesCreatesException(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Balance Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank Balance",
		AccountNumberMasked: "****1234",
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}
	rawSourceID := uuid.New()
	importBatch, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:        tenant,
		RawSourceID:   rawSourceID,
		SourceType:    domain.ImportSourceTypeBankStatement,
		BankAccountID: &account.ID,
		Filename:      "statement.csv",
		Checksum:      "checksum-" + uuid.NewString(),
		StorageURI:    "s3://bucket/statement.csv",
		ContentType:   "text/csv",
		SizeBytes:     100,
		Audit:         testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateImport() error = %v", err)
	}
	period := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	statement, _, err := repo.CreateBankStatementIfAbsent(ctx, repository.CreateBankStatementParams{
		Tenant:        tenant,
		BankAccountID: account.ID,
		StatementRef:  "statement",
		PeriodStart:   period,
		PeriodEnd:     period,
		Checksum:      importBatch.Checksum,
		RawSourceID:   rawSourceID,
		ImportBatchID: importBatch.ID,
		Status:        domain.ImportStatusParsing,
	})
	if err != nil {
		t.Fatalf("CreateBankStatementIfAbsent() error = %v", err)
	}

	balance1 := int64(1_000)
	if _, _, err := repo.CreateBankStatementEntryIfAbsent(ctx, repository.CreateBankStatementEntryParams{
		Tenant:          tenant,
		BankStatementID: statement.ID,
		RowNumber:       1,
		BookingDate:     &period,
		EffectiveDate:   period,
		Direction:       domain.BankDirectionIn,
		AmountMinor:     1_000,
		Currency:        "IDR",
		BalanceMinor:    &balance1,
		RowHash:         "row-1",
		RawSourceID:     rawSourceID,
		ImportBatchID:   importBatch.ID,
		RawRowID:        "row-1",
		Status:          "unmatched",
	}); err != nil {
		t.Fatalf("CreateBankStatementEntryIfAbsent(1) error = %v", err)
	}
	balance2 := int64(700)
	if _, _, err := repo.CreateBankStatementEntryIfAbsent(ctx, repository.CreateBankStatementEntryParams{
		Tenant:          tenant,
		BankStatementID: statement.ID,
		RowNumber:       2,
		BookingDate:     &period,
		EffectiveDate:   period,
		Direction:       domain.BankDirectionOut,
		AmountMinor:     400,
		Currency:        "IDR",
		BalanceMinor:    &balance2,
		RowHash:         "row-2",
		RawSourceID:     rawSourceID,
		ImportBatchID:   importBatch.ID,
		RawRowID:        "row-2",
		Status:          "unmatched",
	}); err != nil {
		t.Fatalf("CreateBankStatementEntryIfAbsent(2) error = %v", err)
	}

	first, err := repo.CheckBankStatementBalances(ctx, tenant, statement.ID)
	if err != nil {
		t.Fatalf("CheckBankStatementBalances() error = %v", err)
	}
	if first == nil || first.Type != "bank_balance_mismatch" || first.AmountMinor == nil || *first.AmountMinor != 100 {
		t.Fatalf("exception = %+v, want bank_balance_mismatch 100", first)
	}
	second, err := repo.CheckBankStatementBalances(ctx, tenant, statement.ID)
	if err != nil {
		t.Fatalf("CheckBankStatementBalances(second) error = %v", err)
	}
	if second == nil || second.ID != first.ID {
		t.Errorf("second exception = %+v, want idempotent %s", second, first.ID)
	}
}
