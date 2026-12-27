package matching

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var ErrCandidateStale = errors.New("matching: candidate has no remaining amount")

type CandidateStore interface {
	GetCandidate(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.CandidateMatch, error)
	ListCandidates(ctx context.Context, params repository.ListCandidatesParams) ([]domain.CandidateMatch, error)
	RejectCandidate(ctx context.Context, tenant repository.Tenant, id uuid.UUID, audit repository.AuditInfo) (domain.CandidateMatch, error)
	GetExpectedPayment(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ExpectedPayment, error)
	GetProviderTransaction(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ProviderTransaction, error)
	SumAllocationsForExpectedPayment(ctx context.Context, tenant repository.Tenant, expectedPaymentID uuid.UUID) (int64, error)
	SumAllocationsForTransaction(ctx context.Context, tenant repository.Tenant, providerTransactionID uuid.UUID) (int64, error)
}

type CandidateService struct {
	store  CandidateStore
	manual *ManualService
}

func NewCandidateService(store CandidateStore, manual *ManualService) *CandidateService {
	return &CandidateService{store: store, manual: manual}
}

func (s *CandidateService) List(ctx context.Context, tenant repository.Tenant, params repository.ListCandidatesParams) ([]domain.CandidateMatch, error) {
	params.Tenant = tenant
	return s.store.ListCandidates(ctx, params)
}

func (s *CandidateService) Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.CandidateMatch, error) {
	return s.store.GetCandidate(ctx, tenant, id)
}

func (s *CandidateService) Accept(ctx context.Context, tenant repository.Tenant, audit AuditInfo, candidateID uuid.UUID) (repository.CreateAllocationResult, error) {
	candidate, err := s.store.GetCandidate(ctx, tenant, candidateID)
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	if candidate.Status != domain.CandidateStatusOpen {
		return repository.CreateAllocationResult{}, repository.ErrCandidateNotOpen
	}
	if candidate.LeftEntityType != domain.CandidateEntityExpectedPayment ||
		candidate.RightEntityType != domain.CandidateEntityProviderTransaction {
		return repository.CreateAllocationResult{}, repository.ErrCandidateNotOpen
	}

	expected, err := s.store.GetExpectedPayment(ctx, tenant, candidate.LeftEntityID)
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	transaction, err := s.store.GetProviderTransaction(ctx, tenant, candidate.RightEntityID)
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	expectedTotal, err := s.store.SumAllocationsForExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	transactionTotal, err := s.store.SumAllocationsForTransaction(ctx, tenant, transaction.ID)
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	expectedRemaining := expected.ExpectedAmountMinor - expectedTotal
	transactionRemaining := transaction.AmountMinor - transactionTotal
	amount := expectedRemaining
	if transactionRemaining < amount {
		amount = transactionRemaining
	}
	if amount <= 0 {
		return repository.CreateAllocationResult{}, ErrCandidateStale
	}

	result, err := s.manual.CreateManualMatch(ctx, tenant, audit, CreateManualMatchInput{
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           amount,
		Reason:                fmt.Sprintf("candidate %s accepted", candidate.ID),
		CandidateID:           &candidate.ID,
	})
	if err != nil {
		return repository.CreateAllocationResult{}, err
	}
	return result, nil
}

func (s *CandidateService) Reject(ctx context.Context, tenant repository.Tenant, audit AuditInfo, candidateID uuid.UUID) (domain.CandidateMatch, error) {
	return s.store.RejectCandidate(ctx, tenant, candidateID, repository.AuditInfo{
		ActorType: audit.ActorType,
		ActorID:   audit.ActorID,
		RequestID: audit.RequestID,
	})
}
