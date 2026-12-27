package approval

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

type Store interface {
	GetApproval(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Approval, error)
	ListApprovals(ctx context.Context, params repository.ListApprovalsParams) ([]domain.Approval, error)
	DecideManualMatchApproval(ctx context.Context, params repository.DecideManualMatchApprovalParams) (repository.DecideManualMatchApprovalResult, error)
	DecideExceptionApproval(ctx context.Context, params repository.DecideExceptionApprovalParams) (repository.DecideExceptionApprovalResult, error)
	DecidePeriodReopenApproval(ctx context.Context, params repository.DecidePeriodReopenApprovalParams) (repository.DecidePeriodReopenApprovalResult, error)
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
	return "approval: validation failed"
}

type Filter struct {
	EntityType string
	Status     string
	Limit      int
}

type DecisionInput struct {
	ApprovalID uuid.UUID
	Approve    bool
	Note       string
}

type DecisionResult struct {
	Approval   domain.Approval
	Allocation *domain.Allocation
	Exception  *domain.ExceptionCase
	Period     *domain.Period
}

func (s *Service) List(ctx context.Context, tenant repository.Tenant, filter Filter) ([]domain.Approval, error) {
	limit := filter.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	fields := make([]FieldError, 0, 3)
	if limit < 1 || limit > maxLimit {
		fields = append(fields, FieldError{Field: "limit", Message: "must be between 1 and 200"})
	}
	var entityType *domain.ApprovalEntityType
	if raw := strings.TrimSpace(filter.EntityType); raw != "" {
		value := domain.ApprovalEntityType(strings.ToLower(raw))
		switch value {
		case domain.ApprovalEntityException, domain.ApprovalEntityManualMatch, domain.ApprovalEntityPeriodReopen:
			entityType = &value
		default:
			fields = append(fields, FieldError{Field: "entity_type", Message: "must be exception, manual_match, or period_reopen"})
		}
	}
	var status *domain.ApprovalStatus
	if raw := strings.TrimSpace(filter.Status); raw != "" {
		value := domain.ApprovalStatus(strings.ToLower(raw))
		switch value {
		case domain.ApprovalStatusPending, domain.ApprovalStatusApproved, domain.ApprovalStatusRejected:
			status = &value
		default:
			fields = append(fields, FieldError{Field: "status", Message: "must be pending, approved, or rejected"})
		}
	}
	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}
	return s.store.ListApprovals(ctx, repository.ListApprovalsParams{
		Tenant:     tenant,
		EntityType: entityType,
		Status:     status,
		Limit:      limit,
	})
}

func (s *Service) Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Approval, error) {
	return s.store.GetApproval(ctx, tenant, id)
}

func (s *Service) Decide(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input DecisionInput) (DecisionResult, error) {
	fields := make([]FieldError, 0, 2)
	if input.ApprovalID == uuid.Nil {
		fields = append(fields, FieldError{Field: "id", Message: "is required"})
	}
	note := strings.TrimSpace(input.Note)
	if len(note) > 1000 {
		fields = append(fields, FieldError{Field: "note", Message: "must be at most 1000 characters"})
	}
	if len(fields) > 0 {
		return DecisionResult{}, &ValidationError{Fields: fields}
	}
	current, err := s.store.GetApproval(ctx, tenant, input.ApprovalID)
	if err != nil {
		return DecisionResult{}, err
	}
	switch current.EntityType {
	case domain.ApprovalEntityManualMatch:
		result, err := s.store.DecideManualMatchApproval(ctx, repository.DecideManualMatchApprovalParams{
			Tenant:     tenant,
			ApprovalID: input.ApprovalID,
			Approve:    input.Approve,
			Note:       note,
			Audit:      audit,
		})
		if err != nil {
			return DecisionResult{}, err
		}
		allocation := result.Allocation
		return DecisionResult{Approval: result.Approval, Allocation: &allocation}, nil
	case domain.ApprovalEntityException:
		result, err := s.store.DecideExceptionApproval(ctx, repository.DecideExceptionApprovalParams{
			Tenant:     tenant,
			ApprovalID: input.ApprovalID,
			Approve:    input.Approve,
			Note:       note,
			Audit:      audit,
		})
		if err != nil {
			return DecisionResult{}, err
		}
		exception := result.Exception
		return DecisionResult{Approval: result.Approval, Exception: &exception}, nil
	case domain.ApprovalEntityPeriodReopen:
		result, err := s.store.DecidePeriodReopenApproval(ctx, repository.DecidePeriodReopenApprovalParams{
			Tenant:     tenant,
			ApprovalID: input.ApprovalID,
			Approve:    input.Approve,
			Note:       note,
			Audit:      audit,
		})
		if err != nil {
			return DecisionResult{}, err
		}
		period := result.Period
		return DecisionResult{Approval: result.Approval, Period: &period}, nil
	default:
		return DecisionResult{}, fmt.Errorf("%w: unsupported approval entity type %q", repository.ErrInvalidReference, current.EntityType)
	}
}
