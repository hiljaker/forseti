package reserve

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/settlement"
)

type fakeStore struct {
	policy          domain.ReservePolicy
	policyErr       error
	movementParams  repository.ReserveMovementParams
	applicationArgs repository.ReserveApplicationParams
	releaseParams   []repository.ReleaseReserveHoldParams
	releaseResults  []bool
	releaseErrors   []error
	holds           []repository.ReleasableReserveHold
	holdsErr        error
	balanceParams   repository.ListReserveBalancesParams
	movementList    repository.ListReserveMovementsParams
	reconcileParams repository.ReconcileReserveBalanceParams
}

func (f *fakeStore) GetReservePolicyAtDate(context.Context, repository.Tenant, uuid.UUID, time.Time) (domain.ReservePolicy, error) {
	if f.policyErr != nil {
		return domain.ReservePolicy{}, f.policyErr
	}
	return f.policy, nil
}

func (f *fakeStore) CreateReserveMovement(_ context.Context, params repository.ReserveMovementParams) (domain.ReserveMovement, error) {
	f.movementParams = params
	return domain.ReserveMovement{ID: uuid.New(), AmountMinor: params.AmountMinor, MovementType: params.MovementType}, nil
}

func (f *fakeStore) CreateReserveApplication(_ context.Context, params repository.ReserveApplicationParams) (repository.ReserveApplicationResult, error) {
	f.applicationArgs = params
	return repository.ReserveApplicationResult{Movements: []domain.ReserveMovement{{ID: uuid.New()}}}, nil
}

func (f *fakeStore) ListReleasableReserveHolds(context.Context, time.Time, int) ([]repository.ReleasableReserveHold, error) {
	if f.holdsErr != nil {
		return nil, f.holdsErr
	}
	return f.holds, nil
}

func (f *fakeStore) ReleaseReserveHold(_ context.Context, params repository.ReleaseReserveHoldParams) (domain.ReserveMovement, bool, error) {
	index := len(f.releaseParams)
	f.releaseParams = append(f.releaseParams, params)
	if index < len(f.releaseErrors) && f.releaseErrors[index] != nil {
		return domain.ReserveMovement{}, false, f.releaseErrors[index]
	}
	released := true
	if index < len(f.releaseResults) {
		released = f.releaseResults[index]
	}
	return domain.ReserveMovement{ID: params.MovementID}, released, nil
}

func (f *fakeStore) ListReserveBalances(_ context.Context, params repository.ListReserveBalancesParams) ([]domain.ReserveBalance, error) {
	f.balanceParams = params
	return []domain.ReserveBalance{{Currency: params.Currency}}, nil
}

func (f *fakeStore) ListReserveMovements(_ context.Context, params repository.ListReserveMovementsParams) ([]domain.ReserveMovement, error) {
	f.movementList = params
	return []domain.ReserveMovement{{}}, nil
}

func (f *fakeStore) ReconcileReserveBalance(_ context.Context, params repository.ReconcileReserveBalanceParams) (repository.ReserveReconciliation, error) {
	f.reconcileParams = params
	return repository.ReserveReconciliation{VarianceMinor: 0, Matched: true}, nil
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func TestApplyHoldValidationsAndSuccess(t *testing.T) {
	store := &fakeStore{policy: domain.ReservePolicy{
		ID: uuid.New(), Version: 2, Basis: domain.ReserveBasisGross, Rate: domain.Rate("0.0500"), ReleaseDelayDays: 90,
	}}
	service := NewService(store)
	tenant := testTenant(t)
	occurred := time.Date(2026, 1, 31, 5, 0, 0, 0, time.UTC)

	invalid := []HoldInput{
		{GrossMinor: 1_000_000, Currency: "IDR", OccurredAt: occurred, SourceRef: "ref"},
		{ProviderAccountID: uuid.New(), GrossMinor: 0, Currency: "IDR", OccurredAt: occurred, SourceRef: "ref"},
		{ProviderAccountID: uuid.New(), GrossMinor: 1_000_000, Currency: "ID", OccurredAt: occurred, SourceRef: "ref"},
		{ProviderAccountID: uuid.New(), GrossMinor: 1_000_000, Currency: "IDR", SourceRef: "ref"},
		{ProviderAccountID: uuid.New(), GrossMinor: 1_000_000, Currency: "IDR", OccurredAt: occurred},
	}
	for index, input := range invalid {
		if _, err := service.ApplyHold(context.Background(), tenant, repository.AuditInfo{}, input); !errors.Is(err, settlement.ErrInvalidReserveInput) {
			t.Errorf("invalid hold #%d error = %v", index, err)
		}
	}

	store.policyErr = repository.ErrNotFound
	if _, err := service.ApplyHold(context.Background(), tenant, repository.AuditInfo{}, HoldInput{
		ProviderAccountID: uuid.New(), GrossMinor: 1_000_000, NetMinor: 972_250, Currency: "IDR", OccurredAt: occurred, SourceRef: "ref",
	}); !errors.Is(err, ErrNoReservePolicy) {
		t.Errorf("no policy error = %v, want ErrNoReservePolicy", err)
	}
	store.policyErr = errors.New("db down")
	if _, err := service.ApplyHold(context.Background(), tenant, repository.AuditInfo{}, HoldInput{
		ProviderAccountID: uuid.New(), GrossMinor: 1_000_000, Currency: "IDR", OccurredAt: occurred, SourceRef: "ref",
	}); err == nil {
		t.Error("store policy error should propagate")
	}

	// Zero hold (rate 0) does not create a movement.
	store.policyErr = nil
	store.policy.Rate = domain.Rate("0.0000")
	moved, err := service.ApplyHold(context.Background(), tenant, repository.AuditInfo{}, HoldInput{
		ProviderAccountID: uuid.New(), GrossMinor: 1_000_000, Currency: "IDR", OccurredAt: occurred, SourceRef: "ref",
	})
	if err != nil || moved.ID != uuid.Nil {
		t.Errorf("zero hold = %+v, err=%v", moved, err)
	}

	// Invalid policy rate surfaces error from CalculateReserveHold.
	store.policy.Rate = domain.Rate("invalid")
	if _, err := service.ApplyHold(context.Background(), tenant, repository.AuditInfo{}, HoldInput{
		ProviderAccountID: uuid.New(), GrossMinor: 1_000_000, Currency: "IDR", OccurredAt: occurred, SourceRef: "ref",
	}); !errors.Is(err, settlement.ErrInvalidReserveInput) {
		t.Errorf("invalid rate error = %v", err)
	}

	store.policy.Rate = domain.Rate("0.0500")
	payoutID := uuid.New()
	result, err := service.ApplyHold(context.Background(), tenant, repository.AuditInfo{}, HoldInput{
		ProviderAccountID: uuid.New(), GrossMinor: 1_000_000, NetMinor: 972_250, Currency: "IDR", OccurredAt: occurred, SourceRef: "PO-1", PayoutID: &payoutID,
	})
	if err != nil {
		t.Fatalf("ApplyHold() error = %v", err)
	}
	if result.AmountMinor != 50_000 {
		t.Errorf("movement = %+v", result)
	}
	if store.movementParams.SourceKey != "reserve:hold:PO-1" || store.movementParams.Currency != "IDR" || store.movementParams.Direction != domain.FinancialDirectionOut {
		t.Errorf("movement params = %+v", store.movementParams)
	}
	if store.movementParams.ReleaseEligibleAt == nil || store.movementParams.ReleaseEligibleAt.Format("2006-01-02") != "2026-05-01" {
		t.Errorf("eligible = %v", store.movementParams.ReleaseEligibleAt)
	}
	var evidence map[string]any
	if err := json.Unmarshal(store.movementParams.Evidence, &evidence); err != nil || evidence["rate"] != "0.0500" {
		t.Errorf("evidence = %s err=%v", store.movementParams.Evidence, err)
	}
}

func TestApplyApplicationAndReconcileValidations(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	tenant := testTenant(t)
	occurred := time.Date(2026, 1, 31, 5, 0, 0, 0, time.UTC)

	invalidApplications := []ApplicationInput{
		{AmountMinor: 100, Currency: "IDR", OccurredAt: occurred},
		{SourceFinancialEntryID: uuid.New(), AmountMinor: 0, Currency: "IDR", OccurredAt: occurred},
		{SourceFinancialEntryID: uuid.New(), AmountMinor: 100, Currency: "ID", OccurredAt: occurred},
		{SourceFinancialEntryID: uuid.New(), AmountMinor: 100, Currency: "IDR"},
	}
	for index, input := range invalidApplications {
		if _, err := service.ApplyApplication(context.Background(), tenant, repository.AuditInfo{}, input); !errors.Is(err, settlement.ErrInvalidReserveInput) {
			t.Errorf("invalid application #%d error = %v", index, err)
		}
	}
	sourceID := uuid.New()
	result, err := service.ApplyApplication(context.Background(), tenant, repository.AuditInfo{}, ApplicationInput{
		SourceFinancialEntryID: sourceID, AmountMinor: 1000, Currency: " idr ", OccurredAt: occurred,
	})
	if err != nil {
		t.Fatalf("ApplyApplication() error = %v", err)
	}
	if len(result.Movements) != 1 || store.applicationArgs.Currency != "IDR" || store.applicationArgs.AmountMinor != 1000 {
		t.Errorf("result = %+v params=%+v", result, store.applicationArgs)
	}

	if _, err := service.Reconcile(context.Background(), tenant, repository.AuditInfo{}, ReconcileInput{ProviderAccountID: uuid.Nil, Currency: "IDR", AsOf: occurred}); !errors.Is(err, settlement.ErrInvalidReserveInput) {
		t.Errorf("reconcile invalid error = %v", err)
	}
	providerID := uuid.New()
	recon, err := service.Reconcile(context.Background(), tenant, repository.AuditInfo{}, ReconcileInput{
		ProviderAccountID: providerID, Currency: "idr", ReportedBalanceMinor: 50_000, AsOf: occurred,
	})
	if err != nil || !recon.Matched || store.reconcileParams.Currency != "IDR" || store.reconcileParams.ProviderAccountID != providerID {
		t.Errorf("reconcile = %+v err=%v params=%+v", recon, err, store.reconcileParams)
	}
}

func TestListBalancesAndMovementsValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	tenant := testTenant(t)
	if _, err := service.ListBalances(context.Background(), tenant, ListBalancesInput{}); !errors.Is(err, settlement.ErrInvalidReserveInput) {
		t.Errorf("ListBalances(no as_of) error = %v", err)
	}
	asOf := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	if _, err := service.ListBalances(context.Background(), tenant, ListBalancesInput{Currency: "idr", AsOf: asOf}); err != nil {
		t.Fatalf("ListBalances() error = %v", err)
	}
	if store.balanceParams.Currency != "IDR" || !store.balanceParams.AsOf.Equal(asOf) {
		t.Errorf("balance params = %+v", store.balanceParams)
	}
	limit := 50
	if _, err := service.ListMovements(context.Background(), tenant, ListMovementsInput{Limit: limit}); err != nil {
		t.Fatalf("ListMovements() error = %v", err)
	}
	if store.movementList.Limit != limit {
		t.Errorf("movement limit = %d", store.movementList.Limit)
	}
}

func TestReleaseDueSummaryAndErrors(t *testing.T) {
	eligible := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	monthlyEligible := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	asOf := time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)
	orgID := uuid.New()
	store := &fakeStore{holds: []repository.ReleasableReserveHold{
		{Movement: domain.ReserveMovement{ID: uuid.New(), OrganizationID: orgID, ReleaseEligibleAt: nil}},
		{Movement: domain.ReserveMovement{ID: uuid.New(), OrganizationID: orgID, ReleaseEligibleAt: &monthlyEligible}, ReleaseFrequency: domain.ReleaseFrequencyMonthly},
		{Movement: domain.ReserveMovement{ID: uuid.New(), OrganizationID: orgID, ReleaseEligibleAt: &eligible}, ReleaseFrequency: domain.ReleaseFrequencyDaily},
		{Movement: domain.ReserveMovement{ID: uuid.New(), OrganizationID: uuid.Nil, ReleaseEligibleAt: &eligible}, ReleaseFrequency: domain.ReleaseFrequencyDaily},
		{Movement: domain.ReserveMovement{ID: uuid.New(), OrganizationID: orgID, ReleaseEligibleAt: &eligible}, ReleaseFrequency: "invalid"},
	}}
	store.releaseResults = []bool{false}
	store.releaseErrors = []error{nil, errors.New("release failed")}
	service := NewService(store)

	summary, err := service.ReleaseDue(context.Background(), asOf, 100)
	if err == nil {
		t.Error("expected joined release error")
	}
	if summary.Eligible != 5 || summary.Released != 0 || summary.Skipped != 3 || summary.Failed != 2 {
		t.Errorf("summary = %+v", summary)
	}

	// Second run: first eligible daily hold releases successfully; nil-organization fails NewTenant.
	store.holds = []repository.ReleasableReserveHold{
		{Movement: domain.ReserveMovement{ID: uuid.New(), OrganizationID: orgID, ReleaseEligibleAt: &eligible}, ReleaseFrequency: domain.ReleaseFrequencyDaily},
		{Movement: domain.ReserveMovement{ID: uuid.New(), OrganizationID: uuid.Nil, ReleaseEligibleAt: &eligible}, ReleaseFrequency: domain.ReleaseFrequencyDaily},
	}
	store.releaseResults = []bool{true}
	store.releaseErrors = nil
	summary, err = service.ReleaseDue(context.Background(), asOf, 100)
	if err == nil || summary.Released != 1 || summary.Failed != 1 || summary.Skipped != 0 {
		t.Errorf("summary second = %+v err=%v", summary, err)
	}

	store.holdsErr = errors.New("list failed")
	if _, err := service.ReleaseDue(context.Background(), asOf, 100); err == nil {
		t.Error("list error should propagate")
	}
}
