package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type ReserveMovementParams struct {
	Tenant                 Tenant
	ProviderAccountID      uuid.UUID
	ReservePolicyID        uuid.UUID
	MovementType           domain.ReserveMovementType
	Direction              domain.FinancialDirection
	AmountMinor            int64
	Currency               string
	EffectiveDate          time.Time
	ReleaseEligibleAt      *time.Time
	Status                 domain.ReserveMovementStatus
	PayoutID               *uuid.UUID
	SourceFinancialEntryID *uuid.UUID
	SourceMovementID       *uuid.UUID
	SourceKey              string
	ActorType              domain.AuditActorType
	ActorID                *uuid.UUID
	Evidence               json.RawMessage
	Audit                  AuditInfo
}

type ListReserveMovementsParams struct {
	Tenant            Tenant
	ProviderAccountID *uuid.UUID
	MovementType      *domain.ReserveMovementType
	Status            *domain.ReserveMovementStatus
	From              *time.Time
	To                *time.Time
	Limit             int
}

type ListReserveBalancesParams struct {
	Tenant            Tenant
	ProviderAccountID *uuid.UUID
	Currency          string
	AsOf              time.Time
}

type ReleasableReserveHold struct {
	Movement            domain.ReserveMovement
	ReleaseFrequency    domain.ReleaseFrequency
	MinimumBalanceMinor int64
}

type ReleaseReserveHoldParams struct {
	Tenant      Tenant
	MovementID  uuid.UUID
	ReleaseDate time.Time
	BalanceAsOf time.Time
	Audit       AuditInfo
}

type ReserveApplicationParams struct {
	Tenant                 Tenant
	SourceFinancialEntryID uuid.UUID
	AmountMinor            int64
	Currency               string
	OccurredAt             time.Time
	Audit                  AuditInfo
}

type ReserveApplicationResult struct {
	Movements     []domain.ReserveMovement
	Balance       domain.ReserveBalance
	NegativeMinor int64
	Exception     *domain.ExceptionCase
}

type ReconcileReserveBalanceParams struct {
	Tenant               Tenant
	ProviderAccountID    uuid.UUID
	Currency             string
	ReportedBalanceMinor int64
	AsOf                 time.Time
	Audit                AuditInfo
}

type ReserveReconciliation struct {
	Balance              domain.ReserveBalance
	ReportedBalanceMinor int64
	VarianceMinor        int64
	Matched              bool
	Exception            *domain.ExceptionCase
}

func (r *Repository) GetReservePolicyAtDate(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, date time.Time) (domain.ReservePolicy, error) {
	row, err := r.queries.ReservePolicyAtDate(ctx, sqlcgen.ReservePolicyAtDateParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		EffectiveFrom:     dateFromTime(date),
	})
	if err != nil {
		return domain.ReservePolicy{}, mapError(err)
	}
	return reservePolicyFromRow(row)
}

func (r *Repository) CreateReserveMovement(ctx context.Context, params ReserveMovementParams) (domain.ReserveMovement, error) {
	if err := validateReserveMovementParams(params); err != nil {
		return domain.ReserveMovement{}, err
	}
	var result domain.ReserveMovement
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		if err := acquireReserveLock(ctx, queries, params.Tenant, params.ProviderAccountID, params.Currency); err != nil {
			return err
		}
		existing, err := queries.GetReserveMovementBySourceKey(ctx, sqlcgen.GetReserveMovementBySourceKeyParams{
			OrganizationID: params.Tenant.OrganizationID(),
			SourceKey:      params.SourceKey,
		})
		if err == nil {
			result = reserveMovementFromRow(existing)
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return mapError(err)
		}
		movement, err := r.createReserveMovement(ctx, queries, params)
		if err != nil {
			return err
		}
		result = movement
		return nil
	})
	if err != nil {
		return domain.ReserveMovement{}, err
	}
	return result, nil
}

func (r *Repository) GetReserveMovement(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.ReserveMovement, error) {
	row, err := r.queries.GetReserveMovement(ctx, sqlcgen.GetReserveMovementParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ReserveMovement{}, mapError(err)
	}
	return reserveMovementFromRow(row), nil
}

func (r *Repository) ListReserveMovements(ctx context.Context, params ListReserveMovementsParams) ([]domain.ReserveMovement, error) {
	limit := params.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	arg := sqlcgen.ListReserveMovementsParams{
		OrganizationID: params.Tenant.OrganizationID(),
		Limit:          int32FromInt(limit),
	}
	if params.ProviderAccountID != nil {
		arg.ProviderAccountID = nullableUUID(params.ProviderAccountID)
	}
	if params.MovementType != nil {
		value := string(*params.MovementType)
		arg.MovementType = nullableTextPtr(&value)
	}
	if params.Status != nil {
		value := string(*params.Status)
		arg.Status = nullableTextPtr(&value)
	}
	if params.From != nil {
		arg.FromDate = dateFromTime(*params.From)
	}
	if params.To != nil {
		arg.ToDate = dateFromTime(*params.To)
	}
	rows, err := r.queries.ListReserveMovements(ctx, arg)
	if err != nil {
		return nil, mapError(err)
	}
	movements := make([]domain.ReserveMovement, 0, len(rows))
	for _, row := range rows {
		movements = append(movements, reserveMovementFromRow(row))
	}
	return movements, nil
}

func (r *Repository) GetReserveBalance(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, currency string, asOf time.Time) (domain.ReserveBalance, error) {
	if _, err := r.queries.GetProviderAccount(ctx, sqlcgen.GetProviderAccountParams{
		ID:             providerAccountID,
		OrganizationID: tenant.OrganizationID(),
	}); err != nil {
		return domain.ReserveBalance{}, mapError(err)
	}
	row, err := r.queries.GetReserveBalance(ctx, sqlcgen.GetReserveBalanceParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		Currency:          currency,
		EffectiveDate:     dateFromTime(asOf),
	})
	if err != nil {
		return domain.ReserveBalance{}, mapError(err)
	}
	return reserveBalance(providerAccountID, currency, row.HoldsMinor, row.ReleasesMinor, row.ApplicationsMinor, row.AdjustmentsMinor)
}

func (r *Repository) ListReserveBalances(ctx context.Context, params ListReserveBalancesParams) ([]domain.ReserveBalance, error) {
	currency := strings.ToUpper(strings.TrimSpace(params.Currency))
	arg := sqlcgen.ListReserveBalancesParams{
		OrganizationID: params.Tenant.OrganizationID(),
		EffectiveDate:  dateFromTime(params.AsOf),
	}
	if params.ProviderAccountID != nil {
		arg.ProviderAccountID = nullableUUID(params.ProviderAccountID)
	}
	if currency != "" {
		arg.Currency = pgtype.Text{String: currency, Valid: true}
	}
	rows, err := r.queries.ListReserveBalances(ctx, arg)
	if err != nil {
		return nil, mapError(err)
	}
	balances := make([]domain.ReserveBalance, 0, len(rows))
	for _, row := range rows {
		balance, err := reserveBalance(row.ProviderAccountID, row.Currency, row.HoldsMinor, row.ReleasesMinor, row.ApplicationsMinor, row.AdjustmentsMinor)
		if err != nil {
			return nil, err
		}
		balances = append(balances, balance)
	}
	return balances, nil
}

func (r *Repository) CreateReserveApplication(ctx context.Context, params ReserveApplicationParams) (ReserveApplicationResult, error) {
	currency := strings.ToUpper(strings.TrimSpace(params.Currency))
	if params.SourceFinancialEntryID == uuid.Nil || params.AmountMinor <= 0 || len(currency) != 3 || params.OccurredAt.IsZero() {
		return ReserveApplicationResult{}, fmt.Errorf("%w: invalid reserve application", ErrInvalidReference)
	}
	var result ReserveApplicationResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		sourceRow, err := queries.GetFinancialEntry(ctx, sqlcgen.GetFinancialEntryParams{
			ID:             params.SourceFinancialEntryID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		source := financialEntryFromRow(sourceRow)
		if source.EntryType != domain.FinancialEntryChargebackDebit && source.EntryType != domain.FinancialEntryRefundDebit {
			return fmt.Errorf("%w: reserve application source must be chargeback or refund", ErrInvalidReference)
		}
		if source.Status != domain.FinancialEntryStatusActive || source.Direction != domain.FinancialDirectionOut {
			return fmt.Errorf("%w: reserve application source must be active debit", ErrInvalidReference)
		}
		if source.Currency != currency || params.AmountMinor > source.AmountMinor {
			return fmt.Errorf("%w: reserve application amount or currency mismatch", ErrInvalidReference)
		}
		if err := acquireReserveLock(ctx, queries, params.Tenant, source.ProviderAccountID, currency); err != nil {
			return err
		}

		existing, err := queries.ListReserveApplicationMovements(ctx, sqlcgen.ListReserveApplicationMovementsParams{
			OrganizationID:         params.Tenant.OrganizationID(),
			SourceFinancialEntryID: nullableUUID(&params.SourceFinancialEntryID),
		})
		if err != nil {
			return mapError(err)
		}
		if len(existing) > 0 {
			for _, row := range existing {
				result.Movements = append(result.Movements, reserveMovementFromRow(row))
			}
			balance, err := r.reserveBalanceAt(ctx, queries, params.Tenant, source.ProviderAccountID, currency, params.OccurredAt)
			if err != nil {
				return err
			}
			result.Balance = balance
			if balance.BalanceMinor < 0 {
				result.NegativeMinor = -balance.BalanceMinor
				exception, err := r.findReserveNegativeException(ctx, queries, params.Tenant, source.ProviderAccountID, currency)
				if err != nil {
					return err
				}
				result.Exception = exception
			}
			return nil
		}

		policyRow, err := queries.ReservePolicyAtDate(ctx, sqlcgen.ReservePolicyAtDateParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: source.ProviderAccountID,
			EffectiveFrom:     dateFromTime(params.OccurredAt),
		})
		if err != nil {
			return mapError(err)
		}
		policy, err := reservePolicyFromRow(policyRow)
		if err != nil {
			return err
		}

		remaining := params.AmountMinor
		holds, err := queries.ListReserveHoldsForUpdate(ctx, sqlcgen.ListReserveHoldsForUpdateParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: source.ProviderAccountID,
			Currency:          currency,
		})
		if err != nil {
			return mapError(err)
		}
		for _, hold := range holds {
			if remaining <= 0 {
				break
			}
			available, err := reserveSub(hold.AmountMinor, hold.UsedMinor)
			if err != nil {
				return err
			}
			if available <= 0 {
				continue
			}
			take := remaining
			if available < take {
				take = available
			}
			holdID := hold.ID
			evidence, err := json.Marshal(map[string]any{
				"source_financial_entry_id": params.SourceFinancialEntryID,
				"source_entry_type":         string(source.EntryType),
				"hold_id":                   holdID,
				"allocated_minor":           take,
				"requested_minor":           params.AmountMinor,
				"reserve_policy_id":         policy.ID,
				"reserve_policy_version":    policy.Version,
			})
			if err != nil {
				return fmt.Errorf("marshal reserve application evidence: %w", err)
			}
			movement, err := r.createReserveMovement(ctx, queries, ReserveMovementParams{
				Tenant:                 params.Tenant,
				ProviderAccountID:      source.ProviderAccountID,
				ReservePolicyID:        hold.ReservePolicyID,
				MovementType:           domain.ReserveMovementApplication,
				Direction:              domain.FinancialDirectionIn,
				AmountMinor:            take,
				Currency:               currency,
				EffectiveDate:          params.OccurredAt,
				SourceFinancialEntryID: &params.SourceFinancialEntryID,
				SourceMovementID:       &holdID,
				SourceKey:              "reserve:application:" + params.SourceFinancialEntryID.String() + ":" + holdID.String(),
				ActorType:              domain.AuditActorSystem,
				Evidence:               evidence,
				Audit:                  params.Audit,
			})
			if err != nil {
				return err
			}
			result.Movements = append(result.Movements, movement)
			remaining -= take
		}
		if remaining > 0 {
			evidence, err := json.Marshal(map[string]any{
				"source_financial_entry_id": params.SourceFinancialEntryID,
				"source_entry_type":         string(source.EntryType),
				"unallocated_minor":         remaining,
				"requested_minor":           params.AmountMinor,
				"reserve_policy_id":         policy.ID,
				"reserve_policy_version":    policy.Version,
			})
			if err != nil {
				return fmt.Errorf("marshal reserve application evidence: %w", err)
			}
			movement, err := r.createReserveMovement(ctx, queries, ReserveMovementParams{
				Tenant:                 params.Tenant,
				ProviderAccountID:      source.ProviderAccountID,
				ReservePolicyID:        policy.ID,
				MovementType:           domain.ReserveMovementApplication,
				Direction:              domain.FinancialDirectionIn,
				AmountMinor:            remaining,
				Currency:               currency,
				EffectiveDate:          params.OccurredAt,
				SourceFinancialEntryID: &params.SourceFinancialEntryID,
				SourceKey:              "reserve:application:" + params.SourceFinancialEntryID.String() + ":unallocated",
				ActorType:              domain.AuditActorSystem,
				Evidence:               evidence,
				Audit:                  params.Audit,
			})
			if err != nil {
				return err
			}
			result.Movements = append(result.Movements, movement)
		}

		balance, err := r.reserveBalanceAt(ctx, queries, params.Tenant, source.ProviderAccountID, currency, params.OccurredAt)
		if err != nil {
			return err
		}
		result.Balance = balance
		if balance.BalanceMinor < 0 {
			result.NegativeMinor = -balance.BalanceMinor
			exception, err := r.createReserveNegativeException(ctx, queries, params.Tenant, source.ProviderAccountID, currency, balance.BalanceMinor, policy.AllowedNegativeMinor, params.SourceFinancialEntryID, policy.ID, params.Audit)
			if err != nil {
				return err
			}
			result.Exception = exception
		}
		return nil
	})
	if err != nil {
		return ReserveApplicationResult{}, err
	}
	return result, nil
}

func (r *Repository) reserveBalanceAt(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, providerAccountID uuid.UUID, currency string, asOf time.Time) (domain.ReserveBalance, error) {
	row, err := queries.GetReserveBalance(ctx, sqlcgen.GetReserveBalanceParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		Currency:          currency,
		EffectiveDate:     dateFromTime(asOf),
	})
	if err != nil {
		return domain.ReserveBalance{}, mapError(err)
	}
	return reserveBalance(providerAccountID, currency, row.HoldsMinor, row.ReleasesMinor, row.ApplicationsMinor, row.AdjustmentsMinor)
}

func (r *Repository) findReserveNegativeException(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, providerAccountID uuid.UUID, currency string) (*domain.ExceptionCase, error) {
	for _, exceptionType := range []string{"reserve_negative", "reserve_negative_exceeded"} {
		row, err := queries.GetOpenReserveException(ctx, sqlcgen.GetOpenReserveExceptionParams{
			OrganizationID: tenant.OrganizationID(),
			Type:           exceptionType,
			EntityType:     "provider_account",
			EntityID:       providerAccountID,
			Currency:       currency,
		})
		if err == nil {
			exception := exceptionCaseFromRow(row)
			return &exception, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, mapError(err)
		}
	}
	return nil, nil
}

func (r *Repository) createReserveNegativeException(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, providerAccountID uuid.UUID, currency string, balanceMinor, allowedNegativeMinor int64, sourceFinancialEntryID, policyID uuid.UUID, audit AuditInfo) (*domain.ExceptionCase, error) {
	existing, err := r.findReserveNegativeException(ctx, queries, tenant, providerAccountID, currency)
	if err != nil || existing != nil {
		return existing, err
	}
	negative := -balanceMinor
	exceptionType := "reserve_negative"
	reasonCode := "RESERVE_NEGATIVE"
	severity := domain.ExceptionSeverityMedium
	if negative > allowedNegativeMinor {
		exceptionType = "reserve_negative_exceeded"
		reasonCode = "RESERVE_NEGATIVE_EXCEEDED"
		severity = domain.ExceptionSeverityHigh
	}
	evidence, err := json.Marshal(map[string]any{
		"balance_minor":             balanceMinor,
		"negative_minor":            negative,
		"allowed_negative_minor":    allowedNegativeMinor,
		"reserve_policy_id":         policyID,
		"source_financial_entry_id": sourceFinancialEntryID,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal reserve negative evidence: %w", err)
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	dueAt := domain.ExceptionDueAt(now, severity)
	row, err := queries.CreateExceptionCase(ctx, sqlcgen.CreateExceptionCaseParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
		Layer:          string(domain.ExceptionLayerSettlement),
		Type:           exceptionType,
		ReasonCode:     reasonCode,
		Severity:       string(severity),
		Status:         string(domain.ExceptionStatusOpen),
		EntityType:     "provider_account",
		EntityID:       providerAccountID,
		AmountMinor:    pgtype.Int8{Int64: negative, Valid: true},
		Currency:       currency,
		Evidence:       evidence,
		OpenedAt:       timestamptz(now),
		DueAt:          timestamptz(dueAt),
	})
	if err != nil {
		return nil, mapError(err)
	}
	exception := exceptionCaseFromRow(row)
	after, err := json.Marshal(exceptionAuditPayload(exception))
	if err != nil {
		return nil, fmt.Errorf("marshal exception audit: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     tenant,
		Audit:      audit,
		Action:     auditActionExceptionCreate,
		EntityType: auditEntityException,
		EntityID:   exception.ID,
		After:      after,
	}); err != nil {
		return nil, err
	}
	return &exception, nil
}

func (r *Repository) ListReleasableReserveHolds(ctx context.Context, eligibleOn time.Time, limit int) ([]ReleasableReserveHold, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := r.queries.ListReleasableReserveHolds(ctx, sqlcgen.ListReleasableReserveHoldsParams{
		ReleaseEligibleAt: dateFromTime(eligibleOn),
		Limit:             int32FromInt(limit),
	})
	if err != nil {
		return nil, mapError(err)
	}
	holds := make([]ReleasableReserveHold, 0, len(rows))
	for _, row := range rows {
		holds = append(holds, ReleasableReserveHold{
			Movement:            reserveMovementFromRow(reserveMovementRowFromReleasable(row)),
			ReleaseFrequency:    domain.ReleaseFrequency(row.ReleaseFrequency),
			MinimumBalanceMinor: row.MinimumBalanceMinor,
		})
	}
	return holds, nil
}

func (r *Repository) ReleaseReserveHold(ctx context.Context, params ReleaseReserveHoldParams) (domain.ReserveMovement, bool, error) {
	var result domain.ReserveMovement
	released := false
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.GetReserveMovement(ctx, sqlcgen.GetReserveMovementParams{
			ID:             params.MovementID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		hold := reserveMovementFromRow(row)
		if hold.MovementType != domain.ReserveMovementHold || hold.Status == domain.ReserveMovementStatusReversed {
			return nil
		}
		if err := acquireReserveLock(ctx, queries, params.Tenant, hold.ProviderAccountID, hold.Currency); err != nil {
			return err
		}
		lockedRow, err := queries.LockReserveMovement(ctx, sqlcgen.LockReserveMovementParams{
			ID:             hold.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		hold = reserveMovementFromRow(lockedRow)
		releaseKey := "reserve:release:" + hold.ID.String()
		existing, err := queries.GetReserveMovementBySourceKey(ctx, sqlcgen.GetReserveMovementBySourceKeyParams{
			OrganizationID: params.Tenant.OrganizationID(),
			SourceKey:      releaseKey,
		})
		if err == nil {
			result = reserveMovementFromRow(existing)
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return mapError(err)
		}

		used, err := queries.SumReserveMovementUsage(ctx, sqlcgen.SumReserveMovementUsageParams{
			OrganizationID:   params.Tenant.OrganizationID(),
			SourceMovementID: nullableUUID(&hold.ID),
		})
		if err != nil {
			return mapError(err)
		}
		remaining, err := reserveSub(hold.AmountMinor, used)
		if err != nil {
			return err
		}
		if remaining <= 0 {
			return nil
		}
		balancedAt := params.BalanceAsOf
		if balancedAt.IsZero() {
			balancedAt = params.ReleaseDate
		}
		balanceRow, err := queries.GetReserveBalance(ctx, sqlcgen.GetReserveBalanceParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: hold.ProviderAccountID,
			Currency:          hold.Currency,
			EffectiveDate:     dateFromTime(balancedAt),
		})
		if err != nil {
			return mapError(err)
		}
		balance, err := reserveBalance(hold.ProviderAccountID, hold.Currency, balanceRow.HoldsMinor, balanceRow.ReleasesMinor, balanceRow.ApplicationsMinor, balanceRow.AdjustmentsMinor)
		if err != nil {
			return err
		}
		policyRow, err := queries.GetReservePolicy(ctx, sqlcgen.GetReservePolicyParams{
			ID:             hold.ReservePolicyID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		if balance.BalanceMinor-policyRow.MinimumBalanceMinor < remaining {
			return nil
		}
		evidence, err := json.Marshal(map[string]any{
			"hold_id":               hold.ID,
			"release_date":          params.ReleaseDate,
			"remaining_minor":       remaining,
			"balance_before":        balance.BalanceMinor,
			"minimum_balance_minor": policyRow.MinimumBalanceMinor,
		})
		if err != nil {
			return fmt.Errorf("marshal reserve release evidence: %w", err)
		}
		movement, err := r.createReserveMovement(ctx, queries, ReserveMovementParams{
			Tenant:            params.Tenant,
			ProviderAccountID: hold.ProviderAccountID,
			ReservePolicyID:   hold.ReservePolicyID,
			MovementType:      domain.ReserveMovementRelease,
			Direction:         domain.FinancialDirectionIn,
			AmountMinor:       remaining,
			Currency:          hold.Currency,
			EffectiveDate:     params.ReleaseDate,
			SourceMovementID:  &hold.ID,
			SourceKey:         releaseKey,
			ActorType:         domain.AuditActorSystem,
			Evidence:          evidence,
			Audit:             params.Audit,
		})
		if err != nil {
			return err
		}
		result = movement
		released = true
		return nil
	})
	if err != nil {
		return domain.ReserveMovement{}, false, err
	}
	return result, released, nil
}

func (r *Repository) ReconcileReserveBalance(ctx context.Context, params ReconcileReserveBalanceParams) (ReserveReconciliation, error) {
	currency := strings.ToUpper(strings.TrimSpace(params.Currency))
	if params.ProviderAccountID == uuid.Nil || len(currency) != 3 || params.AsOf.IsZero() {
		return ReserveReconciliation{}, fmt.Errorf("%w: invalid reserve reconciliation", ErrInvalidReference)
	}
	balance, err := r.GetReserveBalance(ctx, params.Tenant, params.ProviderAccountID, currency, params.AsOf)
	if err != nil {
		return ReserveReconciliation{}, err
	}
	variance, err := reserveSub(balance.BalanceMinor, params.ReportedBalanceMinor)
	if err != nil {
		return ReserveReconciliation{}, err
	}
	result := ReserveReconciliation{
		Balance:              balance,
		ReportedBalanceMinor: params.ReportedBalanceMinor,
		VarianceMinor:        variance,
		Matched:              variance == 0,
	}
	if result.Matched {
		if err := r.createReserveReconcileAudit(ctx, r.queries, params, result, nil); err != nil {
			return ReserveReconciliation{}, err
		}
		return result, nil
	}

	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		existing, err := queries.GetOpenReserveException(ctx, sqlcgen.GetOpenReserveExceptionParams{
			OrganizationID: params.Tenant.OrganizationID(),
			Type:           "reserve_mismatch",
			EntityType:     "provider_account",
			EntityID:       params.ProviderAccountID,
			Currency:       currency,
		})
		if err == nil {
			exception := exceptionCaseFromRow(existing)
			result.Exception = &exception
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return mapError(err)
		}
		absolute := variance
		if absolute < 0 {
			absolute = -absolute
		}
		evidence, err := json.Marshal(map[string]any{
			"as_of":                  params.AsOf,
			"internal_balance_minor": balance.BalanceMinor,
			"reported_balance_minor": params.ReportedBalanceMinor,
			"variance_minor":         variance,
		})
		if err != nil {
			return fmt.Errorf("marshal reserve mismatch evidence: %w", err)
		}
		id, err := newID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		dueAt := domain.ExceptionDueAt(now, domain.ExceptionSeverityMedium)
		row, err := queries.CreateExceptionCase(ctx, sqlcgen.CreateExceptionCaseParams{
			ID:             id,
			OrganizationID: params.Tenant.OrganizationID(),
			Layer:          string(domain.ExceptionLayerSettlement),
			Type:           "reserve_mismatch",
			ReasonCode:     "RESERVE_MISMATCH",
			Severity:       string(domain.ExceptionSeverityMedium),
			Status:         string(domain.ExceptionStatusOpen),
			EntityType:     "provider_account",
			EntityID:       params.ProviderAccountID,
			AmountMinor:    pgtype.Int8{Int64: absolute, Valid: true},
			Currency:       currency,
			Evidence:       evidence,
			OpenedAt:       timestamptz(now),
			DueAt:          timestamptz(dueAt),
		})
		if err != nil {
			return mapError(err)
		}
		exception := exceptionCaseFromRow(row)
		result.Exception = &exception
		after, err := json.Marshal(exceptionAuditPayload(exception))
		if err != nil {
			return fmt.Errorf("marshal exception audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionExceptionCreate,
			EntityType: auditEntityException,
			EntityID:   exception.ID,
			After:      after,
		}); err != nil {
			return err
		}
		return r.createReserveReconcileAudit(ctx, queries, params, result, &exception)
	})
	if err != nil {
		return ReserveReconciliation{}, err
	}
	return result, nil
}

func (r *Repository) createReserveReconcileAudit(ctx context.Context, queries *sqlcgen.Queries, params ReconcileReserveBalanceParams, result ReserveReconciliation, exception *domain.ExceptionCase) error {
	after, err := json.Marshal(map[string]any{
		"provider_account_id":    params.ProviderAccountID,
		"currency":               strings.ToUpper(strings.TrimSpace(params.Currency)),
		"as_of":                  params.AsOf,
		"internal_balance_minor": result.Balance.BalanceMinor,
		"reported_balance_minor": result.ReportedBalanceMinor,
		"variance_minor":         result.VarianceMinor,
		"matched":                result.Matched,
		"exception_id":           exceptionID(exception),
	})
	if err != nil {
		return fmt.Errorf("marshal reserve reconcile audit: %w", err)
	}
	return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     params.Tenant,
		Audit:      params.Audit,
		Action:     auditActionReserveReconcile,
		EntityType: auditEntityProviderAccount,
		EntityID:   params.ProviderAccountID,
		After:      after,
	})
}

func exceptionID(exception *domain.ExceptionCase) *uuid.UUID {
	if exception == nil {
		return nil
	}
	id := exception.ID
	return &id
}

func (r *Repository) createReserveMovement(ctx context.Context, queries *sqlcgen.Queries, params ReserveMovementParams) (domain.ReserveMovement, error) {
	entryType, ok := domain.ReserveMovementEntryType(params.MovementType)
	if !ok {
		return domain.ReserveMovement{}, fmt.Errorf("%w: invalid reserve movement type", ErrInvalidReference)
	}
	provenance, err := json.Marshal(map[string]any{
		"reserve_policy_id":   params.ReservePolicyID,
		"movement_type":       string(params.MovementType),
		"source_key":          params.SourceKey,
		"release_eligible_at": params.ReleaseEligibleAt,
		"payout_id":           params.PayoutID,
	})
	if err != nil {
		return domain.ReserveMovement{}, fmt.Errorf("marshal reserve provenance: %w", err)
	}
	entryParams := CreateFinancialEntryParams{
		Tenant:            params.Tenant,
		ProviderAccountID: params.ProviderAccountID,
		EntryType:         entryType,
		Direction:         params.Direction,
		AmountMinor:       params.AmountMinor,
		Currency:          params.Currency,
		OccurredAt:        params.EffectiveDate.UTC(),
		EffectiveDate:     params.EffectiveDate,
		Source:            reserveEntrySource(params.MovementType),
		Provenance:        provenance,
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         params.SourceKey,
	}
	entryID, err := newID()
	if err != nil {
		return domain.ReserveMovement{}, err
	}
	entry, err := r.createFinancialEntry(ctx, queries, entryID, entryParams, true)
	if err != nil {
		return domain.ReserveMovement{}, err
	}
	movementID, err := newID()
	if err != nil {
		return domain.ReserveMovement{}, err
	}
	status := params.Status
	if status == "" {
		status = domain.ReserveMovementStatusSettled
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	row, err := queries.CreateReserveMovement(ctx, sqlcgen.CreateReserveMovementParams{
		ID:                     movementID,
		OrganizationID:         params.Tenant.OrganizationID(),
		ProviderAccountID:      params.ProviderAccountID,
		ReservePolicyID:        params.ReservePolicyID,
		MovementType:           string(params.MovementType),
		Direction:              string(params.Direction),
		AmountMinor:            params.AmountMinor,
		Currency:               params.Currency,
		EffectiveDate:          dateFromTime(params.EffectiveDate),
		ReleaseEligibleAt:      nullableDate(params.ReleaseEligibleAt),
		Status:                 string(status),
		PayoutID:               nullableUUID(params.PayoutID),
		FinancialEntryID:       entry.ID,
		SourceFinancialEntryID: nullableUUID(params.SourceFinancialEntryID),
		SourceMovementID:       nullableUUID(params.SourceMovementID),
		SourceKey:              params.SourceKey,
		ActorType:              string(params.ActorType),
		ActorID:                nullableUUID(params.ActorID),
		Evidence:               evidence,
	})
	if err != nil {
		return domain.ReserveMovement{}, mapError(err)
	}
	movement := reserveMovementFromRow(row)

	after, err := json.Marshal(reserveMovementAuditPayload(movement))
	if err != nil {
		return domain.ReserveMovement{}, fmt.Errorf("marshal reserve movement audit: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     params.Tenant,
		Audit:      params.Audit,
		Action:     auditActionReserveMovementCreate,
		EntityType: auditEntityReserveMovement,
		EntityID:   movement.ID,
		After:      after,
	}); err != nil {
		return domain.ReserveMovement{}, err
	}
	return movement, nil
}

func validateReserveMovementParams(params ReserveMovementParams) error {
	fields := make([]string, 0, 8)
	if params.Tenant.OrganizationID() == uuid.Nil {
		fields = append(fields, "organization")
	}
	if params.ProviderAccountID == uuid.Nil {
		fields = append(fields, "provider_account_id")
	}
	if params.ReservePolicyID == uuid.Nil {
		fields = append(fields, "reserve_policy_id")
	}
	if params.AmountMinor <= 0 {
		fields = append(fields, "amount_minor")
	}
	if len(params.Currency) != 3 {
		fields = append(fields, "currency")
	}
	if params.EffectiveDate.IsZero() {
		fields = append(fields, "effective_date")
	}
	if !domain.ReserveMovementDirectionValid(params.MovementType, params.Direction) {
		fields = append(fields, "movement_type/direction")
	}
	if params.MovementType == domain.ReserveMovementHold && params.ReleaseEligibleAt == nil {
		fields = append(fields, "release_eligible_at")
	}
	if params.MovementType != domain.ReserveMovementHold && params.ReleaseEligibleAt != nil {
		fields = append(fields, "release_eligible_at")
	}
	key := strings.TrimSpace(params.SourceKey)
	if key == "" || len(key) > 200 {
		fields = append(fields, "source_key")
	}
	switch params.ActorType {
	case domain.AuditActorUser, domain.AuditActorSystem:
	default:
		fields = append(fields, "actor_type")
	}
	if params.ActorType == domain.AuditActorUser && params.ActorID == nil {
		fields = append(fields, "actor_id")
	}
	if len(params.Evidence) > 0 && !json.Valid(params.Evidence) {
		fields = append(fields, "evidence")
	}
	if len(fields) > 0 {
		return fmt.Errorf("%w: invalid reserve movement: %s", ErrInvalidReference, strings.Join(fields, ", "))
	}
	return nil
}

func reserveEntrySource(movementType domain.ReserveMovementType) domain.FinancialEntrySource {
	switch movementType {
	case domain.ReserveMovementApplication:
		return domain.FinancialEntrySourceProvider
	case domain.ReserveMovementAdjustment:
		return domain.FinancialEntrySourceManual
	default:
		return domain.FinancialEntrySourceReport
	}
}

func acquireReserveLock(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, providerAccountID uuid.UUID, currency string) error {
	key := tenant.OrganizationID().String() + ":" + providerAccountID.String() + ":" + strings.ToUpper(strings.TrimSpace(currency))
	if err := queries.AcquireReserveLock(ctx, key); err != nil {
		return mapError(err)
	}
	return nil
}

func reserveMovementRowFromReleasable(row sqlcgen.ListReleasableReserveHoldsRow) sqlcgen.ReserveMovement {
	return sqlcgen.ReserveMovement{
		ID:                     row.ID,
		OrganizationID:         row.OrganizationID,
		ProviderAccountID:      row.ProviderAccountID,
		ReservePolicyID:        row.ReservePolicyID,
		MovementType:           row.MovementType,
		Direction:              row.Direction,
		AmountMinor:            row.AmountMinor,
		Currency:               row.Currency,
		EffectiveDate:          row.EffectiveDate,
		ReleaseEligibleAt:      row.ReleaseEligibleAt,
		Status:                 row.Status,
		PayoutID:               row.PayoutID,
		FinancialEntryID:       row.FinancialEntryID,
		SourceFinancialEntryID: row.SourceFinancialEntryID,
		SourceMovementID:       row.SourceMovementID,
		SourceKey:              row.SourceKey,
		ActorType:              row.ActorType,
		ActorID:                row.ActorID,
		Evidence:               row.Evidence,
		CreatedAt:              row.CreatedAt,
	}
}

func reserveMovementFromRow(row sqlcgen.ReserveMovement) domain.ReserveMovement {
	return domain.ReserveMovement{
		ID:                     row.ID,
		OrganizationID:         row.OrganizationID,
		ProviderAccountID:      row.ProviderAccountID,
		ReservePolicyID:        row.ReservePolicyID,
		MovementType:           domain.ReserveMovementType(row.MovementType),
		Direction:              domain.FinancialDirection(row.Direction),
		AmountMinor:            row.AmountMinor,
		Currency:               row.Currency,
		EffectiveDate:          row.EffectiveDate.Time.UTC(),
		ReleaseEligibleAt:      datePtr(row.ReleaseEligibleAt),
		Status:                 domain.ReserveMovementStatus(row.Status),
		PayoutID:               uuidPtr(row.PayoutID),
		FinancialEntryID:       row.FinancialEntryID,
		SourceFinancialEntryID: uuidPtr(row.SourceFinancialEntryID),
		SourceMovementID:       uuidPtr(row.SourceMovementID),
		SourceKey:              row.SourceKey,
		ActorType:              domain.AuditActorType(row.ActorType),
		ActorID:                uuidPtr(row.ActorID),
		Evidence:               json.RawMessage(row.Evidence),
		CreatedAt:              row.CreatedAt.Time.UTC(),
	}
}

func reserveMovementAuditPayload(movement domain.ReserveMovement) map[string]any {
	return map[string]any{
		"provider_account_id":       movement.ProviderAccountID,
		"reserve_policy_id":         movement.ReservePolicyID,
		"movement_type":             string(movement.MovementType),
		"direction":                 string(movement.Direction),
		"amount_minor":              movement.AmountMinor,
		"currency":                  movement.Currency,
		"effective_date":            movement.EffectiveDate,
		"release_eligible_at":       movement.ReleaseEligibleAt,
		"status":                    string(movement.Status),
		"source_financial_entry_id": movement.SourceFinancialEntryID,
		"source_movement_id":        movement.SourceMovementID,
		"source_key":                movement.SourceKey,
	}
}

func reserveBalance(providerAccountID uuid.UUID, currency string, holds, releases, applications, adjustments int64) (domain.ReserveBalance, error) {
	balance, err := reserveSub(holds, releases)
	if err != nil {
		return domain.ReserveBalance{}, err
	}
	balance, err = reserveSub(balance, applications)
	if err != nil {
		return domain.ReserveBalance{}, err
	}
	balance, err = reserveAdd(balance, adjustments)
	if err != nil {
		return domain.ReserveBalance{}, err
	}
	carry := int64(0)
	if balance < 0 {
		carry = balance
	}
	return domain.ReserveBalance{
		ProviderAccountID: providerAccountID,
		Currency:          currency,
		HoldsMinor:        holds,
		ReleasesMinor:     releases,
		ApplicationsMinor: applications,
		AdjustmentsMinor:  adjustments,
		BalanceMinor:      balance,
		CarryForwardMinor: carry,
	}, nil
}

func reserveAdd(left, right int64) (int64, error) {
	if right > 0 && left > math.MaxInt64-right {
		return 0, fmt.Errorf("reserve balance overflow")
	}
	if right < 0 && left < math.MinInt64-right {
		return 0, fmt.Errorf("reserve balance overflow")
	}
	return left + right, nil
}

func reserveSub(left, right int64) (int64, error) {
	if right > 0 && left < math.MinInt64+right {
		return 0, fmt.Errorf("reserve balance overflow")
	}
	if right < 0 && left > math.MaxInt64+right {
		return 0, fmt.Errorf("reserve balance overflow")
	}
	return left - right, nil
}
