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
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

type AllocatePayoutParams struct {
	Tenant                Tenant
	PayoutID              uuid.UUID
	ProviderTransactionID *uuid.UUID
	SettlementBatchID     *uuid.UUID
	AmountMinor           int64
	Evidence              json.RawMessage
	ActorType             domain.AuditActorType
	ActorID               *uuid.UUID
	Audit                 AuditInfo
}

type AllocatePayoutResult struct {
	Payout     domain.Payout
	Allocation domain.PayoutAllocation
	Exception  *domain.ExceptionCase
}

func (r *Repository) AllocatePayout(ctx context.Context, params AllocatePayoutParams) (AllocatePayoutResult, error) {
	if err := validateAllocatePayoutParams(params); err != nil {
		return AllocatePayoutResult{}, err
	}
	var result AllocatePayoutResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		allocated, payout, exception, err := r.allocatePayoutTx(ctx, queries, params)
		if err != nil {
			return err
		}
		result.Payout = payout
		result.Allocation = allocated
		result.Exception = exception

		after, err := json.Marshal(payoutAllocationAuditPayload(allocated))
		if err != nil {
			return fmt.Errorf("marshal payout allocation audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionPayoutAllocationCreate,
			EntityType: auditEntityPayoutAllocation,
			EntityID:   allocated.ID,
			After:      after,
		})
	})
	if err != nil {
		return AllocatePayoutResult{}, err
	}
	return result, nil
}

func (r *Repository) allocatePayoutTx(ctx context.Context, queries *sqlcgen.Queries, params AllocatePayoutParams) (domain.PayoutAllocation, domain.Payout, *domain.ExceptionCase, error) {
	row, err := queries.LockPayout(ctx, sqlcgen.LockPayoutParams{
		ID:             params.PayoutID,
		OrganizationID: params.Tenant.OrganizationID(),
	})
	if err != nil {
		return domain.PayoutAllocation{}, domain.Payout{}, nil, mapError(err)
	}
	payout := payoutFromRow(row)
	if payout.Status == domain.PayoutStatusReturned {
		return domain.PayoutAllocation{}, domain.Payout{}, nil, fmt.Errorf("%w: returned payout cannot be allocated", ErrInvalidReference)
	}

	allocatedTotal, err := queries.SumActivePayoutAllocations(ctx, sqlcgen.SumActivePayoutAllocationsParams{
		OrganizationID: params.Tenant.OrganizationID(),
		PayoutID:       payout.ID,
	})
	if err != nil {
		return domain.PayoutAllocation{}, domain.Payout{}, nil, mapError(err)
	}
	remaining, err := reserveSub(payout.AmountMinor, allocatedTotal)
	if err != nil {
		return domain.PayoutAllocation{}, domain.Payout{}, nil, err
	}
	if remaining <= 0 || params.AmountMinor > remaining {
		return domain.PayoutAllocation{}, domain.Payout{}, nil, ErrOverAllocation
	}

	if params.ProviderTransactionID != nil {
		transactionRow, err := queries.LockProviderTransaction(ctx, sqlcgen.LockProviderTransactionParams{
			ID:             *params.ProviderTransactionID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, mapError(err)
		}
		transaction := providerTransactionFromRow(transactionRow)
		if transaction.ProviderAccountID != payout.ProviderAccountID || transaction.Currency != payout.Currency {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, fmt.Errorf("%w: payout target account or currency mismatch", ErrInvalidReference)
		}
		targetTotal, err := queries.SumActivePayoutAllocationsForTransaction(ctx, sqlcgen.SumActivePayoutAllocationsForTransactionParams{
			OrganizationID:        params.Tenant.OrganizationID(),
			ProviderTransactionID: nullableUUID(params.ProviderTransactionID),
		})
		if err != nil {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, mapError(err)
		}
		if targetTotal+params.AmountMinor > transaction.AmountMinor {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, ErrOverAllocation
		}
	} else {
		batchRow, err := queries.GetSettlementBatch(ctx, sqlcgen.GetSettlementBatchParams{
			ID:             *params.SettlementBatchID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, mapError(err)
		}
		if batchRow.ProviderAccountID != payout.ProviderAccountID || batchRow.Currency != payout.Currency {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, fmt.Errorf("%w: payout target account or currency mismatch", ErrInvalidReference)
		}
		if batchRow.Status == string(domain.SettlementBatchStatusReversed) {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, fmt.Errorf("%w: settlement batch is reversed", ErrInvalidReference)
		}
		targetTotal, err := queries.SumActivePayoutAllocationsForBatch(ctx, sqlcgen.SumActivePayoutAllocationsForBatchParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			SettlementBatchID: nullableUUID(params.SettlementBatchID),
		})
		if err != nil {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, mapError(err)
		}
		if batchRow.NetMinor <= 0 || targetTotal+params.AmountMinor > batchRow.NetMinor {
			return domain.PayoutAllocation{}, domain.Payout{}, nil, ErrOverAllocation
		}
	}

	allocation, err := r.insertPayoutAllocation(ctx, queries, params)
	if err != nil {
		return domain.PayoutAllocation{}, domain.Payout{}, nil, err
	}
	payout, err = r.refreshPayoutAllocationTotals(ctx, queries, params.Tenant, payout)
	if err != nil {
		return domain.PayoutAllocation{}, domain.Payout{}, nil, err
	}
	exception, err := r.syncPayoutSuspense(ctx, queries, params.Tenant, payout, params.Audit)
	if err != nil {
		return domain.PayoutAllocation{}, domain.Payout{}, nil, err
	}
	return allocation, payout, exception, nil
}

func validateAllocatePayoutParams(params AllocatePayoutParams) error {
	fields := make([]string, 0, 5)
	if !params.Tenant.Valid() {
		fields = append(fields, "tenant")
	}
	if params.PayoutID == uuid.Nil {
		fields = append(fields, "payout_id")
	}
	if (params.ProviderTransactionID == nil) == (params.SettlementBatchID == nil) {
		fields = append(fields, "target")
	}
	if params.AmountMinor <= 0 {
		fields = append(fields, "amount_minor")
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
		return fmt.Errorf("%w: invalid payout allocation: %s", ErrInvalidReference, strings.Join(fields, ", "))
	}
	return nil
}

func (r *Repository) insertPayoutAllocation(ctx context.Context, queries *sqlcgen.Queries, params AllocatePayoutParams) (domain.PayoutAllocation, error) {
	id, err := newID()
	if err != nil {
		return domain.PayoutAllocation{}, err
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	row, err := queries.CreatePayoutAllocation(ctx, sqlcgen.CreatePayoutAllocationParams{
		ID:                    id,
		OrganizationID:        params.Tenant.OrganizationID(),
		PayoutID:              params.PayoutID,
		ProviderTransactionID: nullableUUID(params.ProviderTransactionID),
		SettlementBatchID:     nullableUUID(params.SettlementBatchID),
		AmountMinor:           params.AmountMinor,
		Evidence:              evidence,
		ActorType:             string(params.ActorType),
		ActorID:               nullableUUID(params.ActorID),
		Status:                string(domain.PayoutAllocationStateActive),
	})
	if err != nil {
		return domain.PayoutAllocation{}, mapError(err)
	}
	return payoutAllocationFromRow(row), nil
}

func (r *Repository) refreshPayoutAllocationTotals(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, payout domain.Payout) (domain.Payout, error) {
	total, err := queries.SumActivePayoutAllocations(ctx, sqlcgen.SumActivePayoutAllocationsParams{
		OrganizationID: tenant.OrganizationID(),
		PayoutID:       payout.ID,
	})
	if err != nil {
		return domain.Payout{}, mapError(err)
	}
	unallocated, err := reserveSub(payout.AmountMinor, total)
	if err != nil {
		return domain.Payout{}, err
	}
	if total < 0 || unallocated < 0 {
		return domain.Payout{}, fmt.Errorf("%w: payout allocation total out of range", ErrInvalidReference)
	}
	status := domain.PayoutAllocationPartiallyAllocated
	switch {
	case total == 0:
		status = domain.PayoutAllocationUnallocated
	case unallocated == 0:
		status = domain.PayoutAllocationAllocated
	}
	row, err := queries.UpdatePayoutAllocationTotals(ctx, sqlcgen.UpdatePayoutAllocationTotalsParams{
		ID:                     payout.ID,
		OrganizationID:         tenant.OrganizationID(),
		AllocatedAmountMinor:   total,
		UnallocatedAmountMinor: unallocated,
		AllocationStatus:       string(status),
	})
	if err != nil {
		return domain.Payout{}, mapError(err)
	}
	return payoutFromRow(row), nil
}

func (r *Repository) syncPayoutSuspense(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, payout domain.Payout, audit AuditInfo) (*domain.ExceptionCase, error) {
	existing, err := queries.GetOpenPayoutException(ctx, sqlcgen.GetOpenPayoutExceptionParams{
		OrganizationID: tenant.OrganizationID(),
		EntityID:       payout.ID,
		Currency:       payout.Currency,
	})
	found := true
	if errors.Is(err, pgx.ErrNoRows) {
		found = false
	} else if err != nil {
		return nil, mapError(err)
	}

	if payout.UnallocatedAmountMinor == 0 {
		if !found {
			return nil, nil
		}
		before, err := json.Marshal(exceptionAuditPayload(exceptionCaseFromRow(existing)))
		if err != nil {
			return nil, fmt.Errorf("marshal payout suspense before: %w", err)
		}
		resolvedRow, err := queries.ResolvePayoutException(ctx, sqlcgen.ResolvePayoutExceptionParams{
			ID:             existing.ID,
			OrganizationID: tenant.OrganizationID(),
			ResolutionType: nullableText("allocated"),
			ResolutionNote: nullableText("payout fully allocated"),
		})
		if err != nil {
			return nil, mapError(err)
		}
		resolved := exceptionCaseFromRow(resolvedRow)
		after, err := json.Marshal(exceptionAuditPayload(resolved))
		if err != nil {
			return nil, fmt.Errorf("marshal payout suspense after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     tenant,
			Audit:      audit,
			Action:     auditActionExceptionResolve,
			EntityType: auditEntityException,
			EntityID:   resolved.ID,
			Before:     before,
			After:      after,
			Reason:     "payout fully allocated",
		}); err != nil {
			return nil, err
		}
		return &resolved, nil
	}

	evidence, err := json.Marshal(map[string]any{
		"payout_id":                payout.ID,
		"amount_minor":             payout.AmountMinor,
		"allocated_amount_minor":   payout.AllocatedAmountMinor,
		"unallocated_amount_minor": payout.UnallocatedAmountMinor,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal payout suspense evidence: %w", err)
	}
	if found {
		if existing.AmountMinor.Valid && existing.AmountMinor.Int64 == payout.UnallocatedAmountMinor {
			exception := exceptionCaseFromRow(existing)
			return &exception, nil
		}
		row, err := queries.UpdatePayoutExceptionAmount(ctx, sqlcgen.UpdatePayoutExceptionAmountParams{
			ID:             existing.ID,
			OrganizationID: tenant.OrganizationID(),
			AmountMinor:    pgtype.Int8{Int64: payout.UnallocatedAmountMinor, Valid: true},
			Evidence:       evidence,
		})
		if err != nil {
			return nil, mapError(err)
		}
		exception := exceptionCaseFromRow(row)
		return &exception, nil
	}

	id, err := newID()
	if err != nil {
		return nil, err
	}
	row, err := queries.CreateExceptionCase(ctx, sqlcgen.CreateExceptionCaseParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
		Layer:          string(domain.ExceptionLayerSettlement),
		Type:           "unallocated_payout",
		ReasonCode:     "UNALLOCATED_PAYOUT",
		Severity:       string(domain.ExceptionSeverityMedium),
		Status:         string(domain.ExceptionStatusOpen),
		EntityType:     "payout",
		EntityID:       payout.ID,
		AmountMinor:    pgtype.Int8{Int64: payout.UnallocatedAmountMinor, Valid: true},
		Currency:       payout.Currency,
		Evidence:       evidence,
		OpenedAt:       timestamptz(time.Now().UTC()),
	})
	if err != nil {
		return nil, mapError(err)
	}
	exception := exceptionCaseFromRow(row)
	after, err := json.Marshal(exceptionAuditPayload(exception))
	if err != nil {
		return nil, fmt.Errorf("marshal payout suspense audit: %w", err)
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

func (r *Repository) ListPayoutAllocations(ctx context.Context, tenant Tenant, payoutID uuid.UUID) ([]domain.PayoutAllocation, error) {
	rows, err := r.queries.ListPayoutAllocations(ctx, sqlcgen.ListPayoutAllocationsParams{
		OrganizationID: tenant.OrganizationID(),
		PayoutID:       payoutID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.PayoutAllocation, 0, len(rows))
	for _, row := range rows {
		items = append(items, payoutAllocationFromRow(row))
	}
	return items, nil
}

type payoutAllocationAudit struct {
	ID                    uuid.UUID  `json:"id"`
	PayoutID              uuid.UUID  `json:"payout_id"`
	ProviderTransactionID *uuid.UUID `json:"provider_transaction_id,omitempty"`
	SettlementBatchID     *uuid.UUID `json:"settlement_batch_id,omitempty"`
	AmountMinor           int64      `json:"amount_minor"`
	Status                string     `json:"status"`
	ActorType             string     `json:"actor_type"`
	ActorID               *uuid.UUID `json:"actor_id,omitempty"`
}

func payoutAllocationAuditPayload(allocation domain.PayoutAllocation) payoutAllocationAudit {
	return payoutAllocationAudit{
		ID:                    allocation.ID,
		PayoutID:              allocation.PayoutID,
		ProviderTransactionID: allocation.ProviderTransactionID,
		SettlementBatchID:     allocation.SettlementBatchID,
		AmountMinor:           allocation.AmountMinor,
		Status:                string(allocation.Status),
		ActorType:             string(allocation.ActorType),
		ActorID:               allocation.ActorID,
	}
}

func payoutAllocationFromRow(row sqlcgen.PayoutAllocation) domain.PayoutAllocation {
	return domain.PayoutAllocation{
		ID:                    row.ID,
		OrganizationID:        row.OrganizationID,
		PayoutID:              row.PayoutID,
		ProviderTransactionID: uuidPtr(row.ProviderTransactionID),
		SettlementBatchID:     uuidPtr(row.SettlementBatchID),
		AmountMinor:           row.AmountMinor,
		RunID:                 uuidPtr(row.RunID),
		MatchGroupID:          uuidPtr(row.MatchGroupID),
		RuleID:                uuidPtr(row.RuleID),
		RuleVersion:           intPtr(row.RuleVersion),
		Evidence:              json.RawMessage(row.Evidence),
		ActorType:             domain.ActorType(row.ActorType),
		ActorID:               uuidPtr(row.ActorID),
		Status:                domain.PayoutAllocationState(row.Status),
		CreatedAt:             row.CreatedAt.Time.UTC(),
	}
}
