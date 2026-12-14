package matching

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository"
)

var (
	ErrNoActiveRules    = errors.New("matching: no active rules")
	ErrRunInputTooLarge = errors.New("matching: run input exceeds limit")
)

const (
	maxRunRangeDays = 366
	maxRunRecords   = 5000
)

type RunStore interface {
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	ListActiveMatchingRules(ctx context.Context, params repository.ListMatchingRulesParams) ([]domain.MatchingRule, error)
	CreateReconciliationRun(ctx context.Context, params repository.CreateReconciliationRunParams) (domain.ReconciliationRun, error)
	GetReconciliationRun(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ReconciliationRun, error)
	ListReconciliationRuns(ctx context.Context, params repository.ListReconciliationRunsParams) ([]domain.ReconciliationRun, error)
	MarkReconciliationRunRunning(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ReconciliationRun, bool, error)
	CompleteReconciliationRun(ctx context.Context, tenant repository.Tenant, id uuid.UUID, exceptionCount int, audit repository.AuditInfo) (domain.ReconciliationRun, error)
	FailReconciliationRun(ctx context.Context, tenant repository.Tenant, id uuid.UUID, message string, audit repository.AuditInfo) (domain.ReconciliationRun, error)
	ListRunRules(ctx context.Context, tenant repository.Tenant, runID uuid.UUID) ([]domain.MatchingRule, error)
	ListExpectedPaymentsForMatching(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, from, to time.Time) ([]repository.MatchingExpectedPayment, error)
	ListProviderTransactionsForMatching(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, from, to time.Time) ([]repository.MatchingTransaction, error)
	CreateMatchGroupWithAllocations(ctx context.Context, params repository.CreateMatchGroupWithAllocationsParams) (repository.CreateMatchGroupResult, error)
	CreateCandidate(ctx context.Context, params repository.CreateCandidateParams) (domain.CandidateMatch, error)
	ExpireOpenCandidateByPair(ctx context.Context, tenant repository.Tenant, expectedPaymentID, providerTransactionID uuid.UUID) error
	GetRunSummary(ctx context.Context, tenant repository.Tenant, runID uuid.UUID) (domain.RunSummary, error)
}

type RunService struct {
	store RunStore
}

func NewRunService(store RunStore) *RunService {
	return &RunService{store: store}
}

type CreateRunInput struct {
	ProviderAccountID uuid.UUID
	PeriodID          *uuid.UUID
	Layer             domain.RuleLayer
	From              time.Time
	To                time.Time
}

func (s *RunService) CreateRun(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateRunInput) (domain.ReconciliationRun, error) {
	fields := make([]FieldError, 0, 3)
	if input.ProviderAccountID == uuid.Nil {
		fields = append(fields, FieldError{Field: "provider_account_id", Message: "is required"})
	}
	layer := input.Layer
	if layer == "" {
		layer = domain.RuleLayerPayment
	}
	if layer != domain.RuleLayerPayment {
		fields = append(fields, FieldError{Field: "layer", Message: "only payment is supported in this sprint"})
	}
	from := dateOnly(input.From)
	to := dateOnly(input.To)
	if from.IsZero() {
		fields = append(fields, FieldError{Field: "from", Message: "is required"})
	}
	if to.IsZero() {
		fields = append(fields, FieldError{Field: "to", Message: "is required"})
	}
	if !from.IsZero() && !to.IsZero() {
		if to.Before(from) {
			fields = append(fields, FieldError{Field: "to", Message: "must be on or after from"})
		} else if to.Sub(from) > maxRunRangeDays*24*time.Hour {
			fields = append(fields, FieldError{Field: "to", Message: "range must not exceed 366 days"})
		}
	}
	if len(fields) > 0 {
		return domain.ReconciliationRun{}, &ValidationError{Fields: fields}
	}

	account, err := s.store.GetProviderAccount(ctx, tenant, input.ProviderAccountID)
	if err != nil {
		return domain.ReconciliationRun{}, err
	}
	if account.Status != domain.ProviderAccountStatusActive {
		return domain.ReconciliationRun{}, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "must be active"}}}
	}

	rules, err := s.store.ListActiveMatchingRules(ctx, repository.ListMatchingRulesParams{
		Tenant: tenant,
		Layer:  string(domain.RuleLayerPayment),
	})
	if err != nil {
		return domain.ReconciliationRun{}, err
	}
	if len(rules) == 0 {
		return domain.ReconciliationRun{}, ErrNoActiveRules
	}
	hash, err := RuleSetHash(rules)
	if err != nil {
		return domain.ReconciliationRun{}, err
	}

	var triggeredBy *uuid.UUID
	if audit.ActorType == domain.AuditActorUser {
		triggeredBy = audit.ActorID
	}
	return s.store.CreateReconciliationRun(ctx, repository.CreateReconciliationRunParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		PeriodID:          input.PeriodID,
		Layer:             layer,
		RangeFrom:         from,
		RangeTo:           to,
		RuleSetHash:       hash,
		TriggeredBy:       triggeredBy,
		Rules:             rules,
		Audit: repository.AuditInfo{
			ActorType: audit.ActorType,
			ActorID:   audit.ActorID,
			RequestID: audit.RequestID,
		},
	})
}

func (s *RunService) List(ctx context.Context, tenant repository.Tenant, providerAccountID *uuid.UUID, status string, limit int) ([]domain.ReconciliationRun, error) {
	return s.store.ListReconciliationRuns(ctx, repository.ListReconciliationRunsParams{
		Tenant:            tenant,
		ProviderAccountID: providerAccountID,
		Status:            status,
		Limit:             limit,
	})
}

func (s *RunService) Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ReconciliationRun, error) {
	return s.store.GetReconciliationRun(ctx, tenant, id)
}

func (s *RunService) Summary(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.RunSummary, error) {
	return s.store.GetRunSummary(ctx, tenant, id)
}

// ProcessRun mengeksekusi satu reconciliation run. Pesan queue yang terkirim
// ulang tidak mengeksekusi run dua kali karena transisi queued -> running
// bersifat kondisional.
func (s *RunService) ProcessRun(ctx context.Context, tenant repository.Tenant, runID uuid.UUID) error {
	run, started, err := s.store.MarkReconciliationRunRunning(ctx, tenant, runID)
	if err != nil {
		return err
	}
	if !started {
		return nil
	}
	audit := repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "worker"}
	if err := s.executeRun(ctx, tenant, run, audit); err != nil {
		if _, failErr := s.store.FailReconciliationRun(ctx, tenant, runID, err.Error(), audit); failErr != nil {
			return fmt.Errorf("fail run %s: %w (original: %v)", runID, failErr, err)
		}
		return nil
	}
	return nil
}

func (s *RunService) executeRun(ctx context.Context, tenant repository.Tenant, run domain.ReconciliationRun, audit repository.AuditInfo) error {
	rules, err := s.store.ListRunRules(ctx, tenant, run.ID)
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		return ErrNoActiveRules
	}

	expected, err := s.store.ListExpectedPaymentsForMatching(ctx, tenant, run.ProviderAccountID, run.RangeFrom, run.RangeTo)
	if err != nil {
		return err
	}
	if len(expected) > maxRunRecords {
		return ErrRunInputTooLarge
	}
	transactions, err := s.store.ListProviderTransactionsForMatching(ctx, tenant, run.ProviderAccountID, run.RangeFrom, run.RangeTo)
	if err != nil {
		return err
	}
	if len(transactions) > maxRunRecords {
		return ErrRunInputTooLarge
	}

	expectedInputs := make([]MatchExpectedInput, 0, len(expected))
	for _, item := range expected {
		expectedInputs = append(expectedInputs, MatchExpectedInput{
			ID:                  item.Payment.ID,
			ProviderAccountID:   item.Payment.ProviderAccountID,
			MerchantOrderRef:    item.Payment.MerchantOrderRef,
			MerchantInvoiceRef:  item.Payment.MerchantInvoiceRef,
			MerchantExpectedRef: item.Payment.MerchantExpectedRef,
			AmountMinor:         item.Payment.ExpectedAmountMinor,
			AllocatedMinor:      item.AllocatedMinor,
			Currency:            item.Payment.Currency,
			DueAt:               item.Payment.DueAt,
		})
	}
	transactionInputs := make([]MatchTransactionInput, 0, len(transactions))
	for _, item := range transactions {
		transactionInputs = append(transactionInputs, MatchTransactionInput{
			ID:                          item.Transaction.ID,
			ProviderTransactionID:       item.Transaction.ProviderTransactionID,
			ParentProviderTransactionID: item.Transaction.ParentProviderTransactionID,
			AttemptRef:                  item.AttemptRef,
			ProviderIntentRef:           item.ProviderIntentRef,
			AmountMinor:                 item.Transaction.AmountMinor,
			AllocatedMinor:              item.AllocatedMinor,
			Currency:                    item.Transaction.Currency,
			OccurredAt:                  item.Transaction.OccurredAt,
		})
	}

	plans, err := Plan(rules, expectedInputs, transactionInputs)
	if err != nil {
		return err
	}

	expectedRemaining := make(map[uuid.UUID]int64, len(expectedInputs))
	for _, input := range expectedInputs {
		expectedRemaining[input.ID] = input.RemainingMinor()
	}
	transactionRemaining := make(map[uuid.UUID]int64, len(transactionInputs))
	for _, input := range transactionInputs {
		transactionRemaining[input.ID] = input.RemainingMinor()
	}

	exceptionCount := 0
	for _, plan := range plans {
		allocations := make([]repository.MatchAllocation, 0, len(plan.Allocations))
		for _, allocation := range plan.Allocations {
			allocations = append(allocations, repository.MatchAllocation{
				ProviderTransactionID: allocation.ProviderTransactionID,
				AmountMinor:           allocation.AmountMinor,
				Evidence:              allocation.Evidence,
			})
		}
		_, err := s.store.CreateMatchGroupWithAllocations(ctx, repository.CreateMatchGroupWithAllocationsParams{
			Tenant:            tenant,
			RunID:             run.ID,
			Layer:             domain.RuleLayerPayment,
			RuleID:            plan.RuleID,
			RuleVersion:       plan.RuleVersion,
			Evidence:          plan.Evidence,
			ExpectedPaymentID: plan.ExpectedPaymentID,
			Allocations:       allocations,
			Audit:             audit,
		})
		if errors.Is(err, repository.ErrOverAllocation) {
			continue
		}
		if err != nil {
			return fmt.Errorf("create match group: %w", err)
		}
		for _, allocation := range plan.Allocations {
			expectedRemaining[plan.ExpectedPaymentID] -= allocation.AmountMinor
			transactionRemaining[allocation.ProviderTransactionID] -= allocation.AmountMinor
			if err := s.store.ExpireOpenCandidateByPair(ctx, tenant, plan.ExpectedPaymentID, allocation.ProviderTransactionID); err != nil {
				return fmt.Errorf("expire candidate: %w", err)
			}
		}
	}

	candidatePlans, err := PlanCandidates(rules, expectedInputs, transactionInputs, expectedRemaining, transactionRemaining)
	if err != nil {
		return err
	}
	for _, candidate := range candidatePlans {
		if _, err := s.store.CreateCandidate(ctx, repository.CreateCandidateParams{
			Tenant:          tenant,
			RunID:           run.ID,
			Layer:           domain.RuleLayerPayment,
			LeftEntityType:  domain.CandidateEntityExpectedPayment,
			LeftEntityID:    candidate.ExpectedPaymentID,
			RightEntityType: domain.CandidateEntityProviderTransaction,
			RightEntityID:   candidate.ProviderTransactionID,
			Score:           candidate.Score,
			Evidence:        candidate.Evidence,
			RuleID:          &candidate.RuleID,
			RuleVersion:     &candidate.RuleVersion,
		}); err != nil {
			return fmt.Errorf("create candidate: %w", err)
		}
	}

	if _, err := s.store.CompleteReconciliationRun(ctx, tenant, run.ID, exceptionCount, audit); err != nil {
		return err
	}
	return nil
}

func dateOnly(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}
