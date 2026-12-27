package bank

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type Store interface {
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	ListBankEntries(ctx context.Context, params repository.ListBankEntriesParams) ([]domain.BankEntry, error)
	GetBankEntry(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.BankEntry, error)
	SumBankEntriesByType(ctx context.Context, tenant repository.Tenant, bankAccountID uuid.UUID, from, to time.Time) ([]repository.BankEntryTotal, error)
	ClassifyBankEntry(ctx context.Context, params repository.ClassifyBankEntryParams) (domain.BankEntry, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return "bank: validation failed: " + e.Field + ": " + e.Message
}

type ListInput struct {
	BankAccountID *uuid.UUID
	EntryType     *string
	Status        *string
	From          *time.Time
	To            *time.Time
	Limit         int
}

func (s *Service) List(ctx context.Context, tenant repository.Tenant, input ListInput) ([]domain.BankEntry, error) {
	params := repository.ListBankEntriesParams{
		Tenant:        tenant,
		BankAccountID: input.BankAccountID,
		From:          input.From,
		To:            input.To,
		Limit:         input.Limit,
	}
	if input.EntryType != nil {
		value := domain.BankEntryType(strings.TrimSpace(*input.EntryType))
		if !validBankEntryType(value) {
			return nil, &ValidationError{Field: "entry_type", Message: "is not a valid bank entry type"}
		}
		params.EntryType = &value
	}
	if input.Status != nil {
		value := strings.TrimSpace(*input.Status)
		if value != "active" && value != "reversed" {
			return nil, &ValidationError{Field: "status", Message: "must be active or reversed"}
		}
		params.Status = &value
	}
	return s.store.ListBankEntries(ctx, params)
}

func (s *Service) Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.BankEntry, error) {
	return s.store.GetBankEntry(ctx, tenant, id)
}

type ClassifyInput struct {
	EntryType string
	PayoutID  string
	Reason    string
}

func (s *Service) Classify(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input ClassifyInput) (domain.BankEntry, error) {
	entryType := domain.BankEntryType(strings.TrimSpace(input.EntryType))
	if !validBankEntryType(entryType) {
		return domain.BankEntry{}, &ValidationError{Field: "entry_type", Message: "is not a valid bank entry type"}
	}
	var payoutID *uuid.UUID
	if raw := strings.TrimSpace(input.PayoutID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			return domain.BankEntry{}, &ValidationError{Field: "payout_id", Message: "must be a valid UUID"}
		}
		payoutID = &parsed
	}
	reason := strings.TrimSpace(input.Reason)
	if len(reason) > 500 {
		return domain.BankEntry{}, &ValidationError{Field: "reason", Message: "must be at most 500 characters"}
	}
	return s.store.ClassifyBankEntry(ctx, repository.ClassifyBankEntryParams{
		Tenant:    tenant,
		ID:        id,
		EntryType: entryType,
		PayoutID:  payoutID,
		Reason:    reason,
		Audit:     audit,
	})
}

type NetBankCredit struct {
	BankAccountID         uuid.UUID
	Currency              string
	From                  time.Time
	To                    time.Time
	BankCreditMinor       int64
	BankFeeMinor          int64
	BankReturnMinor       int64
	AdjustmentCreditMinor int64
	AdjustmentDebitMinor  int64
	NetBankCreditMinor    int64
}

func (s *Service) NetBankCredit(ctx context.Context, tenant repository.Tenant, bankAccountID uuid.UUID, from, to time.Time) (NetBankCredit, error) {
	from = dateOnly(from)
	to = dateOnly(to)
	if from.IsZero() || to.IsZero() || to.Before(from) {
		return NetBankCredit{}, &ValidationError{Field: "from/to", Message: "must be a valid date range"}
	}
	account, err := s.store.GetBankAccount(ctx, tenant, bankAccountID)
	if err != nil {
		return NetBankCredit{}, err
	}
	totals, err := s.store.SumBankEntriesByType(ctx, tenant, bankAccountID, from, to)
	if err != nil {
		return NetBankCredit{}, err
	}
	summary := NetBankCredit{BankAccountID: bankAccountID, Currency: account.Currency, From: from, To: to}
	for _, total := range totals {
		switch total.EntryType {
		case domain.BankEntryTypeCredit:
			summary.BankCreditMinor = total.Total
		case domain.BankEntryTypeFeeDebit:
			summary.BankFeeMinor = total.Total
		case domain.BankEntryTypeReturnDebit:
			summary.BankReturnMinor = total.Total
		case domain.BankEntryTypeAdjustmentCredit:
			summary.AdjustmentCreditMinor = total.Total
		case domain.BankEntryTypeAdjustmentDebit:
			summary.AdjustmentDebitMinor = total.Total
		}
	}
	net, err := safeSub(summary.BankCreditMinor, summary.BankFeeMinor)
	if err != nil {
		return NetBankCredit{}, err
	}
	net, err = safeSub(net, summary.BankReturnMinor)
	if err != nil {
		return NetBankCredit{}, err
	}
	net, err = safeAdd(net, summary.AdjustmentCreditMinor)
	if err != nil {
		return NetBankCredit{}, err
	}
	net, err = safeSub(net, summary.AdjustmentDebitMinor)
	if err != nil {
		return NetBankCredit{}, err
	}
	summary.NetBankCreditMinor = net
	return summary, nil
}

func validBankEntryType(value domain.BankEntryType) bool {
	switch value {
	case domain.BankEntryTypeCredit,
		domain.BankEntryTypeFeeDebit,
		domain.BankEntryTypeAdjustmentDebit,
		domain.BankEntryTypeAdjustmentCredit,
		domain.BankEntryTypeReturnDebit:
		return true
	default:
		return false
	}
}

func dateOnly(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func safeAdd(left, right int64) (int64, error) {
	if right > 0 && left > math.MaxInt64-right {
		return 0, errors.New("bank: amount overflow")
	}
	if right < 0 && left < math.MinInt64-right {
		return 0, errors.New("bank: amount overflow")
	}
	return left + right, nil
}

func safeSub(left, right int64) (int64, error) {
	if right > 0 && left < math.MinInt64+right {
		return 0, errors.New("bank: amount overflow")
	}
	if right < 0 && left > math.MaxInt64+right {
		return 0, errors.New("bank: amount overflow")
	}
	return left - right, nil
}
