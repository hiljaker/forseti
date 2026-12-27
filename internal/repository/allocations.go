package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

var ErrOverAllocation = errors.New("repository: allocation exceeds transaction amount")

type OverpaymentError struct {
	Exception domain.ExceptionCase
}

func (e *OverpaymentError) Error() string {
	return "repository: allocation exceeds expected payment amount"
}

type CreateAllocationApprovalParams struct {
	RequestedByType domain.AuditActorType
	RequestedBy     *uuid.UUID
	Payload         json.RawMessage
	Note            string
}

type CreateAllocationWithConstraintsParams struct {
	Tenant                Tenant
	ExpectedPaymentID     uuid.UUID
	ProviderTransactionID uuid.UUID
	AmountMinor           int64
	RuleID                *uuid.UUID
	RuleVersion           *int
	Evidence              json.RawMessage
	ActorType             domain.ActorType
	ActorID               *uuid.UUID
	Status                domain.AllocationStatus
	CandidateID           *uuid.UUID
	Approval              *CreateAllocationApprovalParams
	Audit                 AuditInfo
}

type CreateAllocationResult struct {
	Allocation      domain.Allocation
	ExpectedPayment domain.ExpectedPayment
	Transaction     domain.ProviderTransaction
	Exception       *domain.ExceptionCase
	Approval        *domain.Approval
	Candidate       *domain.CandidateMatch
}

func (r *Repository) CreateAllocationWithConstraints(ctx context.Context, params CreateAllocationWithConstraintsParams) (CreateAllocationResult, error) {
	allocationID, err := newID()
	if err != nil {
		return CreateAllocationResult{}, err
	}
	status := params.Status
	if status == "" {
		status = domain.AllocationStatusActive
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}

	var result CreateAllocationResult
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		expectedRow, err := queries.LockExpectedPayment(ctx, sqlcgen.LockExpectedPaymentParams{
			ID:             params.ExpectedPaymentID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		expected := expectedPaymentFromRow(expectedRow)

		transactionRow, err := queries.LockProviderTransaction(ctx, sqlcgen.LockProviderTransactionParams{
			ID:             params.ProviderTransactionID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		transaction := providerTransactionFromRow(transactionRow)

		if params.CandidateID != nil {
			candidateRow, err := queries.LockCandidate(ctx, sqlcgen.LockCandidateParams{
				ID:             *params.CandidateID,
				OrganizationID: params.Tenant.OrganizationID(),
			})
			if err != nil {
				return mapError(err)
			}
			candidate := candidateFromRow(candidateRow)
			if candidate.Status != domain.CandidateStatusOpen ||
				candidate.LeftEntityType != domain.CandidateEntityExpectedPayment ||
				candidate.LeftEntityID != expected.ID ||
				candidate.RightEntityType != domain.CandidateEntityProviderTransaction ||
				candidate.RightEntityID != transaction.ID {
				return ErrCandidateNotOpen
			}
		}

		expectedTotal, err := queries.SumAllocationsForExpectedPayment(ctx, sqlcgen.SumAllocationsForExpectedPaymentParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ExpectedPaymentID: params.ExpectedPaymentID,
		})
		if err != nil {
			return mapError(err)
		}
		transactionTotal, err := queries.SumAllocationsForTransaction(ctx, sqlcgen.SumAllocationsForTransactionParams{
			OrganizationID:        params.Tenant.OrganizationID(),
			ProviderTransactionID: params.ProviderTransactionID,
		})
		if err != nil {
			return mapError(err)
		}

		if transactionTotal+params.AmountMinor > transaction.AmountMinor {
			return ErrOverAllocation
		}
		if expectedTotal+params.AmountMinor > expected.ExpectedAmountMinor {
			overpayment := expectedTotal + params.AmountMinor - expected.ExpectedAmountMinor
			exception, err := r.createOverpaymentException(ctx, queries, params, expected, transaction, expectedTotal, overpayment)
			if err != nil {
				return err
			}
			result.Exception = &exception
			return nil
		}

		allocationRow, err := queries.CreateAllocation(ctx, sqlcgen.CreateAllocationParams{
			ID:                    allocationID,
			OrganizationID:        params.Tenant.OrganizationID(),
			ExpectedPaymentID:     params.ExpectedPaymentID,
			ProviderTransactionID: params.ProviderTransactionID,
			MatchGroupID:          pgtype.UUID{},
			AmountMinor:           params.AmountMinor,
			RuleID:                nullableUUID(params.RuleID),
			RuleVersion:           nullableInt4(params.RuleVersion),
			Evidence:              evidence,
			ActorType:             string(params.ActorType),
			ActorID:               nullableUUID(params.ActorID),
			Status:                string(status),
		})
		if err != nil {
			return mapError(err)
		}
		allocation := allocationFromRow(allocationRow)

		if status == domain.AllocationStatusActive {
			newExpectedTotal := expectedTotal + params.AmountMinor
			expectedStatus := domain.ExpectedPaymentStatusPartiallyPaid
			if newExpectedTotal >= expected.ExpectedAmountMinor {
				expectedStatus = domain.ExpectedPaymentStatusPaid
			}
			expectedReconciliation := domain.ReconciliationStatusPartiallyMatched
			if newExpectedTotal >= expected.ExpectedAmountMinor {
				expectedReconciliation = domain.ReconciliationStatusMatched
			}
			expectedRow, err = queries.UpdateExpectedPaymentAllocation(ctx, sqlcgen.UpdateExpectedPaymentAllocationParams{
				ID:                     expected.ID,
				OrganizationID:         params.Tenant.OrganizationID(),
				AmountAllocatedMinor:   newExpectedTotal,
				AmountUnallocatedMinor: expected.ExpectedAmountMinor - newExpectedTotal,
				Status:                 string(expectedStatus),
				ReconciliationStatus:   string(expectedReconciliation),
			})
			if err != nil {
				return mapError(err)
			}
			expected = expectedPaymentFromRow(expectedRow)

			newTransactionTotal := transactionTotal + params.AmountMinor
			transactionReconciliation := domain.ReconciliationStatusPartiallyMatched
			if newTransactionTotal >= transaction.AmountMinor {
				transactionReconciliation = domain.ReconciliationStatusMatched
			}
			transactionRow, err = queries.UpdateProviderTransactionReconciliation(ctx, sqlcgen.UpdateProviderTransactionReconciliationParams{
				ID:                   transaction.ID,
				OrganizationID:       params.Tenant.OrganizationID(),
				ReconciliationStatus: string(transactionReconciliation),
			})
			if err != nil {
				return mapError(err)
			}
			transaction = providerTransactionFromRow(transactionRow)
			if err := r.createPaymentCredit(ctx, queries, params.Tenant, allocation, expected, transaction); err != nil {
				return err
			}
		}

		if status == domain.AllocationStatusPendingApproval {
			if params.Approval == nil {
				return fmt.Errorf("pending allocation requires approval payload")
			}
			approvalID, err := newID()
			if err != nil {
				return err
			}
			payload := params.Approval.Payload
			if len(payload) == 0 {
				payload = json.RawMessage(`{}`)
			}
			requestedByType := params.Approval.RequestedByType
			if requestedByType == "" {
				requestedByType = params.Audit.ActorType
			}
			approvalRow, err := queries.CreateApproval(ctx, sqlcgen.CreateApprovalParams{
				ID:              approvalID,
				OrganizationID:  params.Tenant.OrganizationID(),
				EntityType:      string(domain.ApprovalEntityManualMatch),
				EntityID:        allocation.ID,
				RequestedByType: string(requestedByType),
				RequestedBy:     nullableUUID(params.Approval.RequestedBy),
				Payload:         payload,
				Status:          string(domain.ApprovalStatusPending),
				Note:            nullableText(params.Approval.Note),
			})
			if err != nil {
				return mapError(err)
			}
			approval := approvalFromRow(approvalRow)
			result.Approval = &approval
			afterApproval, err := json.Marshal(approvalAuditPayload(approval))
			if err != nil {
				return fmt.Errorf("marshal approval audit: %w", err)
			}
			if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
				Tenant:     params.Tenant,
				Audit:      params.Audit,
				Action:     auditActionApprovalCreate,
				EntityType: auditEntityApproval,
				EntityID:   approval.ID,
				After:      afterApproval,
			}); err != nil {
				return err
			}
		}

		after, err := json.Marshal(allocationAuditPayload(allocation))
		if err != nil {
			return fmt.Errorf("marshal allocation audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionAllocationCreate,
			EntityType: auditEntityAllocation,
			EntityID:   allocation.ID,
			After:      after,
		}); err != nil {
			return err
		}

		if params.CandidateID != nil {
			candidateRow, err := queries.UpdateCandidateStatus(ctx, sqlcgen.UpdateCandidateStatusParams{
				ID:                 *params.CandidateID,
				OrganizationID:     params.Tenant.OrganizationID(),
				Status:             string(domain.CandidateStatusAccepted),
				ResultAllocationID: nullableUUID(&allocation.ID),
			})
			if err != nil {
				return mapError(err)
			}
			candidate := candidateFromRow(candidateRow)
			result.Candidate = &candidate
			afterCandidate, err := json.Marshal(candidateAuditPayload(candidate))
			if err != nil {
				return fmt.Errorf("marshal candidate audit: %w", err)
			}
			if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
				Tenant:     params.Tenant,
				Audit:      params.Audit,
				Action:     auditActionCandidateAccept,
				EntityType: auditEntityCandidate,
				EntityID:   candidate.ID,
				After:      afterCandidate,
			}); err != nil {
				return err
			}
		}

		result.Allocation = allocation
		result.ExpectedPayment = expected
		result.Transaction = transaction
		return nil
	})
	if err != nil {
		return CreateAllocationResult{}, err
	}
	if result.Exception != nil {
		return result, &OverpaymentError{Exception: *result.Exception}
	}
	return result, nil
}

func (r *Repository) GetExceptionCase(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.ExceptionCase, error) {
	row, err := r.queries.GetExceptionCase(ctx, sqlcgen.GetExceptionCaseParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ExceptionCase{}, mapError(err)
	}
	return exceptionCaseFromRow(row), nil
}

func (r *Repository) createOverpaymentException(ctx context.Context, queries *sqlcgen.Queries, params CreateAllocationWithConstraintsParams, expected domain.ExpectedPayment, transaction domain.ProviderTransaction, currentAllocated, overpayment int64) (domain.ExceptionCase, error) {
	id, err := newID()
	if err != nil {
		return domain.ExceptionCase{}, err
	}
	evidence, err := json.Marshal(map[string]any{
		"current_allocated_minor": currentAllocated,
		"attempted_amount_minor":  params.AmountMinor,
		"expected_amount_minor":   expected.ExpectedAmountMinor,
		"provider_transaction_id": transaction.ID,
	})
	if err != nil {
		return domain.ExceptionCase{}, fmt.Errorf("marshal overpayment evidence: %w", err)
	}
	now := time.Now().UTC()
	dueAt := domain.ExceptionDueAt(now, domain.ExceptionSeverityHigh)
	row, err := queries.CreateExceptionCase(ctx, sqlcgen.CreateExceptionCaseParams{
		ID:             id,
		OrganizationID: params.Tenant.OrganizationID(),
		Layer:          string(domain.ExceptionLayerPayment),
		Type:           "overpayment",
		ReasonCode:     "OVERPAYMENT",
		Severity:       string(domain.ExceptionSeverityHigh),
		Status:         string(domain.ExceptionStatusOpen),
		EntityType:     "expected_payment",
		EntityID:       expected.ID,
		AmountMinor:    pgtype.Int8{Int64: overpayment, Valid: true},
		Currency:       expected.Currency,
		Evidence:       evidence,
		OpenedAt:       timestamptz(now),
		DueAt:          timestamptz(dueAt),
	})
	if err != nil {
		return domain.ExceptionCase{}, mapError(err)
	}
	exception := exceptionCaseFromRow(row)

	after, err := json.Marshal(exceptionAuditPayload(exception))
	if err != nil {
		return domain.ExceptionCase{}, fmt.Errorf("marshal exception audit: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     params.Tenant,
		Audit:      params.Audit,
		Action:     auditActionExceptionCreate,
		EntityType: auditEntityException,
		EntityID:   exception.ID,
		After:      after,
	}); err != nil {
		return domain.ExceptionCase{}, err
	}
	return exception, nil
}

func exceptionCaseFromRow(row sqlcgen.ExceptionCase) domain.ExceptionCase {
	exception := domain.ExceptionCase{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		Layer:          domain.ExceptionLayer(row.Layer),
		Type:           row.Type,
		ReasonCode:     row.ReasonCode,
		Severity:       domain.ExceptionSeverity(row.Severity),
		Status:         domain.ExceptionStatus(row.Status),
		EntityType:     row.EntityType,
		EntityID:       row.EntityID,
		Currency:       row.Currency,
		OpenedAt:       row.OpenedAt.Time.UTC(),
		Evidence:       json.RawMessage(row.Evidence),
	}
	if row.AmountMinor.Valid {
		amount := row.AmountMinor.Int64
		exception.AmountMinor = &amount
	}
	exception.AssigneeID = uuidPtr(row.AssigneeID)
	exception.RunID = uuidPtr(row.RunID)
	exception.DueAt = timePtr(row.DueAt)
	exception.ResolvedAt = timePtr(row.ResolvedAt)
	exception.ClosedAt = timePtr(row.ClosedAt)
	exception.ResolutionType = textPtr(row.ResolutionType)
	exception.ResolutionNote = textPtr(row.ResolutionNote)
	exception.ResolutionReasonCode = textPtr(row.ResolutionReasonCode)
	exception.ResolutionEvidence = json.RawMessage(row.ResolutionEvidence)
	return exception
}

type allocationAudit struct {
	ID                    uuid.UUID       `json:"id"`
	ExpectedPaymentID     uuid.UUID       `json:"expected_payment_id"`
	ProviderTransactionID uuid.UUID       `json:"provider_transaction_id"`
	AmountMinor           int64           `json:"amount_minor"`
	RuleID                *uuid.UUID      `json:"rule_id,omitempty"`
	RuleVersion           *int            `json:"rule_version,omitempty"`
	Evidence              json.RawMessage `json:"evidence"`
	ActorType             string          `json:"actor_type"`
	ActorID               *uuid.UUID      `json:"actor_id,omitempty"`
	Status                string          `json:"status"`
}

func allocationAuditPayload(allocation domain.Allocation) allocationAudit {
	return allocationAudit{
		ID:                    allocation.ID,
		ExpectedPaymentID:     allocation.ExpectedPaymentID,
		ProviderTransactionID: allocation.ProviderTransactionID,
		AmountMinor:           allocation.AmountMinor,
		RuleID:                allocation.RuleID,
		RuleVersion:           allocation.RuleVersion,
		Evidence:              allocation.Evidence,
		ActorType:             string(allocation.ActorType),
		ActorID:               allocation.ActorID,
		Status:                string(allocation.Status),
	}
}

type exceptionAudit struct {
	ID                   uuid.UUID       `json:"id"`
	Layer                string          `json:"layer"`
	Type                 string          `json:"type"`
	ReasonCode           string          `json:"reason_code"`
	Severity             string          `json:"severity"`
	Status               string          `json:"status"`
	EntityType           string          `json:"entity_type"`
	EntityID             uuid.UUID       `json:"entity_id"`
	AmountMinor          *int64          `json:"amount_minor,omitempty"`
	Currency             string          `json:"currency"`
	AssigneeID           *uuid.UUID      `json:"assignee_id,omitempty"`
	RunID                *uuid.UUID      `json:"run_id,omitempty"`
	OpenedAt             time.Time       `json:"opened_at"`
	DueAt                *time.Time      `json:"due_at,omitempty"`
	ResolvedAt           *time.Time      `json:"resolved_at,omitempty"`
	ClosedAt             *time.Time      `json:"closed_at,omitempty"`
	ResolutionType       *string         `json:"resolution_type,omitempty"`
	ResolutionNote       *string         `json:"resolution_note,omitempty"`
	ResolutionReasonCode *string         `json:"resolution_reason_code,omitempty"`
	ResolutionEvidence   json.RawMessage `json:"resolution_evidence,omitempty"`
	Evidence             json.RawMessage `json:"evidence"`
}

func exceptionAuditPayload(exception domain.ExceptionCase) exceptionAudit {
	var resolutionEvidence json.RawMessage
	if len(exception.ResolutionEvidence) > 0 && string(exception.ResolutionEvidence) != "{}" {
		resolutionEvidence = exception.ResolutionEvidence
	}
	return exceptionAudit{
		ID:                   exception.ID,
		Layer:                string(exception.Layer),
		Type:                 exception.Type,
		ReasonCode:           exception.ReasonCode,
		Severity:             string(exception.Severity),
		Status:               string(exception.Status),
		EntityType:           exception.EntityType,
		EntityID:             exception.EntityID,
		AmountMinor:          exception.AmountMinor,
		Currency:             exception.Currency,
		AssigneeID:           exception.AssigneeID,
		RunID:                exception.RunID,
		OpenedAt:             exception.OpenedAt,
		DueAt:                exception.DueAt,
		ResolvedAt:           exception.ResolvedAt,
		ClosedAt:             exception.ClosedAt,
		ResolutionType:       exception.ResolutionType,
		ResolutionNote:       exception.ResolutionNote,
		ResolutionReasonCode: exception.ResolutionReasonCode,
		ResolutionEvidence:   resolutionEvidence,
		Evidence:             exception.Evidence,
	}
}
