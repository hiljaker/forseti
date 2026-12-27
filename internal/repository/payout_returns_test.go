package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/settlement"
)

func TestPayoutReturnFullReopensMatchesAndCarriesForward(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payout := createBetaPayout(t, fixture, 100_000)
	advancePayoutToPaidOut(t, repo, fixture, payout.ID)
	credit := payoutBankCredit(t, fixture, 100_000)
	matchID := linkBankMatch(t, fixture, credit.ID, payout.ID, 100_000)

	result, err := repo.ReturnPayout(ctx, repository.ReturnPayoutParams{
		Tenant:        fixture.tenant,
		PayoutID:      payout.ID,
		AmountMinor:   100_000,
		EffectiveDate: fixture.occurredAt,
		Reason:        "bank returned payout",
		ActorType:     domain.AuditActorUser,
		ActorID:       testAuditInfo().ActorID,
		Audit:         testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ReturnPayout() error = %v", err)
	}
	if result.Payout.Status != domain.PayoutStatusReturned {
		t.Errorf("status = %s, want returned", result.Payout.Status)
	}
	if result.Return.AmountMinor != 100_000 || result.Return.BankEntryID == uuid.Nil {
		t.Errorf("return = %+v", result.Return)
	}
	if result.CarryForwardMinor != 100_000 {
		t.Errorf("carry forward = %d, want 100000", result.CarryForwardMinor)
	}
	if result.ReversedMatches != 1 {
		t.Errorf("reversed matches = %d, want 1", result.ReversedMatches)
	}
	entry, err := repo.GetBankEntry(ctx, fixture.tenant, result.Return.BankEntryID)
	if err != nil {
		t.Fatalf("GetBankEntry() error = %v", err)
	}
	if entry.EntryType != domain.BankEntryTypeReturnDebit || entry.Direction != domain.BankDirectionOut {
		t.Errorf("bank entry = %+v, want bank_return_debit out", entry)
	}
	var status string
	if err := testPool.QueryRow(ctx, `SELECT status FROM bank_matches WHERE id = $1`, matchID.String()).Scan(&status); err != nil {
		t.Fatalf("query bank match: %v", err)
	}
	if status != "reversed" {
		t.Errorf("bank match status = %q, want reversed", status)
	}

	if _, err := repo.ReturnPayout(ctx, repository.ReturnPayoutParams{
		Tenant:        fixture.tenant,
		PayoutID:      payout.ID,
		AmountMinor:   10_000,
		EffectiveDate: fixture.occurredAt,
		ActorType:     domain.AuditActorUser,
		ActorID:       testAuditInfo().ActorID,
		Audit:         testAuditInfo(),
	}); !errors.Is(err, repository.ErrInvalidReference) && !errors.Is(err, repository.ErrOverAllocation) {
		t.Errorf("ReturnPayout(second) error = %v, want state or over-allocation error", err)
	}

	next := createBetaPayout(t, fixture, 100_000)
	if next.AmountMinor != 200_000 || next.CarryForwardMinor != 100_000 {
		t.Errorf("next payout = %+v, want amount 200000 with carry 100000", next)
	}
	balance, err := repo.GetPayoutCarryForwardBalance(ctx, fixture.tenant, fixture.account.ID, "IDR")
	if err != nil {
		t.Fatalf("GetPayoutCarryForwardBalance() error = %v", err)
	}
	if balance != 0 {
		t.Errorf("carry balance = %d, want 0", balance)
	}
}

func TestPayoutReturnPartialOpensException(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	payout := createBetaPayout(t, fixture, 100_000)
	advancePayoutToPaidOut(t, repo, fixture, payout.ID)

	first, err := repo.ReturnPayout(ctx, repository.ReturnPayoutParams{
		Tenant:        fixture.tenant,
		PayoutID:      payout.ID,
		AmountMinor:   40_000,
		EffectiveDate: fixture.occurredAt,
		ActorType:     domain.AuditActorUser,
		ActorID:       testAuditInfo().ActorID,
		Audit:         testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ReturnPayout(first) error = %v", err)
	}
	if first.Payout.Status != domain.PayoutStatusPaidOut {
		t.Errorf("status after partial = %s, want paid_out", first.Payout.Status)
	}
	if first.Exception == nil || first.Exception.AmountMinor == nil || *first.Exception.AmountMinor != 60_000 {
		t.Errorf("partial exception = %+v, want 60000 remaining", first.Exception)
	}

	second, err := repo.ReturnPayout(ctx, repository.ReturnPayoutParams{
		Tenant:        fixture.tenant,
		PayoutID:      payout.ID,
		AmountMinor:   60_000,
		EffectiveDate: fixture.occurredAt,
		ActorType:     domain.AuditActorUser,
		ActorID:       testAuditInfo().ActorID,
		Audit:         testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ReturnPayout(second) error = %v", err)
	}
	if second.Payout.Status != domain.PayoutStatusReturned {
		t.Errorf("status after full = %s, want returned", second.Payout.Status)
	}
	if second.CarryForwardMinor != 100_000 {
		t.Errorf("carry = %d, want 100000", second.CarryForwardMinor)
	}
	var open int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM exception_cases WHERE organization_id = $1 AND type = 'payout_partial_return' AND entity_id = $2 AND status = 'open'`, fixture.tenant.OrganizationID(), payout.ID).Scan(&open); err != nil {
		t.Fatalf("query exception: %v", err)
	}
	if open != 0 {
		t.Errorf("open partial return exceptions = %d, want 0", open)
	}
}

func TestPayoutNegativePayableCarriesToNextPayout(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newPayoutFixture(t, repo)
	ctx := context.Background()
	createPayoutReservePolicy(t, fixture)
	payment := payoutBatchEntry(t, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := payoutBatchEntry(t, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 1_000_000)
	batch, err := settlement.NewService(repo).CreateBatch(ctx, fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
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

	_, err = repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		SettlementBatchID: &batch.Batch.ID,
		PayoutRef:         "PO-NEG-" + uuid.NewString(),
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceReport,
		Audit:             testAuditInfo(),
	})
	var negative *repository.NegativePayoutError
	if !errors.As(err, &negative) {
		t.Fatalf("CreatePayout(negative) error = %v, want NegativePayoutError", err)
	}
	if negative.CarryForwardMinor != -50_000 {
		t.Errorf("carry = %d, want -50000", negative.CarryForwardMinor)
	}
	balance, err := repo.GetPayoutCarryForwardBalance(ctx, fixture.tenant, fixture.account.ID, "IDR")
	if err != nil {
		t.Fatalf("GetPayoutCarryForwardBalance() error = %v", err)
	}
	if balance != -50_000 {
		t.Errorf("balance = %d, want -50000", balance)
	}

	if _, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		PayoutRef:         "PO-NEG-BETA-1",
		AmountMinor:       30_000,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	}); !errors.As(err, &negative) {
		t.Errorf("CreatePayout(30k) error = %v, want NegativePayoutError", err)
	}
	balance, _ = repo.GetPayoutCarryForwardBalance(ctx, fixture.tenant, fixture.account.ID, "IDR")
	if balance != -20_000 {
		t.Errorf("balance = %d, want -20000", balance)
	}

	next, err := repo.CreatePayout(ctx, repository.CreatePayoutParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     fixture.bank.ID,
		PayoutRef:         "PO-NEG-BETA-2",
		AmountMinor:       100_000,
		Currency:          "IDR",
		OccurredAt:        fixture.occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreatePayout(next) error = %v", err)
	}
	if next.AmountMinor != 80_000 || next.CarryForwardMinor != -20_000 {
		t.Errorf("next payout = %+v, want amount 80000 carry -20000", next)
	}
	balance, _ = repo.GetPayoutCarryForwardBalance(ctx, fixture.tenant, fixture.account.ID, "IDR")
	if balance != 0 {
		t.Errorf("balance = %d, want 0", balance)
	}
}

func advancePayoutToPaidOut(t *testing.T, repo *repository.Repository, fixture payoutFixture, payoutID uuid.UUID) {
	t.Helper()
	if _, err := repo.UpdatePayoutStatus(context.Background(), repository.UpdatePayoutStatusParams{
		Tenant: fixture.tenant,
		ID:     payoutID,
		Status: domain.PayoutStatusInitiated,
		Audit:  testAuditInfo(),
	}); err != nil {
		t.Fatalf("UpdatePayoutStatus(initiated) error = %v", err)
	}
	if _, err := repo.UpdatePayoutStatus(context.Background(), repository.UpdatePayoutStatusParams{
		Tenant: fixture.tenant,
		ID:     payoutID,
		Status: domain.PayoutStatusPaidOut,
		Audit:  testAuditInfo(),
	}); err != nil {
		t.Fatalf("UpdatePayoutStatus(paid_out) error = %v", err)
	}
}

func payoutBankCredit(t *testing.T, fixture payoutFixture, amount int64) domain.BankEntry {
	t.Helper()
	entry, _, err := fixture.repo.CreateBankEntryIfAbsent(context.Background(), repository.CreateBankEntryParams{
		Tenant:        fixture.tenant,
		BankAccountID: fixture.bank.ID,
		EntryType:     domain.BankEntryTypeCredit,
		Direction:     domain.BankDirectionIn,
		AmountMinor:   amount,
		Currency:      "IDR",
		EffectiveDate: fixture.occurredAt,
		Reference:     "CREDIT-" + uuid.NewString(),
		Status:        "active",
	})
	if err != nil {
		t.Fatalf("CreateBankEntryIfAbsent() error = %v", err)
	}
	return entry
}

func linkBankMatch(t *testing.T, fixture payoutFixture, bankEntryID, payoutID uuid.UUID, amount int64) uuid.UUID {
	t.Helper()
	matchID := uuid.New()
	_, err := testPool.Exec(context.Background(), `INSERT INTO bank_matches (
		id, organization_id, bank_entry_id, payout_id, amount_minor,
		actor_type, status, evidence
	) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 'system', 'active', '{}'::jsonb)`,
		matchID.String(), fixture.tenant.OrganizationID().String(), bankEntryID.String(), payoutID.String(), amount)
	if err != nil {
		t.Fatalf("insert bank match: %v", err)
	}
	return matchID
}
