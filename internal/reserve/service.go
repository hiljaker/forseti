package reserve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/settlement"
)

var ErrNoReservePolicy = errors.New("reserve: no policy effective for date")

type Store interface {
	GetReservePolicyAtDate(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, date time.Time) (domain.ReservePolicy, error)
	CreateReserveMovement(ctx context.Context, params repository.ReserveMovementParams) (domain.ReserveMovement, error)
	CreateReserveApplication(ctx context.Context, params repository.ReserveApplicationParams) (repository.ReserveApplicationResult, error)
	ListReleasableReserveHolds(ctx context.Context, eligibleOn time.Time, limit int) ([]repository.ReleasableReserveHold, error)
	ReleaseReserveHold(ctx context.Context, params repository.ReleaseReserveHoldParams) (domain.ReserveMovement, bool, error)
	ListReserveBalances(ctx context.Context, params repository.ListReserveBalancesParams) ([]domain.ReserveBalance, error)
	ListReserveMovements(ctx context.Context, params repository.ListReserveMovementsParams) ([]domain.ReserveMovement, error)
	ReconcileReserveBalance(ctx context.Context, params repository.ReconcileReserveBalanceParams) (repository.ReserveReconciliation, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

type HoldInput struct {
	ProviderAccountID uuid.UUID
	GrossMinor        int64
	NetMinor          int64
	Currency          string
	OccurredAt        time.Time
	SourceRef         string
	PayoutID          *uuid.UUID
}

// ApplyHold mencatat reserve hold dari gross/net yang diberikan. Idempotent
// lewat source key; caller payout T9.1 memakai SourceRef payout ID.
func (s *Service) ApplyHold(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input HoldInput) (domain.ReserveMovement, error) {
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	sourceRef := strings.TrimSpace(input.SourceRef)
	fields := make([]string, 0, 5)
	if input.ProviderAccountID == uuid.Nil {
		fields = append(fields, "provider_account_id")
	}
	if input.GrossMinor <= 0 {
		fields = append(fields, "gross_minor")
	}
	if len(currency) != 3 {
		fields = append(fields, "currency")
	}
	if input.OccurredAt.IsZero() {
		fields = append(fields, "occurred_at")
	}
	if sourceRef == "" {
		fields = append(fields, "source_ref")
	}
	if len(fields) > 0 {
		return domain.ReserveMovement{}, fmt.Errorf("%w: invalid hold: %s", settlement.ErrInvalidReserveInput, strings.Join(fields, ", "))
	}

	policy, err := s.store.GetReservePolicyAtDate(ctx, tenant, input.ProviderAccountID, input.OccurredAt)
	if errors.Is(err, repository.ErrNotFound) {
		return domain.ReserveMovement{}, ErrNoReservePolicy
	}
	if err != nil {
		return domain.ReserveMovement{}, err
	}
	calculation, err := settlement.CalculateReserveHold(policy, input.GrossMinor, input.NetMinor)
	if err != nil {
		return domain.ReserveMovement{}, err
	}
	if calculation.HoldMinor == 0 {
		return domain.ReserveMovement{}, nil
	}
	eligible, err := settlement.ReserveReleaseEligibleDate(input.OccurredAt, policy.ReleaseDelayDays)
	if err != nil {
		return domain.ReserveMovement{}, err
	}
	evidence, err := json.Marshal(map[string]any{
		"reserve_policy_id":      policy.ID,
		"reserve_policy_version": policy.Version,
		"basis":                  string(calculation.Basis),
		"basis_minor":            calculation.BasisMinor,
		"rate":                   calculation.Rate.String(),
		"gross_minor":            input.GrossMinor,
		"net_minor":              input.NetMinor,
		"source_ref":             sourceRef,
		"payout_id":              input.PayoutID,
	})
	if err != nil {
		return domain.ReserveMovement{}, fmt.Errorf("marshal reserve hold evidence: %w", err)
	}
	return s.store.CreateReserveMovement(ctx, repository.ReserveMovementParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		ReservePolicyID:   policy.ID,
		MovementType:      domain.ReserveMovementHold,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       calculation.HoldMinor,
		Currency:          currency,
		EffectiveDate:     input.OccurredAt,
		ReleaseEligibleAt: &eligible,
		PayoutID:          input.PayoutID,
		SourceKey:         "reserve:hold:" + sourceRef,
		ActorType:         domain.AuditActorSystem,
		Evidence:          evidence,
		Audit:             audit,
	})
}

type ListBalancesInput struct {
	ProviderAccountID *uuid.UUID
	Currency          string
	AsOf              time.Time
}

type ListMovementsInput struct {
	ProviderAccountID *uuid.UUID
	MovementType      *domain.ReserveMovementType
	Status            *domain.ReserveMovementStatus
	From              *time.Time
	To                *time.Time
	Limit             int
}

type ReconcileInput struct {
	ProviderAccountID    uuid.UUID
	Currency             string
	ReportedBalanceMinor int64
	AsOf                 time.Time
}

func (s *Service) ListBalances(ctx context.Context, tenant repository.Tenant, input ListBalancesInput) ([]domain.ReserveBalance, error) {
	if input.AsOf.IsZero() {
		return nil, fmt.Errorf("%w: as_of is required", settlement.ErrInvalidReserveInput)
	}
	return s.store.ListReserveBalances(ctx, repository.ListReserveBalancesParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		Currency:          strings.ToUpper(strings.TrimSpace(input.Currency)),
		AsOf:              input.AsOf,
	})
}

func (s *Service) ListMovements(ctx context.Context, tenant repository.Tenant, input ListMovementsInput) ([]domain.ReserveMovement, error) {
	return s.store.ListReserveMovements(ctx, repository.ListReserveMovementsParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		MovementType:      input.MovementType,
		Status:            input.Status,
		From:              input.From,
		To:                input.To,
		Limit:             input.Limit,
	})
}

func (s *Service) Reconcile(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input ReconcileInput) (repository.ReserveReconciliation, error) {
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if input.ProviderAccountID == uuid.Nil || len(currency) != 3 || input.AsOf.IsZero() {
		return repository.ReserveReconciliation{}, fmt.Errorf("%w: invalid reconciliation input", settlement.ErrInvalidReserveInput)
	}
	return s.store.ReconcileReserveBalance(ctx, repository.ReconcileReserveBalanceParams{
		Tenant:               tenant,
		ProviderAccountID:    input.ProviderAccountID,
		Currency:             currency,
		ReportedBalanceMinor: input.ReportedBalanceMinor,
		AsOf:                 input.AsOf,
		Audit:                audit,
	})
}

type ApplicationInput struct {
	SourceFinancialEntryID uuid.UUID
	AmountMinor            int64
	Currency               string
	OccurredAt             time.Time
}

// ApplyApplication menutup chargeback/refund dari reserve. Alokasi ke hold
// dilakukan FIFO oleh repository; kelebihan menjadi saldo negatif + exception.
func (s *Service) ApplyApplication(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input ApplicationInput) (repository.ReserveApplicationResult, error) {
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	fields := make([]string, 0, 4)
	if input.SourceFinancialEntryID == uuid.Nil {
		fields = append(fields, "source_financial_entry_id")
	}
	if input.AmountMinor <= 0 {
		fields = append(fields, "amount_minor")
	}
	if len(currency) != 3 {
		fields = append(fields, "currency")
	}
	if input.OccurredAt.IsZero() {
		fields = append(fields, "occurred_at")
	}
	if len(fields) > 0 {
		return repository.ReserveApplicationResult{}, fmt.Errorf("%w: invalid application: %s", settlement.ErrInvalidReserveInput, strings.Join(fields, ", "))
	}
	result, err := s.store.CreateReserveApplication(ctx, repository.ReserveApplicationParams{
		Tenant:                 tenant,
		SourceFinancialEntryID: input.SourceFinancialEntryID,
		AmountMinor:            input.AmountMinor,
		Currency:               currency,
		OccurredAt:             input.OccurredAt,
		Audit:                  audit,
	})
	if err != nil {
		return repository.ReserveApplicationResult{}, err
	}
	return result, nil
}

type ReleaseSummary struct {
	Eligible int
	Released int
	Skipped  int
	Failed   int
}

// ReleaseDue melepas hold yang sudah eligible dan melewati boundary frekuensi
// policy. Scheduler aman dijalankan berulang: release per hold unik.
func (s *Service) ReleaseDue(ctx context.Context, asOf time.Time, limit int) (ReleaseSummary, error) {
	asOfDate := time.Date(asOf.Year(), asOf.Month(), asOf.Day(), 0, 0, 0, 0, time.UTC)
	holds, err := s.store.ListReleasableReserveHolds(ctx, asOfDate, limit)
	if err != nil {
		return ReleaseSummary{}, err
	}
	summary := ReleaseSummary{Eligible: len(holds)}
	failures := make([]error, 0)
	for _, hold := range holds {
		if hold.Movement.ReleaseEligibleAt == nil {
			summary.Skipped++
			continue
		}
		releaseDate, err := settlement.ReserveReleaseDate(*hold.Movement.ReleaseEligibleAt, hold.ReleaseFrequency)
		if err != nil {
			summary.Failed++
			failures = append(failures, err)
			continue
		}
		if releaseDate.After(asOfDate) {
			summary.Skipped++
			continue
		}
		tenant, err := repository.NewTenant(hold.Movement.OrganizationID)
		if err != nil {
			summary.Failed++
			failures = append(failures, err)
			continue
		}
		audit := repository.AuditInfo{
			ActorType: domain.AuditActorSystem,
			RequestID: "reserve-release-scheduler",
		}
		_, released, err := s.store.ReleaseReserveHold(ctx, repository.ReleaseReserveHoldParams{
			Tenant:      tenant,
			MovementID:  hold.Movement.ID,
			ReleaseDate: releaseDate,
			BalanceAsOf: asOfDate,
			Audit:       audit,
		})
		if err != nil {
			summary.Failed++
			failures = append(failures, err)
			continue
		}
		if released {
			summary.Released++
		} else {
			summary.Skipped++
		}
	}
	return summary, errors.Join(failures...)
}
