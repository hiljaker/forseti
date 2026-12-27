package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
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

type ListApprovalsParams struct {
	Tenant     Tenant
	EntityType *domain.ApprovalEntityType
	Status     *domain.ApprovalStatus
	Limit      int
}

func (r *Repository) ListApprovals(ctx context.Context, params ListApprovalsParams) ([]domain.Approval, error) {
	limit := params.Limit
	if limit < 1 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var entityType, status *string
	if params.EntityType != nil {
		value := string(*params.EntityType)
		entityType = &value
	}
	if params.Status != nil {
		value := string(*params.Status)
		status = &value
	}
	rows, err := r.queries.ListApprovals(ctx, sqlcgen.ListApprovalsParams{
		OrganizationID: params.Tenant.OrganizationID(),
		Limit:          int32FromInt(limit),
		EntityType:     nullableTextPtr(entityType),
		Status:         nullableTextPtr(status),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.Approval, 0, len(rows))
	for _, row := range rows {
		items = append(items, approvalFromRow(row))
	}
	return items, nil
}

type DecideExceptionApprovalParams struct {
	Tenant     Tenant
	ApprovalID uuid.UUID
	Approve    bool
	Note       string
	Audit      AuditInfo
}

type DecideExceptionApprovalResult struct {
	Approval  domain.Approval
	Exception domain.ExceptionCase
}

// DecideExceptionApproval memutuskan approval resolution atau reopen exception.
// Approve resolution menerapkan resolution dan menutup exception; reject
// mengembalikan status sebelum request. Approve reopen memulihkan exception ke
// status reopened dengan history lama tetap di action/audit.
func (r *Repository) DecideExceptionApproval(ctx context.Context, params DecideExceptionApprovalParams) (DecideExceptionApprovalResult, error) {
	var result DecideExceptionApprovalResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		approvalRow, err := queries.LockApproval(ctx, sqlcgen.LockApprovalParams{
			ID:             params.ApprovalID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		if approvalRow.Status != string(domain.ApprovalStatusPending) ||
			domain.ApprovalEntityType(approvalRow.EntityType) != domain.ApprovalEntityException {
			return ErrApprovalDecided
		}
		approval := approvalFromRow(approvalRow)
		var payload exceptionResolutionApprovalPayload
		if len(approval.Payload) > 0 {
			if err := json.Unmarshal(approval.Payload, &payload); err != nil {
				return fmt.Errorf("%w: invalid exception approval payload", ErrInvalidReference)
			}
		}
		exceptionRow, err := queries.LockExceptionCase(ctx, sqlcgen.LockExceptionCaseParams{
			ID:             approval.EntityID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := exceptionCaseFromRow(exceptionRow)
		before, err := json.Marshal(exceptionAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal exception approval before: %w", err)
		}
		reason := strings.TrimSpace(params.Note)
		if reason == "" {
			reason = strings.TrimSpace(payload.Note)
		}
		if reason == "" {
			reason = strings.TrimSpace(payload.Reason)
		}
		approvalStatus := domain.ApprovalStatusRejected
		if params.Approve {
			approvalStatus = domain.ApprovalStatusApproved
		}
		var updated domain.ExceptionCase
		actionName := ""
		auditAction := ""
		if payload.Action == "reopen" {
			if current.Status != domain.ExceptionStatusResolved && current.Status != domain.ExceptionStatusClosed {
				return ErrApprovalDecided
			}
			if payload.PreviousStatus != "" && string(current.Status) != payload.PreviousStatus {
				return ErrApprovalDecided
			}
			if params.Approve {
				reopenedRow, err := queries.ReopenExceptionCase(ctx, sqlcgen.ReopenExceptionCaseParams{
					ID:             current.ID,
					OrganizationID: params.Tenant.OrganizationID(),
					Status:         string(domain.ExceptionStatusReopened),
				})
				if err != nil {
					return mapError(err)
				}
				updated = exceptionCaseFromRow(reopenedRow)
				actionName = "reopen"
				auditAction = auditActionExceptionReopen
			} else {
				updated = current
				actionName = "reopen_rejected"
				auditAction = auditActionExceptionReopenRejected
			}
		} else {
			if current.Status != domain.ExceptionStatusPendingApproval {
				return ErrApprovalDecided
			}
			if params.Approve {
				resolution, ok := domain.ParseExceptionResolutionType(payload.ResolutionType)
				if !ok || !domain.ExceptionResolutionCloses(resolution) {
					return fmt.Errorf("%w: invalid resolution type in approval", ErrInvalidReference)
				}
				reasonCode := strings.ToUpper(strings.TrimSpace(payload.ReasonCode))
				if _, ok := domain.LookupExceptionReason(reasonCode); !ok {
					return fmt.Errorf("%w: invalid reason code in approval", ErrInvalidReference)
				}
				evidence := payload.Evidence
				var evidenceObject map[string]json.RawMessage
				if len(evidence) == 0 || json.Unmarshal(evidence, &evidenceObject) != nil || len(evidenceObject) == 0 {
					return fmt.Errorf("%w: resolution evidence is required", ErrInvalidReference)
				}
				now := time.Now().UTC()
				resolvedRow, err := queries.ResolveExceptionCase(ctx, sqlcgen.ResolveExceptionCaseParams{
					ID:                   current.ID,
					OrganizationID:       params.Tenant.OrganizationID(),
					Status:               string(domain.ExceptionStatusClosed),
					ResolvedAt:           timestamptz(now),
					ClosedAt:             timestamptz(now),
					ResolutionType:       nullableText(string(resolution)),
					ResolutionNote:       nullableText(strings.TrimSpace(payload.Note)),
					ResolutionReasonCode: nullableText(reasonCode),
					ResolutionEvidence:   evidence,
				})
				if err != nil {
					return mapError(err)
				}
				updated = exceptionCaseFromRow(resolvedRow)
				actionName = "resolve"
				auditAction = auditActionExceptionResolve
			} else {
				restore := domain.ExceptionStatus(payload.PreviousStatus)
				if !exceptionRestoreStatusValid(restore) {
					restore = domain.ExceptionStatusOpen
					if current.AssigneeID != nil {
						restore = domain.ExceptionStatusAssigned
					}
				}
				restoredRow, err := queries.UpdateExceptionCaseStatus(ctx, sqlcgen.UpdateExceptionCaseStatusParams{
					ID:             current.ID,
					OrganizationID: params.Tenant.OrganizationID(),
					Status:         string(restore),
				})
				if err != nil {
					return mapError(err)
				}
				updated = exceptionCaseFromRow(restoredRow)
				actionName = "reject_approval"
				auditAction = auditActionExceptionApprovalRejected
			}
		}

		after, err := json.Marshal(exceptionAuditPayload(updated))
		if err != nil {
			return fmt.Errorf("marshal exception approval after: %w", err)
		}
		if _, err := insertExceptionAction(ctx, queries, params.Tenant, updated.ID, actionName, reason, before, after, params.Audit); err != nil {
			return err
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditAction,
			EntityType: auditEntityException,
			EntityID:   updated.ID,
			Before:     before,
			After:      after,
			Reason:     reason,
		}); err != nil {
			return err
		}

		approvedByType := string(params.Audit.ActorType)
		approvalRow, err = queries.DecideApproval(ctx, sqlcgen.DecideApprovalParams{
			ID:             approval.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			Status:         string(approvalStatus),
			ApprovedByType: nullableText(approvedByType),
			ApprovedBy:     nullableUUID(params.Audit.ActorID),
			Note:           nullableText(params.Note),
		})
		if err != nil {
			return mapError(err)
		}
		approval = approvalFromRow(approvalRow)
		approvalAfter, err := json.Marshal(approvalAuditPayload(approval))
		if err != nil {
			return fmt.Errorf("marshal approval audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionApprovalDecide,
			EntityType: auditEntityApproval,
			EntityID:   approval.ID,
			After:      approvalAfter,
			Reason:     params.Note,
		}); err != nil {
			return err
		}
		result = DecideExceptionApprovalResult{Approval: approval, Exception: updated}
		return nil
	})
	if err != nil {
		return DecideExceptionApprovalResult{}, err
	}
	return result, nil
}

func exceptionRestoreStatusValid(status domain.ExceptionStatus) bool {
	switch status {
	case domain.ExceptionStatusOpen,
		domain.ExceptionStatusAssigned,
		domain.ExceptionStatusInReview,
		domain.ExceptionStatusReopened:
		return true
	default:
		return false
	}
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
