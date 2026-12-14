package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

var ErrApprovalDecided = errors.New("repository: approval already decided")

type DecideManualMatchApprovalParams struct {
	Tenant     Tenant
	ApprovalID uuid.UUID
	Approve    bool
	Note       string
	Audit      AuditInfo
}

type DecideManualMatchApprovalResult struct {
	Approval   domain.Approval
	Allocation domain.Allocation
}

// DecideManualMatchApproval mengubah status approval dan menerapkan efek
// finansial allocation secara atomik. Approval yang sudah diputuskan tidak
// dapat diputuskan ulang.
func (r *Repository) DecideManualMatchApproval(ctx context.Context, params DecideManualMatchApprovalParams) (DecideManualMatchApprovalResult, error) {
	var result DecideManualMatchApprovalResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		approvalRow, err := queries.LockApproval(ctx, sqlcgen.LockApprovalParams{
			ID:             params.ApprovalID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		if approvalRow.Status != string(domain.ApprovalStatusPending) {
			return ErrApprovalDecided
		}
		if domain.ApprovalEntityType(approvalRow.EntityType) != domain.ApprovalEntityManualMatch {
			return ErrApprovalDecided
		}

		allocationRow, err := queries.LockAllocation(ctx, sqlcgen.LockAllocationParams{
			ID:             approvalRow.EntityID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		if domain.AllocationStatus(allocationRow.Status) != domain.AllocationStatusPendingApproval {
			return ErrApprovalDecided
		}
		allocation := allocationFromRow(allocationRow)

		status := domain.ApprovalStatusRejected
		allocationStatus := domain.AllocationStatusRejected
		if params.Approve {
			status = domain.ApprovalStatusApproved
			allocationStatus = domain.AllocationStatusActive
		}

		updatedAllocationRow, err := queries.UpdateAllocationStatus(ctx, sqlcgen.UpdateAllocationStatusParams{
			ID:             allocation.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			Status:         string(allocationStatus),
		})
		if err != nil {
			return mapError(err)
		}
		allocation = allocationFromRow(updatedAllocationRow)

		if params.Approve {
			if err := r.applyAllocationEffect(ctx, queries, params.Tenant, allocation); err != nil {
				return err
			}
		}

		approvedByType := string(params.Audit.ActorType)
		approvalRow, err = queries.DecideApproval(ctx, sqlcgen.DecideApprovalParams{
			ID:             approvalRow.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			Status:         string(status),
			ApprovedByType: nullableText(approvedByType),
			ApprovedBy:     nullableUUID(params.Audit.ActorID),
			Note:           nullableText(params.Note),
		})
		if err != nil {
			return mapError(err)
		}
		approval := approvalFromRow(approvalRow)

		afterApproval, err := json.Marshal(approvalAuditPayload(approval))
		if err != nil {
			return fmt.Errorf("marshal approval audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionApprovalDecide,
			EntityType: auditEntityApproval,
			EntityID:   approval.ID,
			After:      afterApproval,
			Reason:     params.Note,
		}); err != nil {
			return err
		}
		afterAllocation, err := json.Marshal(allocationAuditPayload(allocation))
		if err != nil {
			return fmt.Errorf("marshal allocation audit: %w", err)
		}
		action := auditActionAllocationActivate
		if !params.Approve {
			action = auditActionAllocationReject
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     action,
			EntityType: auditEntityAllocation,
			EntityID:   allocation.ID,
			After:      afterAllocation,
			Reason:     params.Note,
		}); err != nil {
			return err
		}

		result = DecideManualMatchApprovalResult{Approval: approval, Allocation: allocation}
		return nil
	})
	if err != nil {
		return DecideManualMatchApprovalResult{}, err
	}
	return result, nil
}

func (r *Repository) GetApproval(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.Approval, error) {
	row, err := r.queries.GetApproval(ctx, sqlcgen.GetApprovalParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.Approval{}, mapError(err)
	}
	return approvalFromRow(row), nil
}

func (r *Repository) applyAllocationEffect(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, allocation domain.Allocation) error {
	expectedRow, err := queries.LockExpectedPayment(ctx, sqlcgen.LockExpectedPaymentParams{
		ID:             allocation.ExpectedPaymentID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return mapError(err)
	}
	expected := expectedPaymentFromRow(expectedRow)
	expectedTotal, err := queries.SumActiveAllocationsForExpectedPayment(ctx, sqlcgen.SumActiveAllocationsForExpectedPaymentParams{
		OrganizationID:    tenant.OrganizationID(),
		ExpectedPaymentID: allocation.ExpectedPaymentID,
	})
	if err != nil {
		return mapError(err)
	}
	if expectedTotal > expected.ExpectedAmountMinor {
		return ErrOverAllocation
	}
	expectedStatus := domain.ExpectedPaymentStatusPartiallyPaid
	expectedReconciliation := domain.ReconciliationStatusPartiallyMatched
	if expectedTotal >= expected.ExpectedAmountMinor {
		expectedStatus = domain.ExpectedPaymentStatusPaid
		expectedReconciliation = domain.ReconciliationStatusMatched
	}
	if _, err := queries.UpdateExpectedPaymentAllocation(ctx, sqlcgen.UpdateExpectedPaymentAllocationParams{
		ID:                     expected.ID,
		OrganizationID:         tenant.OrganizationID(),
		AmountAllocatedMinor:   expectedTotal,
		AmountUnallocatedMinor: expected.ExpectedAmountMinor - expectedTotal,
		Status:                 string(expectedStatus),
		ReconciliationStatus:   string(expectedReconciliation),
	}); err != nil {
		return mapError(err)
	}

	transactionRow, err := queries.LockProviderTransaction(ctx, sqlcgen.LockProviderTransactionParams{
		ID:             allocation.ProviderTransactionID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return mapError(err)
	}
	transaction := providerTransactionFromRow(transactionRow)
	transactionTotal, err := queries.SumActiveAllocationsForTransaction(ctx, sqlcgen.SumActiveAllocationsForTransactionParams{
		OrganizationID:        tenant.OrganizationID(),
		ProviderTransactionID: allocation.ProviderTransactionID,
	})
	if err != nil {
		return mapError(err)
	}
	if transactionTotal > transaction.AmountMinor {
		return ErrOverAllocation
	}
	transactionReconciliation := domain.ReconciliationStatusPartiallyMatched
	if transactionTotal >= transaction.AmountMinor {
		transactionReconciliation = domain.ReconciliationStatusMatched
	}
	if _, err := queries.UpdateProviderTransactionReconciliation(ctx, sqlcgen.UpdateProviderTransactionReconciliationParams{
		ID:                   transaction.ID,
		OrganizationID:       tenant.OrganizationID(),
		ReconciliationStatus: string(transactionReconciliation),
	}); err != nil {
		return mapError(err)
	}
	return r.createPaymentCredit(ctx, queries, tenant, allocation, expected, transaction)
}

func approvalFromRow(row sqlcgen.Approval) domain.Approval {
	approval := domain.Approval{
		ID:              row.ID,
		OrganizationID:  row.OrganizationID,
		EntityType:      domain.ApprovalEntityType(row.EntityType),
		EntityID:        row.EntityID,
		RequestedByType: domain.AuditActorType(row.RequestedByType),
		RequestedBy:     uuidPtr(row.RequestedBy),
		Payload:         json.RawMessage(row.Payload),
		Status:          domain.ApprovalStatus(row.Status),
		Note:            row.Note.String,
		CreatedAt:       row.CreatedAt.Time.UTC(),
		DecidedAt:       timePtr(row.DecidedAt),
	}
	if row.ApprovedByType.Valid {
		value := domain.AuditActorType(row.ApprovedByType.String)
		approval.ApprovedByType = &value
	}
	approval.ApprovedBy = uuidPtr(row.ApprovedBy)
	return approval
}

type approvalAudit struct {
	ID         uuid.UUID       `json:"id"`
	EntityType string          `json:"entity_type"`
	EntityID   uuid.UUID       `json:"entity_id"`
	Status     string          `json:"status"`
	Note       string          `json:"note,omitempty"`
	Payload    json.RawMessage `json:"payload"`
}

func approvalAuditPayload(approval domain.Approval) approvalAudit {
	return approvalAudit{
		ID:         approval.ID,
		EntityType: string(approval.EntityType),
		EntityID:   approval.EntityID,
		Status:     string(approval.Status),
		Note:       approval.Note,
		Payload:    approval.Payload,
	}
}
