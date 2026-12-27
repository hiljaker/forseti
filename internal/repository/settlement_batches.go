package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type SettlementLineInput struct {
	FinancialEntryID uuid.UUID
	AmountMinor      int64
	Type             domain.SettlementLineType
	Direction        domain.FinancialDirection
}

type SettlementBatchDiscrepancy struct {
	ExpectedFeeMinor int64
	ActualFeeMinor   int64
	VarianceMinor    int64
	ToleranceMinor   int64
	Evidence         json.RawMessage
}

type SettlementBatchRounding struct {
	AmountMinor int64
	Direction   domain.FinancialDirection
}

// SettlementReserveHold adalah hold yang dihitung service dari policy yang
// berlaku pada tanggal batch. Repository membuat financial entry dan movement
// reserve di transaksi yang sama dengan batch.
type SettlementReserveHold struct {
	ReservePolicyID   uuid.UUID
	PolicyVersion     int
	Basis             domain.ReserveBasis
	BasisMinor        int64
	Rate              domain.Rate
	AmountMinor       int64
	ReleaseEligibleAt time.Time
}

type CreateSettlementBatchParams struct {
	Tenant            Tenant
	ProviderAccountID uuid.UUID
	BatchRef          string
	PeriodStart       time.Time
	PeriodEnd         time.Time
	Currency          string
	GrossMinor        int64
	FeeMinor          int64
	TaxMinor          int64
	NetMinor          int64
	CarryForwardMinor int64
	OccurredAt        time.Time
	Lines             []SettlementLineInput
	Discrepancy       *SettlementBatchDiscrepancy
	Rounding          *SettlementBatchRounding
	ReserveHold       *SettlementReserveHold
	Audit             AuditInfo
}

type CreateSettlementBatchResult struct {
	Batch         domain.SettlementBatch
	Lines         []domain.SettlementLine
	Exception     *domain.ExceptionCase
	RoundingEntry *domain.FinancialEntry
	ReserveHold   *domain.ReserveMovement
}

func (r *Repository) CreateSettlementBatch(ctx context.Context, params CreateSettlementBatchParams) (CreateSettlementBatchResult, error) {
	if len(params.Lines) == 0 {
		return CreateSettlementBatchResult{}, fmt.Errorf("%w: settlement batch requires at least one line", ErrInvalidReference)
	}
	batchID, err := newID()
	if err != nil {
		return CreateSettlementBatchResult{}, err
	}
	var result CreateSettlementBatchResult
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		batchRow, err := queries.CreateSettlementBatch(ctx, sqlcgen.CreateSettlementBatchParams{
			ID:                batchID,
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
			BatchRef:          nullableText(params.BatchRef),
			PeriodStart:       dateFromTime(params.PeriodStart),
			PeriodEnd:         dateFromTime(params.PeriodEnd),
			Currency:          params.Currency,
			GrossMinor:        params.GrossMinor,
			FeeMinor:          params.FeeMinor,
			TaxMinor:          params.TaxMinor,
			NetMinor:          params.NetMinor,
			CarryForwardMinor: params.CarryForwardMinor,
			Status:            string(domain.SettlementBatchStatusOpen),
			OccurredAt:        timestamptz(params.OccurredAt),
		})
		if err != nil {
			return mapError(err)
		}
		batch := settlementBatchFromRow(batchRow)

		lines := make([]domain.SettlementLine, 0, len(params.Lines))
		for _, input := range params.Lines {
			entry, err := queries.GetFinancialEntry(ctx, sqlcgen.GetFinancialEntryParams{
				ID:             input.FinancialEntryID,
				OrganizationID: params.Tenant.OrganizationID(),
			})
			if err != nil {
				return mapError(err)
			}
			if entry.ProviderAccountID != params.ProviderAccountID || entry.Currency != params.Currency {
				return fmt.Errorf("%w: settlement line entry must match provider account and currency", ErrInvalidReference)
			}
			if input.AmountMinor <= 0 || input.AmountMinor > entry.AmountMinor {
				return fmt.Errorf("%w: settlement line amount exceeds entry", ErrInvalidReference)
			}
			id, err := newID()
			if err != nil {
				return err
			}
			lineRow, err := queries.CreateSettlementLine(ctx, sqlcgen.CreateSettlementLineParams{
				ID:                id,
				OrganizationID:    params.Tenant.OrganizationID(),
				SettlementBatchID: batch.ID,
				FinancialEntryID:  input.FinancialEntryID,
				AmountMinor:       input.AmountMinor,
				Type:              string(input.Type),
				Direction:         string(input.Direction),
			})
			if err != nil {
				return mapError(err)
			}
			lines = append(lines, settlementLineFromRow(lineRow))
		}

		if params.Rounding != nil && params.Rounding.AmountMinor > 0 {
			id, err := newID()
			if err != nil {
				return err
			}
			provenance, err := json.Marshal(map[string]any{
				"settlement_batch_id": batch.ID,
				"reason":              "rounding_adjustment",
			})
			if err != nil {
				return fmt.Errorf("marshal rounding provenance: %w", err)
			}
			entry, err := r.createFinancialEntry(ctx, queries, id, CreateFinancialEntryParams{
				Tenant:            params.Tenant,
				ProviderAccountID: params.ProviderAccountID,
				EntryType:         domain.FinancialEntryRoundingAdjustment,
				Direction:         params.Rounding.Direction,
				AmountMinor:       params.Rounding.AmountMinor,
				Currency:          params.Currency,
				OccurredAt:        params.OccurredAt.UTC(),
				EffectiveDate:     effectiveDate(params.OccurredAt),
				Source:            domain.FinancialEntrySourceManual,
				Provenance:        provenance,
				Status:            domain.FinancialEntryStatusActive,
				SourceKey:         "settlement_batch:" + batch.ID.String() + ":rounding_adjustment",
			}, false)
			if err != nil {
				return err
			}
			result.RoundingEntry = &entry
			lineID, err := newID()
			if err != nil {
				return err
			}
			lineRow, err := queries.CreateSettlementLine(ctx, sqlcgen.CreateSettlementLineParams{
				ID:                lineID,
				OrganizationID:    params.Tenant.OrganizationID(),
				SettlementBatchID: batch.ID,
				FinancialEntryID:  entry.ID,
				AmountMinor:       entry.AmountMinor,
				Type:              string(domain.SettlementLineRoundingAdjustment),
				Direction:         string(entry.Direction),
			})
			if err != nil {
				return mapError(err)
			}
			lines = append(lines, settlementLineFromRow(lineRow))
		}

		if params.ReserveHold != nil {
			if err := acquireReserveLock(ctx, queries, params.Tenant, params.ProviderAccountID, params.Currency); err != nil {
				return err
			}
			evidence, err := json.Marshal(map[string]any{
				"settlement_batch_id":    batch.ID,
				"reserve_policy_id":      params.ReserveHold.ReservePolicyID,
				"reserve_policy_version": params.ReserveHold.PolicyVersion,
				"basis":                  string(params.ReserveHold.Basis),
				"basis_minor":            params.ReserveHold.BasisMinor,
				"rate":                   params.ReserveHold.Rate.String(),
				"gross_minor":            params.GrossMinor,
				"net_minor":              params.NetMinor,
			})
			if err != nil {
				return fmt.Errorf("marshal reserve hold evidence: %w", err)
			}
			movement, err := r.createReserveMovement(ctx, queries, ReserveMovementParams{
				Tenant:            params.Tenant,
				ProviderAccountID: params.ProviderAccountID,
				ReservePolicyID:   params.ReserveHold.ReservePolicyID,
				MovementType:      domain.ReserveMovementHold,
				Direction:         domain.FinancialDirectionOut,
				AmountMinor:       params.ReserveHold.AmountMinor,
				Currency:          params.Currency,
				EffectiveDate:     effectiveDate(params.OccurredAt),
				ReleaseEligibleAt: &params.ReserveHold.ReleaseEligibleAt,
				SourceKey:         "reserve:hold:settlement:" + batch.ID.String(),
				ActorType:         domain.AuditActorSystem,
				Evidence:          evidence,
				Audit:             params.Audit,
			})
			if err != nil {
				return err
			}
			result.ReserveHold = &movement
		}

		if params.Discrepancy != nil {
			exceptionID, err := newID()
			if err != nil {
				return err
			}
			evidence := params.Discrepancy.Evidence
			if len(evidence) == 0 {
				evidence = json.RawMessage(`{}`)
			}
			now := time.Now().UTC()
			dueAt := domain.ExceptionDueAt(now, domain.ExceptionSeverityMedium)
			exceptionRow, err := queries.CreateExceptionCase(ctx, sqlcgen.CreateExceptionCaseParams{
				ID:             exceptionID,
				OrganizationID: params.Tenant.OrganizationID(),
				Layer:          string(domain.ExceptionLayerSettlement),
				Type:           "fee_discrepancy",
				ReasonCode:     "FEE_DISCREPANCY",
				Severity:       string(domain.ExceptionSeverityMedium),
				Status:         string(domain.ExceptionStatusOpen),
				EntityType:     "settlement_batch",
				EntityID:       batch.ID,
				AmountMinor:    pgtype.Int8{Int64: params.Discrepancy.VarianceMinor, Valid: true},
				Currency:       params.Currency,
				Evidence:       evidence,
				OpenedAt:       timestamptz(now),
				DueAt:          timestamptz(dueAt),
			})
			if err != nil {
				return mapError(err)
			}
			exception := exceptionCaseFromRow(exceptionRow)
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
		}

		after, err := json.Marshal(settlementBatchAuditPayload(batch))
		if err != nil {
			return fmt.Errorf("marshal settlement batch audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionSettlementBatchCreate,
			EntityType: auditEntitySettlementBatch,
			EntityID:   batch.ID,
			After:      after,
		}); err != nil {
			return err
		}

		result.Batch = batch
		result.Lines = lines
		return nil
	})
	if err != nil {
		return CreateSettlementBatchResult{}, err
	}
	return result, nil
}

func (r *Repository) GetSettlementBatch(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.SettlementBatchDetail, error) {
	row, err := r.queries.GetSettlementBatch(ctx, sqlcgen.GetSettlementBatchParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.SettlementBatchDetail{}, mapError(err)
	}
	lines, err := r.ListSettlementLines(ctx, tenant, id)
	if err != nil {
		return domain.SettlementBatchDetail{}, err
	}
	return domain.SettlementBatchDetail{Batch: settlementBatchFromRow(row), Lines: lines}, nil
}

type ListSettlementBatchesParams struct {
	Tenant            Tenant
	ProviderAccountID *uuid.UUID
	Status            string
	FromDate          *time.Time
	ToDate            *time.Time
	Limit             int
}

func (r *Repository) ListSettlementBatches(ctx context.Context, params ListSettlementBatchesParams) ([]domain.SettlementBatch, error) {
	limit := params.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := r.queries.ListSettlementBatches(ctx, sqlcgen.ListSettlementBatchesParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		Limit:             int32FromInt(limit),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		Status:            nullableText(params.Status),
		FromDate:          nullableDate(params.FromDate),
		ToDate:            nullableDate(params.ToDate),
	})
	if err != nil {
		return nil, mapError(err)
	}
	batches := make([]domain.SettlementBatch, 0, len(rows))
	for _, row := range rows {
		batches = append(batches, settlementBatchFromRow(row))
	}
	return batches, nil
}

func (r *Repository) ListSettlementLines(ctx context.Context, tenant Tenant, batchID uuid.UUID) ([]domain.SettlementLine, error) {
	rows, err := r.queries.ListSettlementLines(ctx, sqlcgen.ListSettlementLinesParams{
		OrganizationID:    tenant.OrganizationID(),
		SettlementBatchID: batchID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	lines := make([]domain.SettlementLine, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, settlementLineFromRow(row))
	}
	return lines, nil
}

func (r *Repository) SumSettlementLinesByType(ctx context.Context, tenant Tenant, batchID uuid.UUID) (map[domain.SettlementLineType]int64, error) {
	rows, err := r.queries.SumSettlementLinesByType(ctx, sqlcgen.SumSettlementLinesByTypeParams{
		OrganizationID:    tenant.OrganizationID(),
		SettlementBatchID: batchID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	totals := make(map[domain.SettlementLineType]int64, len(rows))
	for _, row := range rows {
		totals[domain.SettlementLineType(row.Type)] = row.Total
	}
	return totals, nil
}

func settlementBatchFromRow(row sqlcgen.SettlementBatch) domain.SettlementBatch {
	return domain.SettlementBatch{
		ID:                row.ID,
		OrganizationID:    row.OrganizationID,
		ProviderAccountID: row.ProviderAccountID,
		BatchRef:          textPtr(row.BatchRef),
		PeriodStart:       row.PeriodStart.Time.UTC(),
		PeriodEnd:         row.PeriodEnd.Time.UTC(),
		Currency:          row.Currency,
		GrossMinor:        row.GrossMinor,
		FeeMinor:          row.FeeMinor,
		TaxMinor:          row.TaxMinor,
		NetMinor:          row.NetMinor,
		CarryForwardMinor: row.CarryForwardMinor,
		Status:            domain.SettlementBatchStatus(row.Status),
		OccurredAt:        row.OccurredAt.Time.UTC(),
		CreatedAt:         row.CreatedAt.Time.UTC(),
	}
}

func settlementLineFromRow(row sqlcgen.SettlementLine) domain.SettlementLine {
	return domain.SettlementLine{
		ID:                row.ID,
		OrganizationID:    row.OrganizationID,
		SettlementBatchID: row.SettlementBatchID,
		FinancialEntryID:  row.FinancialEntryID,
		AmountMinor:       row.AmountMinor,
		Type:              domain.SettlementLineType(row.Type),
		Direction:         domain.FinancialDirection(row.Direction),
		CreatedAt:         row.CreatedAt.Time.UTC(),
	}
}

type settlementBatchAudit struct {
	ID                uuid.UUID `json:"id"`
	ProviderAccountID uuid.UUID `json:"provider_account_id"`
	BatchRef          *string   `json:"batch_ref,omitempty"`
	PeriodStart       string    `json:"period_start"`
	PeriodEnd         string    `json:"period_end"`
	Currency          string    `json:"currency"`
	GrossMinor        int64     `json:"gross_minor"`
	FeeMinor          int64     `json:"fee_minor"`
	TaxMinor          int64     `json:"tax_minor"`
	NetMinor          int64     `json:"net_minor"`
	CarryForwardMinor int64     `json:"carry_forward_minor"`
	Status            string    `json:"status"`
}

func settlementBatchAuditPayload(batch domain.SettlementBatch) settlementBatchAudit {
	return settlementBatchAudit{
		ID:                batch.ID,
		ProviderAccountID: batch.ProviderAccountID,
		BatchRef:          batch.BatchRef,
		PeriodStart:       batch.PeriodStart.Format("2006-01-02"),
		PeriodEnd:         batch.PeriodEnd.Format("2006-01-02"),
		Currency:          batch.Currency,
		GrossMinor:        batch.GrossMinor,
		FeeMinor:          batch.FeeMinor,
		TaxMinor:          batch.TaxMinor,
		NetMinor:          batch.NetMinor,
		CarryForwardMinor: batch.CarryForwardMinor,
		Status:            string(batch.Status),
	}
}
