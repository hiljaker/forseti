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

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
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
	Audit       AuditInfo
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
		balanceRow, err := queries.GetReserveBalance(ctx, sqlcgen.GetReserveBalanceParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: hold.ProviderAccountID,
			Currency:          hold.Currency,
			EffectiveDate:     dateFromTime(params.ReleaseDate),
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
