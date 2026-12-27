package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/reserve"
	"github.com/hiljaker/forsetti/internal/settlement"
)

type reserveFixture struct {
	repo    *repository.Repository
	tenant  repository.Tenant
	account domain.ProviderAccount
	policy  domain.ReservePolicy
}

func newReserveFixture(t *testing.T, repo *repository.Repository) reserveFixture {
	t.Helper()
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Reserve Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	policy, err := repo.CreateReservePolicy(ctx, repository.CreateReservePolicyParams{
		Tenant:               tenant,
		ProviderAccountID:    account.ID,
		Basis:                domain.ReserveBasisGross,
		Rate:                 domain.Rate("0.0500"),
		ReleaseDelayDays:     90,
		ReleaseFrequency:     domain.ReleaseFrequencyMonthly,
		MinimumBalanceMinor:  0,
		AllowedNegativeMinor: 0,
		EffectiveFrom:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Audit:                testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy() error = %v", err)
	}
	return reserveFixture{repo: repo, tenant: tenant, account: account, policy: policy}
}

func reserveHold(t *testing.T, fixture reserveFixture, amount int64, sourceKey string) domain.ReserveMovement {
	t.Helper()
	eligible := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	movement, err := fixture.repo.CreateReserveMovement(context.Background(), repository.ReserveMovementParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		ReservePolicyID:   fixture.policy.ID,
		MovementType:      domain.ReserveMovementHold,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       amount,
		Currency:          "IDR",
		EffectiveDate:     time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC),
		ReleaseEligibleAt: &eligible,
		SourceKey:         sourceKey,
		ActorType:         domain.AuditActorSystem,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReserveMovement() error = %v", err)
	}
	return movement
}

func TestReserveMovementAndBalance(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	asOf := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)

	hold := reserveHold(t, fixture, 50_000, "reserve:hold:test:"+uuid.NewString())
	if hold.FinancialEntryID == uuid.Nil || hold.Status != domain.ReserveMovementStatusSettled {
		t.Fatalf("hold = %+v", hold)
	}

	balance, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", asOf)
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != 50_000 || balance.HoldsMinor != 50_000 || balance.CarryForwardMinor != 0 {
		t.Errorf("balance = %+v", balance)
	}

	adjustmentOut, err := repo.CreateReserveMovement(ctx, repository.ReserveMovementParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		ReservePolicyID:   fixture.policy.ID,
		MovementType:      domain.ReserveMovementAdjustment,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       10_000,
		Currency:          "IDR",
		EffectiveDate:     time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC),
		SourceKey:         "reserve:adjustment:out:" + uuid.NewString(),
		ActorType:         domain.AuditActorUser,
		ActorID:           testAuditInfo().ActorID,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReserveMovement(adjustment out) error = %v", err)
	}
	if adjustmentOut.Direction != domain.FinancialDirectionOut {
		t.Errorf("adjustment direction = %q", adjustmentOut.Direction)
	}
	if _, err := repo.CreateReserveMovement(ctx, repository.ReserveMovementParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		ReservePolicyID:   fixture.policy.ID,
		MovementType:      domain.ReserveMovementAdjustment,
		Direction:         domain.FinancialDirectionIn,
		AmountMinor:       3_000,
		Currency:          "IDR",
		EffectiveDate:     time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
		SourceKey:         "reserve:adjustment:in:" + uuid.NewString(),
		ActorType:         domain.AuditActorUser,
		ActorID:           testAuditInfo().ActorID,
		Audit:             testAuditInfo(),
	}); err != nil {
		t.Fatalf("CreateReserveMovement(adjustment in) error = %v", err)
	}

	balance, err = repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", asOf)
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != 57_000 || balance.AdjustmentsMinor != 7_000 {
		t.Errorf("balance = %+v", balance)
	}
}

func TestReserveMovementIdempotentBySourceKey(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	key := "reserve:hold:test:" + uuid.NewString()

	first := reserveHold(t, fixture, 50_000, key)
	second := reserveHold(t, fixture, 50_000, key)
	if first.ID != second.ID {
		t.Errorf("movement id = %s then %s, want same", first.ID, second.ID)
	}
	balance, err := repo.GetReserveBalance(context.Background(), fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != 50_000 {
		t.Errorf("balance = %d, want 50000", balance.BalanceMinor)
	}
}

func TestReservePolicyAtDateKeepsHistory(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	inactive := domain.ConfigStatusInactive
	if _, err := repo.UpdateReservePolicyStatus(ctx, repository.UpdateReservePolicyStatusParams{
		Tenant: fixture.tenant,
		ID:     fixture.policy.ID,
		Status: inactive,
		Audit:  testAuditInfo(),
	}); err != nil {
		t.Fatalf("UpdateReservePolicyStatus() error = %v", err)
	}
	if _, err := repo.GetReservePolicyAtDate(ctx, fixture.tenant, fixture.account.ID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("deactivated-only policy error = %v, want ErrNotFound", err)
	}

	second, err := repo.CreateReservePolicy(ctx, repository.CreateReservePolicyParams{
		Tenant:               fixture.tenant,
		ProviderAccountID:    fixture.account.ID,
		Basis:                domain.ReserveBasisNet,
		Rate:                 domain.Rate("0.0300"),
		ReleaseDelayDays:     60,
		ReleaseFrequency:     domain.ReleaseFrequencyWeekly,
		MinimumBalanceMinor:  10_000,
		AllowedNegativeMinor: 5_000,
		EffectiveFrom:        time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC),
		Audit:                testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy(second) error = %v", err)
	}

	historical, err := repo.GetReservePolicyAtDate(ctx, fixture.tenant, fixture.account.ID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReservePolicyAtDate(historical) error = %v", err)
	}
	if historical.ID != fixture.policy.ID || historical.Version != 1 {
		t.Errorf("historical policy = %+v, want version 1", historical)
	}

	current, err := repo.GetReservePolicyAtDate(ctx, fixture.tenant, fixture.account.ID, time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReservePolicyAtDate(current) error = %v", err)
	}
	if current.ID != second.ID || current.Version != 2 {
		t.Errorf("current policy = %+v, want version 2", current)
	}

	if _, err := repo.GetReservePolicyAtDate(ctx, fixture.tenant, fixture.account.ID, time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("before policy error = %v, want ErrNotFound", err)
	}
}

func TestReserveCrossTenantRejected(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Reserve", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(org.ID)

	if _, err := repo.GetReserveBalance(ctx, otherTenant, fixture.account.ID, "IDR", time.Now()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetReserveBalance(cross-tenant) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetReservePolicyAtDate(ctx, otherTenant, fixture.account.ID, time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetReservePolicyAtDate(cross-tenant) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.CreateReserveMovement(ctx, repository.ReserveMovementParams{
		Tenant:            otherTenant,
		ProviderAccountID: fixture.account.ID,
		ReservePolicyID:   fixture.policy.ID,
		MovementType:      domain.ReserveMovementHold,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       1_000,
		Currency:          "IDR",
		EffectiveDate:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ReleaseEligibleAt: func() *time.Time {
			value := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
			return &value
		}(),
		SourceKey: "reserve:hold:cross:" + uuid.NewString(),
		ActorType: domain.AuditActorSystem,
		Audit:     testAuditInfo(),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreateReserveMovement(cross-tenant) error = %v, want ErrInvalidReference", err)
	}
}

func TestSettlementBatchCreatesReserveHold(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBatchFixture(t, repo)
	ctx := context.Background()
	policy, err := repo.CreateReservePolicy(ctx, repository.CreateReservePolicyParams{
		Tenant:               fixture.tenant,
		ProviderAccountID:    fixture.account.ID,
		Basis:                domain.ReserveBasisGross,
		Rate:                 domain.Rate("0.0500"),
		ReleaseDelayDays:     90,
		ReleaseFrequency:     domain.ReleaseFrequencyMonthly,
		MinimumBalanceMinor:  0,
		AllowedNegativeMinor: 0,
		EffectiveFrom:        fixture.occurredAt,
		Audit:                testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy() error = %v", err)
	}
	payment := batchEntry(t, repo, fixture, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000)
	fee := batchEntry(t, repo, fixture, domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 25_000)
	tax := batchEntry(t, repo, fixture, domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 2_750)

	result, err := fixture.service.CreateBatch(ctx, fixture.tenant, testAuditInfo(), settlement.CreateBatchInput{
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
			{FinancialEntryID: payment.ID, AmountMinor: 1_000_000, Type: domain.SettlementLinePaymentCredit, Direction: domain.FinancialDirectionIn},
			{FinancialEntryID: fee.ID, AmountMinor: 25_000, Type: domain.SettlementLineFeeDebit, Direction: domain.FinancialDirectionOut},
			{FinancialEntryID: tax.ID, AmountMinor: 2_750, Type: domain.SettlementLineTaxDebit, Direction: domain.FinancialDirectionOut},
		},
	})
	if err != nil {
		t.Fatalf("CreateBatch() error = %v", err)
	}
	if result.ReserveHold == nil {
		t.Fatal("ReserveHold = nil, want hold")
	}
	if result.ReserveHold.AmountMinor != 50_000 || result.ReserveHold.ReservePolicyID != policy.ID {
		t.Errorf("ReserveHold = %+v", result.ReserveHold)
	}
	if result.ReserveHold.SourceKey != "reserve:hold:settlement:"+result.Batch.ID.String() {
		t.Errorf("source key = %q", result.ReserveHold.SourceKey)
	}
	balance, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", gmtPlus7Date(fixture.occurredAt))
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != 50_000 {
		t.Errorf("balance = %d, want 50000", balance.BalanceMinor)
	}
	payout, err := settlement.CalculatePayout(settlement.PayoutInput{NetMinor: result.Batch.NetMinor, HoldsMinor: result.ReserveHold.AmountMinor})
	if err != nil {
		t.Fatalf("CalculatePayout() error = %v", err)
	}
	if payout != 922_250 {
		t.Errorf("payout = %d, want 922250", payout)
	}
}

func TestReleaseDueReleasesEligibleHoldIdempotently(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	hold := reserveHold(t, fixture, 50_000, "reserve:hold:release:"+uuid.NewString())
	service := reserve.NewService(repo)

	summary, err := service.ReleaseDue(ctx, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), 100)
	if err != nil {
		t.Fatalf("ReleaseDue() error = %v", err)
	}
	if summary.Released != 1 {
		t.Errorf("summary = %+v, want 1 release", summary)
	}
	balance, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != 0 || balance.ReleasesMinor != 50_000 {
		t.Errorf("balance = %+v", balance)
	}
	movements, err := repo.ListReserveMovements(ctx, repository.ListReserveMovementsParams{
		Tenant: fixture.tenant,
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("ListReserveMovements() error = %v", err)
	}
	var release domain.ReserveMovement
	for _, movement := range movements {
		if movement.MovementType == domain.ReserveMovementRelease {
			release = movement
		}
	}
	if release.ID == uuid.Nil || release.SourceMovementID == nil || *release.SourceMovementID != hold.ID {
		t.Errorf("release = %+v, want linked to hold %s", release, hold.ID)
	}
	if release.Direction != domain.FinancialDirectionIn || release.FinancialEntryID == uuid.Nil {
		t.Errorf("release entry = %+v", release)
	}

	second, err := service.ReleaseDue(ctx, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), 100)
	if err != nil {
		t.Fatalf("ReleaseDue(second) error = %v", err)
	}
	if second.Released != 0 {
		t.Errorf("second summary = %+v, want no release", second)
	}
	balance, err = repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance(second) error = %v", err)
	}
	if balance.ReleasesMinor != 50_000 {
		t.Errorf("releases = %d, want 50000 without duplicate", balance.ReleasesMinor)
	}

	var bankEntries int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM bank_entries WHERE organization_id = $1`, fixture.tenant.OrganizationID()).Scan(&bankEntries); err != nil {
		t.Fatalf("count bank entries: %v", err)
	}
	if bankEntries != 0 {
		t.Errorf("bank entries = %d, want 0 (release is not bank inflow)", bankEntries)
	}
}

func TestApplyHoldWithoutPolicy(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	service := reserve.NewService(repo)
	_, err := service.ApplyHold(context.Background(), fixture.tenant, testAuditInfo(), reserve.HoldInput{
		ProviderAccountID: fixture.account.ID,
		GrossMinor:        1_000_000,
		NetMinor:          972_250,
		Currency:          "IDR",
		OccurredAt:        time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
		SourceRef:         "payout:" + uuid.NewString(),
	})
	if !errors.Is(err, reserve.ErrNoReservePolicy) {
		t.Errorf("ApplyHold(no policy) error = %v, want ErrNoReservePolicy", err)
	}
}

func chargebackEntry(t *testing.T, repo *repository.Repository, fixture reserveFixture, amount int64, occurredAt time.Time) domain.FinancialEntry {
	t.Helper()
	entry, err := repo.CreateFinancialEntry(context.Background(), repository.CreateFinancialEntryParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		EntryType:         domain.FinancialEntryChargebackDebit,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       amount,
		Currency:          "IDR",
		OccurredAt:        occurredAt,
		EffectiveDate:     occurredAt,
		Source:            domain.FinancialEntrySourceManual,
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         "test:chargeback:" + uuid.NewString(),
	})
	if err != nil {
		t.Fatalf("CreateFinancialEntry(chargeback) error = %v", err)
	}
	return entry
}

func TestReserveApplicationCoversChargeback(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	hold := reserveHold(t, fixture, 50_000, "reserve:hold:application:"+uuid.NewString())
	chargeback := chargebackEntry(t, repo, fixture, 20_000, time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC))

	result, err := reserve.NewService(repo).ApplyApplication(ctx, fixture.tenant, testAuditInfo(), reserve.ApplicationInput{
		SourceFinancialEntryID: chargeback.ID,
		AmountMinor:            20_000,
		Currency:               "IDR",
		OccurredAt:             time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("ApplyApplication() error = %v", err)
	}
	if len(result.Movements) != 1 {
		t.Fatalf("movements = %d, want 1", len(result.Movements))
	}
	if result.Movements[0].SourceMovementID == nil || *result.Movements[0].SourceMovementID != hold.ID {
		t.Errorf("application source movement = %+v, want hold %s", result.Movements[0].SourceMovementID, hold.ID)
	}
	if result.Balance.BalanceMinor != 30_000 || result.NegativeMinor != 0 || result.Exception != nil {
		t.Errorf("balance = %+v, negative = %d, exception = %+v", result.Balance, result.NegativeMinor, result.Exception)
	}
	withoutChargeback, err := settlement.CalculatePayout(settlement.PayoutInput{NetMinor: 972_250, HoldsMinor: 50_000})
	if err != nil {
		t.Fatalf("CalculatePayout() error = %v", err)
	}
	withChargeback, err := settlement.CalculatePayout(settlement.PayoutInput{NetMinor: 952_250, HoldsMinor: 50_000, ApplicationsMinor: 20_000})
	if err != nil {
		t.Fatalf("CalculatePayout(chargeback) error = %v", err)
	}
	if withoutChargeback != withChargeback {
		t.Errorf("payout effect not zero: %d vs %d", withoutChargeback, withChargeback)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, fixture.tenant, "reserve_movement", result.Movements[0].ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 1 {
		t.Errorf("application audit events = %d, want 1", len(events))
	}
}

func TestReserveApplicationIdempotent(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	reserveHold(t, fixture, 50_000, "reserve:hold:application-idem:"+uuid.NewString())
	chargeback := chargebackEntry(t, repo, fixture, 20_000, time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC))
	service := reserve.NewService(repo)
	input := reserve.ApplicationInput{
		SourceFinancialEntryID: chargeback.ID,
		AmountMinor:            20_000,
		Currency:               "IDR",
		OccurredAt:             time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
	}
	first, err := service.ApplyApplication(ctx, fixture.tenant, testAuditInfo(), input)
	if err != nil {
		t.Fatalf("ApplyApplication() error = %v", err)
	}
	second, err := service.ApplyApplication(ctx, fixture.tenant, testAuditInfo(), input)
	if err != nil {
		t.Fatalf("ApplyApplication(second) error = %v", err)
	}
	if len(first.Movements) != len(second.Movements) || first.Movements[0].ID != second.Movements[0].ID {
		t.Errorf("second application created duplicate movements: %+v vs %+v", first.Movements, second.Movements)
	}
	balance, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.ApplicationsMinor != 20_000 {
		t.Errorf("applications = %d, want 20000", balance.ApplicationsMinor)
	}
}

func TestReserveApplicationRejectsNonChargebackSource(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	reserveHold(t, fixture, 50_000, "reserve:hold:application-reject:"+uuid.NewString())
	payment := batchEntry(t, repo, batchFixture{tenant: fixture.tenant, account: fixture.account, occurredAt: time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)}, domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 100_000)
	_, err := reserve.NewService(repo).ApplyApplication(ctx, fixture.tenant, testAuditInfo(), reserve.ApplicationInput{
		SourceFinancialEntryID: payment.ID,
		AmountMinor:            10_000,
		Currency:               "IDR",
		OccurredAt:             time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
	})
	if !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("ApplyApplication(payment source) error = %v, want ErrInvalidReference", err)
	}
}
func TestListReserveMovementsFilters(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	reserveHold(t, fixture, 50_000, "reserve:hold:list:"+uuid.NewString())

	movements, err := repo.ListReserveMovements(ctx, repository.ListReserveMovementsParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: &fixture.account.ID,
		MovementType: func() *domain.ReserveMovementType {
			value := domain.ReserveMovementHold
			return &value
		}(),
		Limit: 10,
	})
	if err != nil {
		t.Fatalf("ListReserveMovements() error = %v", err)
	}
	if len(movements) != 1 {
		t.Fatalf("movements = %d, want 1", len(movements))
	}

	balances, err := repo.ListReserveBalances(ctx, repository.ListReserveBalancesParams{
		Tenant: fixture.tenant,
		AsOf:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("ListReserveBalances() error = %v", err)
	}
	if len(balances) != 1 || balances[0].BalanceMinor != 50_000 {
		t.Errorf("balances = %+v", balances)
	}
}

func TestReconcileReserveBalanceMismatchAndMatch(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	reserveHold(t, fixture, 50_000, "reserve:hold:reconcile:"+uuid.NewString())
	asOf := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)

	matched, err := repo.ReconcileReserveBalance(ctx, repository.ReconcileReserveBalanceParams{
		Tenant:               fixture.tenant,
		ProviderAccountID:    fixture.account.ID,
		Currency:             "IDR",
		ReportedBalanceMinor: 50_000,
		AsOf:                 asOf,
		Audit:                testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ReconcileReserveBalance(match) error = %v", err)
	}
	if !matched.Matched || matched.Exception != nil || matched.VarianceMinor != 0 {
		t.Errorf("matched = %+v", matched)
	}

	mismatch, err := repo.ReconcileReserveBalance(ctx, repository.ReconcileReserveBalanceParams{
		Tenant:               fixture.tenant,
		ProviderAccountID:    fixture.account.ID,
		Currency:             "IDR",
		ReportedBalanceMinor: 40_000,
		AsOf:                 asOf,
		Audit:                testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ReconcileReserveBalance(mismatch) error = %v", err)
	}
	if mismatch.Matched || mismatch.VarianceMinor != 10_000 || mismatch.Exception == nil {
		t.Errorf("mismatch = %+v", mismatch)
	}
	if mismatch.Exception.Type != "reserve_mismatch" || mismatch.Exception.AmountMinor == nil || *mismatch.Exception.AmountMinor != 10_000 {
		t.Errorf("exception = %+v", mismatch.Exception)
	}

	again, err := repo.ReconcileReserveBalance(ctx, repository.ReconcileReserveBalanceParams{
		Tenant:               fixture.tenant,
		ProviderAccountID:    fixture.account.ID,
		Currency:             "IDR",
		ReportedBalanceMinor: 40_000,
		AsOf:                 asOf,
		Audit:                testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("ReconcileReserveBalance(retry) error = %v", err)
	}
	if again.Exception == nil || again.Exception.ID != mismatch.Exception.ID {
		t.Errorf("retry exception = %+v, want same %s", again.Exception, mismatch.Exception.ID)
	}

	var exceptionCount int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM exception_cases WHERE organization_id = $1 AND type = 'reserve_mismatch'`, fixture.tenant.OrganizationID()).Scan(&exceptionCount); err != nil {
		t.Fatalf("count exceptions: %v", err)
	}
	if exceptionCount != 1 {
		t.Errorf("reserve_mismatch exceptions = %d, want 1", exceptionCount)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, fixture.tenant, "provider_account", fixture.account.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) < 2 {
		t.Errorf("reconcile audit events = %d, want at least 2", len(events))
	}
}

func reservePolicyVersion(t *testing.T, repo *repository.Repository, fixture reserveFixture, basis domain.ReserveBasis, rate domain.Rate, minimumBalance, allowedNegative int64) domain.ReservePolicy {
	t.Helper()
	policy, err := repo.CreateReservePolicy(context.Background(), repository.CreateReservePolicyParams{
		Tenant:               fixture.tenant,
		ProviderAccountID:    fixture.account.ID,
		Basis:                basis,
		Rate:                 rate,
		ReleaseDelayDays:     90,
		ReleaseFrequency:     domain.ReleaseFrequencyMonthly,
		MinimumBalanceMinor:  minimumBalance,
		AllowedNegativeMinor: allowedNegative,
		EffectiveFrom:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Audit:                testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy(version) error = %v", err)
	}
	return policy
}

func TestReserveApplicationExceedsHoldsCreatesNegative(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	fixture.policy = reservePolicyVersion(t, repo, fixture, domain.ReserveBasisGross, domain.Rate("0.0500"), 0, 0)
	hold := reserveHold(t, fixture, 50_000, "reserve:hold:negative:"+uuid.NewString())
	chargeback := chargebackEntry(t, repo, fixture, 60_000, time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC))

	result, err := reserve.NewService(repo).ApplyApplication(ctx, fixture.tenant, testAuditInfo(), reserve.ApplicationInput{
		SourceFinancialEntryID: chargeback.ID,
		AmountMinor:            60_000,
		Currency:               "IDR",
		OccurredAt:             time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("ApplyApplication() error = %v", err)
	}
	if result.Balance.BalanceMinor != -10_000 || result.NegativeMinor != 10_000 {
		t.Errorf("balance = %+v, negative = %d", result.Balance, result.NegativeMinor)
	}
	if result.Balance.CarryForwardMinor != -10_000 {
		t.Errorf("carry forward = %d, want -10000", result.Balance.CarryForwardMinor)
	}
	if result.Exception == nil || result.Exception.Type != "reserve_negative_exceeded" || result.Exception.Severity != domain.ExceptionSeverityHigh {
		t.Errorf("exception = %+v", result.Exception)
	}
	if len(result.Movements) != 2 {
		t.Fatalf("movements = %d, want 2 (allocated + unallocated)", len(result.Movements))
	}
	var linked, unlinked int64
	for _, movement := range result.Movements {
		if movement.SourceMovementID != nil {
			if *movement.SourceMovementID != hold.ID {
				t.Errorf("linked hold = %s, want %s", *movement.SourceMovementID, hold.ID)
			}
			linked += movement.AmountMinor
		} else {
			unlinked += movement.AmountMinor
		}
	}
	if linked != 50_000 || unlinked != 10_000 {
		t.Errorf("linked/unlinked = %d/%d, want 50000/10000", linked, unlinked)
	}
}

func TestReserveApplicationWithinAllowedNegative(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	fixture.policy = reservePolicyVersion(t, repo, fixture, domain.ReserveBasisGross, domain.Rate("0.0500"), 0, 20_000)
	reserveHold(t, fixture, 50_000, "reserve:hold:allowed-negative:"+uuid.NewString())
	chargeback := chargebackEntry(t, repo, fixture, 60_000, time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC))

	result, err := reserve.NewService(repo).ApplyApplication(ctx, fixture.tenant, testAuditInfo(), reserve.ApplicationInput{
		SourceFinancialEntryID: chargeback.ID,
		AmountMinor:            60_000,
		Currency:               "IDR",
		OccurredAt:             time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("ApplyApplication() error = %v", err)
	}
	if result.Exception == nil || result.Exception.Type != "reserve_negative" || result.Exception.Severity != domain.ExceptionSeverityMedium {
		t.Errorf("exception = %+v", result.Exception)
	}
}

func TestReserveApplicationConcurrentKeepsAllocationWithinHold(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	hold := reserveHold(t, fixture, 50_000, "reserve:hold:concurrent:"+uuid.NewString())
	first := chargebackEntry(t, repo, fixture, 30_000, time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC))
	second := chargebackEntry(t, repo, fixture, 30_000, time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC))
	service := reserve.NewService(repo)

	var wg sync.WaitGroup
	errorsCh := make(chan error, 2)
	for _, source := range []uuid.UUID{first.ID, second.ID} {
		wg.Add(1)
		go func(sourceID uuid.UUID) {
			defer wg.Done()
			_, err := service.ApplyApplication(ctx, fixture.tenant, testAuditInfo(), reserve.ApplicationInput{
				SourceFinancialEntryID: sourceID,
				AmountMinor:            30_000,
				Currency:               "IDR",
				OccurredAt:             time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
			})
			errorsCh <- err
		}(source)
	}
	wg.Wait()
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatalf("ApplyApplication(concurrent) error = %v", err)
		}
	}

	movements, err := repo.ListReserveMovements(ctx, repository.ListReserveMovementsParams{
		Tenant:       fixture.tenant,
		MovementType: func() *domain.ReserveMovementType { value := domain.ReserveMovementApplication; return &value }(),
		Limit:        10,
	})
	if err != nil {
		t.Fatalf("ListReserveMovements() error = %v", err)
	}
	var linked, unlinked int64
	for _, movement := range movements {
		if movement.SourceMovementID != nil {
			if *movement.SourceMovementID != hold.ID {
				t.Errorf("linked hold = %s, want %s", *movement.SourceMovementID, hold.ID)
			}
			linked += movement.AmountMinor
		} else {
			unlinked += movement.AmountMinor
		}
	}
	if linked != 50_000 || unlinked != 10_000 {
		t.Errorf("linked/unlinked = %d/%d, want 50000/10000", linked, unlinked)
	}
	balance, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != -10_000 || balance.ApplicationsMinor != 60_000 {
		t.Errorf("balance = %+v", balance)
	}
}

func TestReserveReleaseRespectsMinimumBalance(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	fixture.policy = reservePolicyVersion(t, repo, fixture, domain.ReserveBasisGross, domain.Rate("0.0500"), 50_000, 0)
	reserveHold(t, fixture, 50_000, "reserve:hold:minimum:"+uuid.NewString())

	summary, err := reserve.NewService(repo).ReleaseDue(ctx, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), 100)
	if err != nil {
		t.Fatalf("ReleaseDue() error = %v", err)
	}
	if summary.Released != 0 || summary.Skipped != 1 {
		t.Errorf("summary = %+v, want skip due to minimum balance", summary)
	}
	balance, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != 50_000 || balance.ReleasesMinor != 0 {
		t.Errorf("balance = %+v", balance)
	}
}

func TestReserveReleaseUsesCurrentBalanceNotBoundaryDate(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	fixture.policy = reservePolicyVersion(t, repo, fixture, domain.ReserveBasisGross, domain.Rate("0.0500"), 50_000, 0)
	eligible := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	older := reserveHold(t, fixture, 50_000, "reserve:hold:balance-old:"+uuid.NewString())
	newer, err := repo.CreateReserveMovement(ctx, repository.ReserveMovementParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		ReservePolicyID:   fixture.policy.ID,
		MovementType:      domain.ReserveMovementHold,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       50_000,
		Currency:          "IDR",
		EffectiveDate:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		ReleaseEligibleAt: &eligible,
		SourceKey:         "reserve:hold:balance-new:" + uuid.NewString(),
		ActorType:         domain.AuditActorSystem,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReserveMovement(newer hold) error = %v", err)
	}
	chargeback := chargebackEntry(t, repo, fixture, 60_000, time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC))
	if _, err := reserve.NewService(repo).ApplyApplication(ctx, fixture.tenant, testAuditInfo(), reserve.ApplicationInput{
		SourceFinancialEntryID: chargeback.ID,
		AmountMinor:            60_000,
		Currency:               "IDR",
		OccurredAt:             time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("ApplyApplication() error = %v", err)
	}
	summary, err := reserve.NewService(repo).ReleaseDue(ctx, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), 100)
	if err != nil {
		t.Fatalf("ReleaseDue() error = %v", err)
	}
	if summary.Released != 0 {
		t.Errorf("summary = %+v, want no release because current balance is 40000", summary)
	}
	balance, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != 40_000 || balance.ReleasesMinor != 0 {
		t.Errorf("balance = %+v, want 40000 without release", balance)
	}
	if older.ID == newer.ID {
		t.Fatal("hold fixture invalid")
	}
}

func TestReserveCarryForwardRollsIntoNextPeriod(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	fixture.policy = reservePolicyVersion(t, repo, fixture, domain.ReserveBasisGross, domain.Rate("0.0500"), 0, 0)
	reserveHold(t, fixture, 50_000, "reserve:hold:carry:"+uuid.NewString())
	chargeback := chargebackEntry(t, repo, fixture, 60_000, time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC))
	if _, err := reserve.NewService(repo).ApplyApplication(ctx, fixture.tenant, testAuditInfo(), reserve.ApplicationInput{
		SourceFinancialEntryID: chargeback.ID,
		AmountMinor:            60_000,
		Currency:               "IDR",
		OccurredAt:             time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("ApplyApplication() error = %v", err)
	}
	january, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance(January) error = %v", err)
	}
	if january.BalanceMinor != -10_000 || january.CarryForwardMinor != -10_000 {
		t.Errorf("January balance = %+v", january)
	}

	eligible := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	if _, err := repo.CreateReserveMovement(ctx, repository.ReserveMovementParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		ReservePolicyID:   fixture.policy.ID,
		MovementType:      domain.ReserveMovementHold,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       50_000,
		Currency:          "IDR",
		EffectiveDate:     time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		ReleaseEligibleAt: &eligible,
		SourceKey:         "reserve:hold:carry-next:" + uuid.NewString(),
		ActorType:         domain.AuditActorSystem,
		Audit:             testAuditInfo(),
	}); err != nil {
		t.Fatalf("CreateReserveMovement(next period) error = %v", err)
	}
	february, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance(February) error = %v", err)
	}
	if february.BalanceMinor != 40_000 || february.CarryForwardMinor != 0 {
		t.Errorf("February balance = %+v, want negative carried into new hold", february)
	}
	movements, err := repo.ListReserveMovements(ctx, repository.ListReserveMovementsParams{Tenant: fixture.tenant, Limit: 20})
	if err != nil {
		t.Fatalf("ListReserveMovements() error = %v", err)
	}
	for _, movement := range movements {
		if movement.MovementType == domain.ReserveMovementAdjustment {
			t.Errorf("carry-forward must not create adjustment movement: %+v", movement)
		}
	}
}
func TestReserveReleaseAfterApplicationAvoidsDoubleCount(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newReserveFixture(t, repo)
	ctx := context.Background()
	reserveHold(t, fixture, 50_000, "reserve:hold:release-application:"+uuid.NewString())
	chargeback := chargebackEntry(t, repo, fixture, 20_000, time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC))
	service := reserve.NewService(repo)
	if _, err := service.ApplyApplication(ctx, fixture.tenant, testAuditInfo(), reserve.ApplicationInput{
		SourceFinancialEntryID: chargeback.ID,
		AmountMinor:            20_000,
		Currency:               "IDR",
		OccurredAt:             time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("ApplyApplication() error = %v", err)
	}
	summary, err := service.ReleaseDue(ctx, time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), 100)
	if err != nil {
		t.Fatalf("ReleaseDue() error = %v", err)
	}
	if summary.Released != 1 {
		t.Errorf("summary = %+v", summary)
	}
	balance, err := repo.GetReserveBalance(ctx, fixture.tenant, fixture.account.ID, "IDR", time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetReserveBalance() error = %v", err)
	}
	if balance.BalanceMinor != 0 || balance.ReleasesMinor != 30_000 || balance.ApplicationsMinor != 20_000 {
		t.Errorf("balance = %+v, want application 20000 + release 30000", balance)
	}
	var carryEntryCount int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM financial_entries WHERE organization_id = $1 AND entry_type = 'reserve_adjustment'`, fixture.tenant.OrganizationID()).Scan(&carryEntryCount); err != nil {
		t.Fatalf("count adjustment entries: %v", err)
	}
	if carryEntryCount != 0 {
		t.Errorf("reserve adjustments = %d, want 0 (carry-forward is not an entry)", carryEntryCount)
	}
}
