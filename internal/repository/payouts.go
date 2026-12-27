package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

// ErrNegativePayout menandakan formula payout tidak menghasilkan nominal
// positif. Pemanggil wajib menanganinya sebagai negative payable, bukan
// membuat payout atau bank credit negatif.
var ErrNegativePayout = errors.New("repository: payout amount is not positive")

// NegativePayoutError membawa saldo carry-forward setelah movement negatif
// dicatat, sehingga caller dapat menampilkan atau mengaudit nilai terbaru.
type NegativePayoutError struct {
	CarryForwardMinor int64
}

func (e *NegativePayoutError) Error() string {
	return "repository: payout amount is not positive"
}

func (e *NegativePayoutError) Unwrap() error {
	return ErrNegativePayout
}

type CreatePayoutParams struct {
	Tenant            Tenant
	ProviderAccountID uuid.UUID
	BankAccountID     uuid.UUID
	SettlementBatchID *uuid.UUID
	PayoutRef         string
	AmountMinor       int64
	Currency          string
	OccurredAt        time.Time
	Source            domain.FinancialEntrySource
	RawSourceID       *uuid.UUID
	Audit             AuditInfo
}

type CreatePayoutIdempotentParams struct {
	CreatePayoutParams
	Key           string
	RequestHash   string
	ExpiresAt     time.Time
	BuildResponse func(payout domain.Payout) (int, []byte)
}

type PayoutIdempotentResult struct {
	Payout   domain.Payout
	Status   int
	Body     []byte
	Replayed bool
}

type ListPayoutsParams struct {
	Tenant            Tenant
	ProviderAccountID *uuid.UUID
	BankAccountID     *uuid.UUID
	Status            *domain.PayoutStatus
	AllocationStatus  *domain.PayoutAllocationStatus
	From              *time.Time
	To                *time.Time
	Limit             int
}

type UpdatePayoutStatusParams struct {
	Tenant Tenant
	ID     uuid.UUID
	Status domain.PayoutStatus
	PaidAt *time.Time
	Reason string
	Audit  AuditInfo
}

func (r *Repository) CreatePayout(ctx context.Context, params CreatePayoutParams) (domain.Payout, error) {
	var payout domain.Payout
	var negative error
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		created, err := r.createPayout(ctx, queries, params)
		if err != nil {
			var negativeErr *NegativePayoutError
			if errors.As(err, &negativeErr) {
				negative = err
				return nil
			}
			return err
		}
		payout = created
		return nil
	})
	if err != nil {
		return domain.Payout{}, err
	}
	if negative != nil {
		return domain.Payout{}, negative
	}
	return payout, nil
}

func (r *Repository) CreatePayoutIdempotent(ctx context.Context, params CreatePayoutIdempotentParams) (PayoutIdempotentResult, error) {
	if params.BuildResponse == nil {
		return PayoutIdempotentResult{}, fmt.Errorf("build response callback is required")
	}
	keyID, err := newID()
	if err != nil {
		return PayoutIdempotentResult{}, err
	}
	now := time.Now().UTC()

	var result PayoutIdempotentResult
	var negative error
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		created, err := queries.CreateIdempotencyKey(ctx, sqlcgen.CreateIdempotencyKeyParams{
			ID:             keyID,
			OrganizationID: params.Tenant.OrganizationID(),
			Key:            params.Key,
			RequestHash:    params.RequestHash,
			ResponseStatus: 0,
			ExpiresAt:      nullableTimestamptz(&params.ExpiresAt),
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return mapError(err)
		}

		var keyRecord sqlcgen.IdempotencyKey
		if errors.Is(err, pgx.ErrNoRows) {
			keyRecord, err = queries.GetIdempotencyKeyForUpdate(ctx, sqlcgen.GetIdempotencyKeyForUpdateParams{
				OrganizationID: params.Tenant.OrganizationID(),
				Key:            params.Key,
			})
			if err != nil {
				return mapError(err)
			}
			if keyRecord.RequestHash != params.RequestHash {
				return ErrIdempotencyConflict
			}
			if keyRecord.ResponseStatus != 0 && len(keyRecord.ResponseBody) > 0 {
				result.Status = int(keyRecord.ResponseStatus)
				result.Body = keyRecord.ResponseBody
				result.Replayed = true
				return nil
			}
			if keyRecord.ExpiresAt.Valid && keyRecord.ExpiresAt.Time.Before(now) {
				if err := queries.UpdateIdempotencyKeyRequest(ctx, sqlcgen.UpdateIdempotencyKeyRequestParams{
					ID:             keyRecord.ID,
					OrganizationID: params.Tenant.OrganizationID(),
					RequestHash:    params.RequestHash,
					ExpiresAt:      nullableTimestamptz(&params.ExpiresAt),
				}); err != nil {
					return mapError(err)
				}
			}
		} else {
			keyRecord = created
		}

		payout, err := r.createPayout(ctx, queries, params.CreatePayoutParams)
		if err != nil {
			var negativeErr *NegativePayoutError
			if errors.As(err, &negativeErr) {
				negative = err
				return nil
			}
			return err
		}

		status, body := params.BuildResponse(payout)
		if err := queries.UpdateIdempotencyResponse(ctx, sqlcgen.UpdateIdempotencyResponseParams{
			ID:             keyRecord.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			ResponseStatus: status,
			ResponseBody:   body,
		}); err != nil {
			return mapError(err)
		}

		result.Payout = payout
		result.Status = status
		result.Body = body
		return nil
	})
	if err != nil {
		return PayoutIdempotentResult{}, err
	}
	if negative != nil {
		return PayoutIdempotentResult{}, negative
	}
	return result, nil
}

func (r *Repository) createPayout(ctx context.Context, queries *sqlcgen.Queries, params CreatePayoutParams) (domain.Payout, error) {
	if err := validateCreatePayoutParams(params); err != nil {
		return domain.Payout{}, err
	}
	currency := strings.ToUpper(strings.TrimSpace(params.Currency))
	payoutRef := strings.TrimSpace(params.PayoutRef)

	providerRow, err := queries.GetProviderAccount(ctx, sqlcgen.GetProviderAccountParams{
		ID:             params.ProviderAccountID,
		OrganizationID: params.Tenant.OrganizationID(),
	})
	if err != nil {
		return domain.Payout{}, mapError(err)
	}
	if providerRow.Status != string(domain.ProviderAccountStatusActive) {
		return domain.Payout{}, fmt.Errorf("%w: provider account must be active", ErrInvalidReference)
	}

	bankRow, err := queries.GetBankAccount(ctx, sqlcgen.GetBankAccountParams{
		ID:             params.BankAccountID,
		OrganizationID: params.Tenant.OrganizationID(),
	})
	if err != nil {
		return domain.Payout{}, mapError(err)
	}
	if bankRow.Currency != currency {
		return domain.Payout{}, fmt.Errorf("%w: bank account currency mismatch", ErrInvalidReference)
	}
	if bankRow.Status != string(domain.BankAccountStatusActive) {
		return domain.Payout{}, fmt.Errorf("%w: bank account must be active", ErrInvalidReference)
	}

	if err := acquireReserveLock(ctx, queries, params.Tenant, params.ProviderAccountID, currency); err != nil {
		return domain.Payout{}, err
	}

	amount := params.AmountMinor
	occurredAt := params.OccurredAt
	var holdsMinor, releasesMinor, applicationsMinor int64
	if params.SettlementBatchID != nil {
		batchRow, err := queries.GetSettlementBatch(ctx, sqlcgen.GetSettlementBatchParams{
			ID:             *params.SettlementBatchID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return domain.Payout{}, mapError(err)
		}
		if batchRow.ProviderAccountID != params.ProviderAccountID {
			return domain.Payout{}, fmt.Errorf("%w: settlement batch provider mismatch", ErrInvalidReference)
		}
		if batchRow.Currency != currency {
			return domain.Payout{}, fmt.Errorf("%w: settlement batch currency mismatch", ErrInvalidReference)
		}
		if batchRow.Status == string(domain.SettlementBatchStatusReversed) {
			return domain.Payout{}, fmt.Errorf("%w: settlement batch is reversed", ErrInvalidReference)
		}
		if occurredAt.IsZero() {
			occurredAt = batchRow.OccurredAt.Time.UTC()
		}

		sums, err := queries.SumReserveMovementsForSettlementBatch(ctx, sqlcgen.SumReserveMovementsForSettlementBatchParams{
			OrganizationID: params.Tenant.OrganizationID(),
			Column2:        params.SettlementBatchID.String(),
		})
		if err != nil {
			return domain.Payout{}, mapError(err)
		}
		holdsMinor = sums.HoldsMinor
		releasesMinor = sums.ReleasesMinor
		applicationsMinor = sums.ApplicationsMinor

		amount, err = reserveSub(batchRow.NetMinor, holdsMinor)
		if err != nil {
			return domain.Payout{}, err
		}
		amount, err = reserveAdd(amount, releasesMinor)
		if err != nil {
			return domain.Payout{}, err
		}
		amount, err = reserveAdd(amount, applicationsMinor)
		if err != nil {
			return domain.Payout{}, err
		}
	}

	carrySourceType := domain.PayoutCarryForwardSourceRequest
	carrySourceRef := payoutRef
	if params.SettlementBatchID != nil {
		carrySourceType = domain.PayoutCarryForwardSourceBatch
		carrySourceRef = params.SettlementBatchID.String()
	}
	payoutID, err := newID()
	if err != nil {
		return domain.Payout{}, err
	}
	amount, appliedCarry, err := r.applyPayoutCarryForward(ctx, queries, params, amount, payoutID, carrySourceType, carrySourceRef)
	if err != nil {
		return domain.Payout{}, err
	}
	if amount <= 0 {
		return domain.Payout{}, ErrNegativePayout
	}

	provenance, err := json.Marshal(map[string]any{
		"payout_ref":                 payoutRef,
		"bank_account_id":            params.BankAccountID,
		"settlement_batch_id":        params.SettlementBatchID,
		"reserve_holds_minor":        holdsMinor,
		"reserve_releases_minor":     releasesMinor,
		"reserve_applications_minor": applicationsMinor,
		"carry_forward_minor":        appliedCarry,
	})
	if err != nil {
		return domain.Payout{}, fmt.Errorf("marshal payout provenance: %w", err)
	}

	entryID, err := newID()
	if err != nil {
		return domain.Payout{}, err
	}
	entry, err := r.createFinancialEntry(ctx, queries, entryID, CreateFinancialEntryParams{
		Tenant:            params.Tenant,
		ProviderAccountID: params.ProviderAccountID,
		EntryType:         domain.FinancialEntryPayoutDebit,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       amount,
		Currency:          currency,
		OccurredAt:        occurredAt.UTC(),
		EffectiveDate:     dateOnlyUTC(occurredAt),
		Source:            params.Source,
		Provenance:        provenance,
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         "payout:" + payoutID.String(),
	}, false)
	if err != nil {
		return domain.Payout{}, err
	}

	row, err := queries.CreatePayout(ctx, sqlcgen.CreatePayoutParams{
		ID:                     payoutID,
		OrganizationID:         params.Tenant.OrganizationID(),
		ProviderAccountID:      params.ProviderAccountID,
		BankAccountID:          params.BankAccountID,
		SettlementBatchID:      nullableUUID(params.SettlementBatchID),
		FinancialEntryID:       entry.ID,
		PayoutRef:              payoutRef,
		AmountMinor:            amount,
		CarryForwardMinor:      appliedCarry,
		Currency:               currency,
		Status:                 string(domain.PayoutStatusExpected),
		AllocationStatus:       string(domain.PayoutAllocationUnallocated),
		PaidAt:                 nullableTimestamptz(nil),
		AllocatedAmountMinor:   0,
		UnallocatedAmountMinor: amount,
		RawSourceID:            nullableUUID(params.RawSourceID),
	})
	if err != nil {
		return domain.Payout{}, mapError(err)
	}
	payout := payoutFromRow(row)

	if params.SettlementBatchID != nil {
		if _, err := queries.LinkSettlementBatchReserveMovements(ctx, sqlcgen.LinkSettlementBatchReserveMovementsParams{
			PayoutID:       nullableUUID(&payoutID),
			OrganizationID: params.Tenant.OrganizationID(),
			Column3:        params.SettlementBatchID.String(),
		}); err != nil {
			return domain.Payout{}, mapError(err)
		}
		evidence, err := json.Marshal(map[string]any{
			"automatic":           true,
			"settlement_batch_id": *params.SettlementBatchID,
			"payout_id":           payout.ID,
		})
		if err != nil {
			return domain.Payout{}, fmt.Errorf("marshal automatic payout allocation evidence: %w", err)
		}
		if _, err := r.insertPayoutAllocation(ctx, queries, AllocatePayoutParams{
			Tenant:            params.Tenant,
			PayoutID:          payout.ID,
			SettlementBatchID: params.SettlementBatchID,
			AmountMinor:       payout.AmountMinor,
			Evidence:          evidence,
			ActorType:         params.Audit.ActorType,
			ActorID:           params.Audit.ActorID,
			Audit:             params.Audit,
		}); err != nil {
			return domain.Payout{}, err
		}
		payout, err = r.refreshPayoutAllocationTotals(ctx, queries, params.Tenant, payout)
		if err != nil {
			return domain.Payout{}, err
		}
	} else {
		if _, err := r.syncPayoutSuspense(ctx, queries, params.Tenant, payout, params.Audit); err != nil {
			return domain.Payout{}, err
		}
	}

	after, err := json.Marshal(payoutAuditPayload(payout))
	if err != nil {
		return domain.Payout{}, fmt.Errorf("marshal payout audit: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     params.Tenant,
		Audit:      params.Audit,
		Action:     auditActionPayoutCreate,
		EntityType: auditEntityPayout,
		EntityID:   payout.ID,
		After:      after,
	}); err != nil {
		return domain.Payout{}, err
	}
	return payout, nil
}

func (r *Repository) GetPayout(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.Payout, error) {
	row, err := r.queries.GetPayout(ctx, sqlcgen.GetPayoutParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.Payout{}, mapError(err)
	}
	return payoutFromRow(row), nil
}

func (r *Repository) GetPayoutByRef(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, payoutRef string) (domain.Payout, error) {
	row, err := r.queries.GetPayoutByRef(ctx, sqlcgen.GetPayoutByRefParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		PayoutRef:         payoutRef,
	})
	if err != nil {
		return domain.Payout{}, mapError(err)
	}
	return payoutFromRow(row), nil
}

func (r *Repository) ListPayouts(ctx context.Context, params ListPayoutsParams) ([]domain.Payout, error) {
	limit := params.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var status *string
	if params.Status != nil {
		value := string(*params.Status)
		status = &value
	}
	var allocationStatus *string
	if params.AllocationStatus != nil {
		value := string(*params.AllocationStatus)
		allocationStatus = &value
	}
	rows, err := r.queries.ListPayouts(ctx, sqlcgen.ListPayoutsParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		BankAccountID:     nullableUUID(params.BankAccountID),
		Status:            nullableTextPtr(status),
		AllocationStatus:  nullableTextPtr(allocationStatus),
		FromDate:          nullableDate(params.From),
		ToDate:            nullableDate(params.To),
		Limit:             int32FromInt(limit),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.Payout, 0, len(rows))
	for _, row := range rows {
		items = append(items, payoutFromRow(row))
	}
	return items, nil
}

func (r *Repository) UpdatePayoutStatus(ctx context.Context, params UpdatePayoutStatusParams) (domain.Payout, error) {
	var payout domain.Payout
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.LockPayout(ctx, sqlcgen.LockPayoutParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := payoutFromRow(row)
		if !domain.PayoutStatusTransitionAllowed(current.Status, params.Status) {
			return fmt.Errorf("%w: payout status %s cannot move to %s", ErrInvalidReference, current.Status, params.Status)
		}
		if current.Status == params.Status {
			payout = current
			return nil
		}

		paidAt := current.PaidAt
		if params.PaidAt != nil {
			value := params.PaidAt.UTC()
			paidAt = &value
		}
		if params.Status == domain.PayoutStatusPaidOut && paidAt == nil {
			now := time.Now().UTC()
			paidAt = &now
		}
		if params.Status == domain.PayoutStatusExpected {
			paidAt = nil
		}

		updatedRow, err := queries.UpdatePayoutStatus(ctx, sqlcgen.UpdatePayoutStatusParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			Status:         string(params.Status),
			PaidAt:         nullableTimestamptz(paidAt),
		})
		if err != nil {
			return mapError(err)
		}
		payout = payoutFromRow(updatedRow)

		before, err := json.Marshal(payoutAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal payout audit before: %w", err)
		}
		after, err := json.Marshal(payoutAuditPayload(payout))
		if err != nil {
			return fmt.Errorf("marshal payout audit after: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionPayoutStatusUpdate,
			EntityType: auditEntityPayout,
			EntityID:   payout.ID,
			Before:     before,
			After:      after,
			Reason:     params.Reason,
		})
	})
	if err != nil {
		return domain.Payout{}, err
	}
	return payout, nil
}

func validateCreatePayoutParams(params CreatePayoutParams) error {
	fields := make([]string, 0, 6)
	if !params.Tenant.Valid() {
		fields = append(fields, "tenant")
	}
	if params.ProviderAccountID == uuid.Nil {
		fields = append(fields, "provider_account_id")
	}
	if params.BankAccountID == uuid.Nil {
		fields = append(fields, "bank_account_id")
	}
	if strings.TrimSpace(params.PayoutRef) == "" || len(strings.TrimSpace(params.PayoutRef)) > 200 {
		fields = append(fields, "payout_ref")
	}
	if len(strings.TrimSpace(params.Currency)) != 3 {
		fields = append(fields, "currency")
	}
	if params.SettlementBatchID == nil && params.AmountMinor <= 0 {
		fields = append(fields, "amount_minor")
	}
	switch params.Source {
	case domain.FinancialEntrySourceProvider, domain.FinancialEntrySourceReport, domain.FinancialEntrySourceManual:
	default:
		fields = append(fields, "source")
	}
	if len(params.Audit.ActorType) == 0 {
		fields = append(fields, "audit")
	}
	if len(fields) > 0 {
		return fmt.Errorf("%w: invalid payout: %s", ErrInvalidReference, strings.Join(fields, ", "))
	}
	return nil
}

type payoutAudit struct {
	ID                     uuid.UUID  `json:"id"`
	ProviderAccountID      uuid.UUID  `json:"provider_account_id"`
	BankAccountID          uuid.UUID  `json:"bank_account_id"`
	SettlementBatchID      *uuid.UUID `json:"settlement_batch_id,omitempty"`
	PayoutRef              string     `json:"payout_ref"`
	AmountMinor            int64      `json:"amount_minor"`
	CarryForwardMinor      int64      `json:"carry_forward_minor"`
	Currency               string     `json:"currency"`
	Status                 string     `json:"status"`
	AllocationStatus       string     `json:"allocation_status"`
	AllocatedAmountMinor   int64      `json:"allocated_amount_minor"`
	UnallocatedAmountMinor int64      `json:"unallocated_amount_minor"`
}

func payoutAuditPayload(payout domain.Payout) payoutAudit {
	return payoutAudit{
		ID:                     payout.ID,
		ProviderAccountID:      payout.ProviderAccountID,
		BankAccountID:          payout.BankAccountID,
		SettlementBatchID:      payout.SettlementBatchID,
		PayoutRef:              payout.PayoutRef,
		AmountMinor:            payout.AmountMinor,
		CarryForwardMinor:      payout.CarryForwardMinor,
		Currency:               payout.Currency,
		Status:                 string(payout.Status),
		AllocationStatus:       string(payout.AllocationStatus),
		AllocatedAmountMinor:   payout.AllocatedAmountMinor,
		UnallocatedAmountMinor: payout.UnallocatedAmountMinor,
	}
}

func payoutFromRow(row sqlcgen.Payout) domain.Payout {
	return domain.Payout{
		ID:                     row.ID,
		OrganizationID:         row.OrganizationID,
		ProviderAccountID:      row.ProviderAccountID,
		BankAccountID:          row.BankAccountID,
		SettlementBatchID:      uuidPtr(row.SettlementBatchID),
		FinancialEntryID:       row.FinancialEntryID,
		PayoutRef:              row.PayoutRef,
		AmountMinor:            row.AmountMinor,
		CarryForwardMinor:      row.CarryForwardMinor,
		Currency:               row.Currency,
		Status:                 domain.PayoutStatus(row.Status),
		AllocationStatus:       domain.PayoutAllocationStatus(row.AllocationStatus),
		PaidAt:                 timePtr(row.PaidAt),
		AllocatedAmountMinor:   row.AllocatedAmountMinor,
		UnallocatedAmountMinor: row.UnallocatedAmountMinor,
		RawSourceID:            uuidPtr(row.RawSourceID),
		CreatedAt:              row.CreatedAt.Time.UTC(),
	}
}

func dateOnlyUTC(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}
