// Package matching menangani allocation dan invariant finansialnya.
package matching

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type Store interface {
	CreateAllocationWithConstraints(ctx context.Context, params repository.CreateAllocationWithConstraintsParams) (repository.CreateAllocationResult, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "matching: validation failed"
}

type AuditInfo struct {
	ActorType domain.AuditActorType
	ActorID   *uuid.UUID
	RequestID string
}

type CreateAllocationInput struct {
	ExpectedPaymentID     uuid.UUID
	ProviderTransactionID uuid.UUID
	AmountMinor           int64
	RuleID                *uuid.UUID
	RuleVersion           *int
	Evidence              json.RawMessage
	ActorType             domain.ActorType
	ActorID               *uuid.UUID
	Status                domain.AllocationStatus
}

func (s *Service) CreateAllocation(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateAllocationInput) (repository.CreateAllocationResult, error) {
	fields := make([]FieldError, 0, 3)
	if input.AmountMinor <= 0 {
		fields = append(fields, FieldError{Field: "amount_minor", Message: "must be greater than 0"})
	}
	if input.ActorType != domain.ActorTypeUser && input.ActorType != domain.ActorTypeSystem {
		fields = append(fields, FieldError{Field: "actor_type", Message: "must be user or system"})
	}
	if (input.RuleID == nil) != (input.RuleVersion == nil) {
		fields = append(fields, FieldError{Field: "rule", Message: "rule_id and rule_version must be set together"})
	}
	if len(input.Evidence) > 0 && !json.Valid(input.Evidence) {
		fields = append(fields, FieldError{Field: "evidence", Message: "must be valid JSON"})
	}
	if len(fields) > 0 {
		return repository.CreateAllocationResult{}, &ValidationError{Fields: fields}
	}

	return s.store.CreateAllocationWithConstraints(ctx, repository.CreateAllocationWithConstraintsParams{
		Tenant:                tenant,
		ExpectedPaymentID:     input.ExpectedPaymentID,
		ProviderTransactionID: input.ProviderTransactionID,
		AmountMinor:           input.AmountMinor,
		RuleID:                input.RuleID,
		RuleVersion:           input.RuleVersion,
		Evidence:              input.Evidence,
		ActorType:             input.ActorType,
		ActorID:               input.ActorID,
		Status:                input.Status,
		Audit: repository.AuditInfo{
			ActorType: audit.ActorType,
			ActorID:   audit.ActorID,
			RequestID: audit.RequestID,
		},
	})
}
