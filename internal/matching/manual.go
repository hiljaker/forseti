package matching

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ManualStore interface {
	GetExpectedPayment(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ExpectedPayment, error)
	GetProviderTransaction(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ProviderTransaction, error)
	CreateAllocationWithConstraints(ctx context.Context, params repository.CreateAllocationWithConstraintsParams) (repository.CreateAllocationResult, error)
	GetApproval(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Approval, error)
	DecideManualMatchApproval(ctx context.Context, params repository.DecideManualMatchApprovalParams) (repository.DecideManualMatchApprovalResult, error)
}

type ManualService struct {
	store                  ManualStore
	approvalThresholdMinor int64
}

func NewManualService(store ManualStore, approvalThresholdMinor int64) *ManualService {
	if approvalThresholdMinor < 0 {
		approvalThresholdMinor = 0
	}
	return &ManualService{store: store, approvalThresholdMinor: approvalThresholdMinor}
}

type CreateManualMatchInput struct {
	ExpectedPaymentID     uuid.UUID
	ProviderTransactionID uuid.UUID
	AmountMinor           int64
	Reason                string
	CandidateID           *uuid.UUID
}

func (s *ManualService) CreateManualMatch(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateManualMatchInput) (repository.CreateAllocationResult, error) {
	fields := make([]FieldError, 0, 3)
	if input.ExpectedPaymentID == uuid.Nil {
		fields = append(fields, FieldError{Field: "expected_payment_id", Message: "is required"})
	}
	if input.ProviderTransactionID == uuid.Nil {
		fields = append(fields, FieldError{Field: "provider_transaction_id", Message: "is required"})
	}
	if input.AmountMinor <= 0 {
		fields = append(fields, FieldError{Field: "amount_minor", Message: "must be greater than 0"})
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		fields = append(fields, FieldError{Field: "reason", Message: "is required"})
	} else if len(reason) > 1000 {
		fields = append(fields, FieldError{Field: "reason", Message: "must not exceed 1000 characters"})
	}
	if len(fields) > 0 {
		return repository.CreateAllocationResult{}, &ValidationError{Fields: fields}
	}

	expected, err := s.store.GetExpectedPayment(ctx, tenant, input.ExpectedPaymentID)
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	transaction, err := s.store.GetProviderTransaction(ctx, tenant, input.ProviderTransactionID)
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	if expected.Status == domain.ExpectedPaymentStatusVoid {
		return repository.CreateAllocationResult{}, &ValidationError{Fields: []FieldError{{Field: "expected_payment_id", Message: "must not be void"}}}
	}
	if expected.ProviderAccountID != transaction.ProviderAccountID {
		return repository.CreateAllocationResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_transaction_id", Message: "must belong to the same provider account"}}}
	}
	if expected.Currency != transaction.Currency {
		return repository.CreateAllocationResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_transaction_id", Message: "currency must match expected payment"}}}
	}

	evidencePayload := map[string]any{
		"source": "manual",
		"reason": reason,
	}
	if input.CandidateID != nil {
		evidencePayload["candidate_id"] = *input.CandidateID
	}
	evidence, err := json.Marshal(evidencePayload)
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	status := domain.AllocationStatusActive
	if input.AmountMinor > s.approvalThresholdMinor {
		status = domain.AllocationStatusPendingApproval
	}

	var approval *repository.CreateAllocationApprovalParams
	if status == domain.AllocationStatusPendingApproval {
		payload, err := json.Marshal(map[string]any{
			"expected_payment_id":     expected.ID,
			"provider_transaction_id": transaction.ID,
			"amount_minor":            input.AmountMinor,
			"reason":                  reason,
			"evidence":                json.RawMessage(evidence),
			"candidate_id":            input.CandidateID,
		})
		if err != nil {
			return repository.CreateAllocationResult{}, err
		}
		approval = &repository.CreateAllocationApprovalParams{
			RequestedByType: domain.AuditActorUser,
			RequestedBy:     audit.ActorID,
			Payload:         payload,
			Note:            reason,
		}
	}

	return s.store.CreateAllocationWithConstraints(ctx, repository.CreateAllocationWithConstraintsParams{
		Tenant:                tenant,
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           input.AmountMinor,
		Evidence:              evidence,
		ActorType:             domain.ActorTypeUser,
		ActorID:               audit.ActorID,
		Status:                status,
		CandidateID:           input.CandidateID,
		Approval:              approval,
		Audit: repository.AuditInfo{
			ActorType: audit.ActorType,
			ActorID:   audit.ActorID,
			RequestID: audit.RequestID,
		},
	})
}

type DecideApprovalInput struct {
	ApprovalID uuid.UUID
	Approve    bool
	Note       string
}

func (s *ManualService) DecideApproval(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input DecideApprovalInput) (repository.DecideManualMatchApprovalResult, error) {
	fields := make([]FieldError, 0, 2)
	if input.ApprovalID == uuid.Nil {
		fields = append(fields, FieldError{Field: "id", Message: "is required"})
	}
	note := strings.TrimSpace(input.Note)
	if len(note) > 1000 {
		fields = append(fields, FieldError{Field: "note", Message: "must not exceed 1000 characters"})
	}
	if len(fields) > 0 {
		return repository.DecideManualMatchApprovalResult{}, &ValidationError{Fields: fields}
	}
	return s.store.DecideManualMatchApproval(ctx, repository.DecideManualMatchApprovalParams{
		Tenant:     tenant,
		ApprovalID: input.ApprovalID,
		Approve:    input.Approve,
		Note:       note,
		Audit: repository.AuditInfo{
			ActorType: audit.ActorType,
			ActorID:   audit.ActorID,
			RequestID: audit.RequestID,
		},
	})
}

func (s *ManualService) GetApproval(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Approval, error) {
	return s.store.GetApproval(ctx, tenant, id)
}
