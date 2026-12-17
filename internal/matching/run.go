package matching

import (
	"context"
	"encoding/json"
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
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	GetPeriod(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Period, error)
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
	ListBankCreditsForMatching(ctx context.Context, tenant repository.Tenant, bankAccountID uuid.UUID, from, to time.Time) ([]repository.MatchingBankCredit, error)
	ListPayoutDebitsForMatching(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, from, to time.Time) ([]repository.MatchingPayoutEntry, error)
	CreateBankMatchGroup(ctx context.Context, params repository.CreateBankMatchGroupParams) (repository.CreateBankMatchGroupResult, error)
	CountBankMatchesForRun(ctx context.Context, tenant repository.Tenant, runID uuid.UUID) (int, error)
	GetRunSummary(ctx context.Context, tenant repository.Tenant, runID uuid.UUID) (domain.RunSummary, error)
	CreateExceptionIfAbsent(ctx context.Context, params repository.CreateExceptionParams) (domain.ExceptionCase, bool, error)
}

type RunService struct {
	store RunStore
}

func NewRunService(store RunStore) *RunService {
	return &RunService{store: store}
}

type CreateRunInput struct {
	ProviderAccountID uuid.UUID
	BankAccountID     *uuid.UUID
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
	if layer != domain.RuleLayerPayment && layer != domain.RuleLayerBank {
		fields = append(fields, FieldError{Field: "layer", Message: "must be payment or bank"})
	}
	if layer == domain.RuleLayerBank && input.BankAccountID == nil {
		fields = append(fields, FieldError{Field: "bank_account_id", Message: "is required for bank layer"})
	}
	if layer == domain.RuleLayerPayment && input.BankAccountID != nil {
		fields = append(fields, FieldError{Field: "bank_account_id", Message: "is only valid for bank layer"})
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
	if input.PeriodID != nil {
		period, err := s.store.GetPeriod(ctx, tenant, *input.PeriodID)
		switch {
		case errors.Is(err, repository.ErrNotFound):
			fields = append(fields, FieldError{Field: "period_id", Message: "does not exist in this organization"})
		case err != nil:
			return domain.ReconciliationRun{}, err
		default:
			if period.Status != domain.PeriodStatusOpen && period.Status != domain.PeriodStatusReopened {
				fields = append(fields, FieldError{Field: "period_id", Message: "must be open or reopened"})
			}
			if !from.IsZero() && !to.IsZero() && (!domain.PeriodContainsDate(period, from) || !domain.PeriodContainsDate(period, to)) {
				fields = append(fields, FieldError{Field: "period_id", Message: "run range must be within the period"})
			}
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
	if layer == domain.RuleLayerBank {
		bankAccount, err := s.store.GetBankAccount(ctx, tenant, *input.BankAccountID)
		if err != nil {
			return domain.ReconciliationRun{}, err
		}
		if bankAccount.Status != domain.BankAccountStatusActive {
			return domain.ReconciliationRun{}, &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "must be active"}}}
		}
	}

	rules, err := s.store.ListActiveMatchingRules(ctx, repository.ListMatchingRulesParams{
		Tenant: tenant,
		Layer:  string(layer),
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
		BankAccountID:     input.BankAccountID,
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

// Rerun membuat run baru untuk scope yang sama dengan run sumber. Run lama,
// hasil, exception, dan manual resolution tidak diubah; run baru mendapat
// run_number berikutnya, snapshot input terkini, dan rule version aktif terkini.
func (s *RunService) Rerun(ctx context.Context, tenant repository.Tenant, audit AuditInfo, sourceRunID uuid.UUID) (domain.ReconciliationRun, error) {
	if sourceRunID == uuid.Nil {
		return domain.ReconciliationRun{}, &ValidationError{Fields: []FieldError{{Field: "id", Message: "is required"}}}
	}
	source, err := s.store.GetReconciliationRun(ctx, tenant, sourceRunID)
	if err != nil {
		return domain.ReconciliationRun{}, err
	}
	return s.CreateRun(ctx, tenant, audit, CreateRunInput{
		ProviderAccountID: source.ProviderAccountID,
		BankAccountID:     source.BankAccountID,
		PeriodID:          source.PeriodID,
		Layer:             source.Layer,
		From:              source.RangeFrom,
		To:                source.RangeTo,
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
	switch run.Layer {
	case domain.RuleLayerPayment:
		return s.executePaymentRun(ctx, tenant, run, audit)
	case domain.RuleLayerBank:
		return s.executeBankRun(ctx, tenant, run, audit)
	default:
		return fmt.Errorf("matching: unsupported run layer %q", run.Layer)
	}
}

func (s *RunService) executePaymentRun(ctx context.Context, tenant repository.Tenant, run domain.ReconciliationRun, audit repository.AuditInfo) error {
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

	for _, item := range expected {
		remaining := expectedRemaining[item.Payment.ID]
		if remaining <= 0 || !item.Payment.DueAt.Before(run.CreatedAt) {
			continue
		}
		amount := remaining
		evidence, err := json.Marshal(map[string]any{
			"provider_account_id":   item.Payment.ProviderAccountID,
			"merchant_order_ref":    item.Payment.MerchantOrderRef,
			"merchant_invoice_ref":  item.Payment.MerchantInvoiceRef,
			"merchant_expected_ref": item.Payment.MerchantExpectedRef,
			"due_at":                item.Payment.DueAt.UTC().Format(time.RFC3339),
			"remaining_minor":       remaining,
			"run_id":                run.ID,
		})
		if err != nil {
			return fmt.Errorf("marshal missing provider exception evidence: %w", err)
		}
		_, created, err := s.store.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
			Tenant:      tenant,
			ReasonCode:  string(domain.ExceptionReasonMissingProviderRecord),
			EntityType:  "expected_payment",
			EntityID:    item.Payment.ID,
			AmountMinor: &amount,
			Currency:    item.Payment.Currency,
			Evidence:    evidence,
			RunID:       &run.ID,
			EvaluatedAt: run.CreatedAt,
			Audit:       audit,
		})
		if err != nil {
			return err
		}
		if created {
			exceptionCount++
		}
	}
	if _, err := s.store.CompleteReconciliationRun(ctx, tenant, run.ID, exceptionCount, audit); err != nil {
		return err
	}
	return nil
}

func (s *RunService) executeBankRun(ctx context.Context, tenant repository.Tenant, run domain.ReconciliationRun, audit repository.AuditInfo) error {
	if run.BankAccountID == nil {
		return fmt.Errorf("matching: bank run requires bank_account_id")
	}
	rules, err := s.store.ListRunRules(ctx, tenant, run.ID)
	if err != nil {
		return err
	}
	if len(rules) == 0 {
		return ErrNoActiveRules
	}
	credits, err := s.store.ListBankCreditsForMatching(ctx, tenant, *run.BankAccountID, run.RangeFrom, run.RangeTo)
	if err != nil {
		return err
	}
	if len(credits) > maxRunRecords {
		return ErrRunInputTooLarge
	}
	payouts, err := s.store.ListPayoutDebitsForMatching(ctx, tenant, run.ProviderAccountID, run.RangeFrom, run.RangeTo)
	if err != nil {
		return err
	}
	if len(payouts) > maxRunRecords {
		return ErrRunInputTooLarge
	}
	creditInputs := make([]BankCreditInput, 0, len(credits))
	for _, credit := range credits {
		creditInputs = append(creditInputs, BankCreditInput{
			BankEntryID:      credit.BankEntry.ID,
			StatementEntryID: credit.BankEntry.StatementEntryID,
			BankAccountID:    credit.BankEntry.BankAccountID,
			AmountMinor:      credit.BankEntry.AmountMinor,
			MatchedMinor:     credit.MatchedMinor,
			Currency:         credit.BankEntry.Currency,
			EffectiveDate:    credit.BankEntry.EffectiveDate,
			Reference:        credit.BankEntry.Reference,
		})
	}
	payoutInputs := make([]PayoutEntryInput, 0, len(payouts))
	for _, payout := range payouts {
		payoutInputs = append(payoutInputs, PayoutEntryInput{
			FinancialEntryID:      payout.FinancialEntry.ID,
			ProviderTransactionID: payout.FinancialEntry.ProviderTransactionID,
			ProviderAccountID:     payout.FinancialEntry.ProviderAccountID,
			AmountMinor:           payout.FinancialEntry.AmountMinor,
			MatchedMinor:          payout.MatchedMinor,
			Currency:              payout.FinancialEntry.Currency,
			EffectiveDate:         payout.FinancialEntry.EffectiveDate,
			PayoutRef:             payout.PayoutRef,
		})
	}
	plans, err := PlanBankMatches(rules, creditInputs, payoutInputs)
	if err != nil {
		return err
	}
	for _, plan := range plans {
		matches := make([]repository.BankMatchAllocationInput, 0, len(plan.Matches))
		for _, match := range plan.Matches {
			matches = append(matches, repository.BankMatchAllocationInput{
				FinancialEntryID: match.FinancialEntryID,
				AmountMinor:      match.AmountMinor,
				Evidence:         match.Evidence,
			})
		}
		_, err := s.store.CreateBankMatchGroup(ctx, repository.CreateBankMatchGroupParams{
			Tenant:            tenant,
			RunID:             run.ID,
			ProviderAccountID: run.ProviderAccountID,
			BankEntryID:       plan.BankEntryID,
			RuleID:            plan.RuleID,
			RuleVersion:       plan.RuleVersion,
			Evidence:          plan.Evidence,
			Matches:           matches,
			Audit:             audit,
		})
		if errors.Is(err, repository.ErrOverAllocation) {
			continue
		}
		if err != nil {
			return fmt.Errorf("create bank match group: %w", err)
		}
	}
	if _, err := s.store.CompleteReconciliationRun(ctx, tenant, run.ID, 0, audit); err != nil {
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
