package payout

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var (
	ErrIdempotencyConflict = errors.New("payout: idempotency conflict")
	ErrNegativePayable     = errors.New("payout: negative payable")
)

const idempotencyTTL = 24 * time.Hour

type AuditInfo struct {
	ActorType domain.AuditActorType
	ActorID   *uuid.UUID
	RequestID string
}

type Store interface {
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	CreatePayoutIdempotent(ctx context.Context, params repository.CreatePayoutIdempotentParams) (repository.PayoutIdempotentResult, error)
	GetPayout(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Payout, error)
	ListPayouts(ctx context.Context, params repository.ListPayoutsParams) ([]domain.Payout, error)
	UpdatePayoutStatus(ctx context.Context, params repository.UpdatePayoutStatusParams) (domain.Payout, error)
	AllocatePayout(ctx context.Context, params repository.AllocatePayoutParams) (repository.AllocatePayoutResult, error)
	ListPayoutAllocations(ctx context.Context, tenant repository.Tenant, payoutID uuid.UUID) ([]domain.PayoutAllocation, error)
	ReturnPayoutIdempotent(ctx context.Context, params repository.ReturnPayoutIdempotentParams) (repository.ReturnPayoutIdempotentResult, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

type ValidationError struct {
	Fields []FieldError
}

type FieldError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, field := range e.Fields {
		parts = append(parts, field.Field+": "+field.Message)
	}
	return "payout: validation failed: " + strings.Join(parts, ", ")
}

type CreatePayoutInput struct {
	ProviderAccountID string
	BankAccountID     string
	SettlementBatchID string
	PayoutRef         string
	AmountMinor       *int64
	Currency          string
	OccurredAt        string
	Source            string
}

type CreatePayoutResult struct {
	Payout   domain.Payout
	Status   int
	Body     []byte
	Replayed bool
}

type ListPayoutsInput struct {
	ProviderAccountID *uuid.UUID
	BankAccountID     *uuid.UUID
	Status            *string
	AllocationStatus  *string
	From              *time.Time
	To                *time.Time
	Limit             int
}

type UpdateStatusInput struct {
	Status string
	PaidAt string
	Reason string
}

type AllocateInput struct {
	TargetType  string
	TargetID    string
	AmountMinor int64
	Reason      string
}

type ReturnInput struct {
	AmountMinor   int64
	BankEntryID   string
	EffectiveDate string
	Reason        string
}

type ReturnResult struct {
	Payout            domain.Payout
	Return            domain.PayoutReturn
	CarryForwardMinor int64
	ReversedMatches   int
	Status            int
	Body              []byte
	Replayed          bool
}

func (s *Service) CreatePayout(ctx context.Context, tenant repository.Tenant, audit AuditInfo, idempotencyKey string, input CreatePayoutInput) (CreatePayoutResult, error) {
	fields := make([]FieldError, 0, 6)
	key := strings.TrimSpace(idempotencyKey)
	if key == "" {
		fields = append(fields, FieldError{Field: "Idempotency-Key", Message: "is required"})
	} else if len(key) > 255 {
		fields = append(fields, FieldError{Field: "Idempotency-Key", Message: "must be at most 255 characters"})
	}

	providerAccountID, err := uuid.Parse(strings.TrimSpace(input.ProviderAccountID))
	if err != nil {
		fields = append(fields, FieldError{Field: "provider_account_id", Message: "must be a valid UUID"})
	}
	bankAccountID, err := uuid.Parse(strings.TrimSpace(input.BankAccountID))
	if err != nil {
		fields = append(fields, FieldError{Field: "bank_account_id", Message: "must be a valid UUID"})
	}
	var settlementBatchID *uuid.UUID
	if raw := strings.TrimSpace(input.SettlementBatchID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			fields = append(fields, FieldError{Field: "settlement_batch_id", Message: "must be a valid UUID"})
		} else {
			settlementBatchID = &parsed
		}
	}

	payoutRef := strings.TrimSpace(input.PayoutRef)
	if payoutRef == "" {
		fields = append(fields, FieldError{Field: "payout_ref", Message: "is required"})
	} else if len(payoutRef) > 200 {
		fields = append(fields, FieldError{Field: "payout_ref", Message: "must be at most 200 characters"})
	}
	if settlementBatchID == nil {
		if input.AmountMinor == nil || *input.AmountMinor <= 0 {
			fields = append(fields, FieldError{Field: "amount_minor", Message: "must be greater than 0 when settlement_batch_id is absent"})
		}
	} else if input.AmountMinor != nil {
		fields = append(fields, FieldError{Field: "amount_minor", Message: "is derived from settlement_batch_id and must be omitted"})
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(currency) != 3 {
		fields = append(fields, FieldError{Field: "currency", Message: "must be a 3-letter currency"})
	}
	occurredAt, err := time.Parse(time.RFC3339, strings.TrimSpace(input.OccurredAt))
	if err != nil {
		fields = append(fields, FieldError{Field: "occurred_at", Message: "must use RFC3339"})
	}
	source := strings.TrimSpace(input.Source)
	if source == "" {
		source = string(domain.FinancialEntrySourceManual)
	}
	switch domain.FinancialEntrySource(source) {
	case domain.FinancialEntrySourceReport, domain.FinancialEntrySourceManual:
	default:
		fields = append(fields, FieldError{Field: "source", Message: "must be report or manual"})
	}
	if len(fields) > 0 {
		return CreatePayoutResult{}, &ValidationError{Fields: fields}
	}

	account, err := s.store.GetProviderAccount(ctx, tenant, providerAccountID)
	if errors.Is(err, repository.ErrNotFound) {
		return CreatePayoutResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "does not exist in this organization"}}}
	}
	if err != nil {
		return CreatePayoutResult{}, err
	}
	if account.Status != domain.ProviderAccountStatusActive {
		return CreatePayoutResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "must be active"}}}
	}
	bankAccount, err := s.store.GetBankAccount(ctx, tenant, bankAccountID)
	if errors.Is(err, repository.ErrNotFound) {
		return CreatePayoutResult{}, &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "does not exist in this organization"}}}
	}
	if err != nil {
		return CreatePayoutResult{}, err
	}
	if bankAccount.Status != domain.BankAccountStatusActive {
		return CreatePayoutResult{}, &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "must be active"}}}
	}
	if bankAccount.Currency != currency {
		return CreatePayoutResult{}, &ValidationError{Fields: []FieldError{{Field: "currency", Message: "must match bank account currency"}}}
	}

	amount := int64(0)
	if input.AmountMinor != nil {
		amount = *input.AmountMinor
	}
	requestHash, err := payoutRequestHash(input, providerAccountID, bankAccountID, settlementBatchID, payoutRef, amount, currency, occurredAt, source)
	if err != nil {
		return CreatePayoutResult{}, err
	}

	result, err := s.store.CreatePayoutIdempotent(ctx, repository.CreatePayoutIdempotentParams{
		CreatePayoutParams: repository.CreatePayoutParams{
			Tenant:            tenant,
			ProviderAccountID: providerAccountID,
			BankAccountID:     bankAccountID,
			SettlementBatchID: settlementBatchID,
			PayoutRef:         payoutRef,
			AmountMinor:       amount,
			Currency:          currency,
			OccurredAt:        occurredAt.UTC(),
			Source:            domain.FinancialEntrySource(source),
			Audit: repository.AuditInfo{
				ActorType: audit.ActorType,
				ActorID:   audit.ActorID,
				RequestID: audit.RequestID,
			},
		},
		Key:         key,
		RequestHash: requestHash,
		ExpiresAt:   time.Now().UTC().Add(idempotencyTTL),
		BuildResponse: func(payout domain.Payout) (int, []byte) {
			body, err := json.Marshal(ResponseFrom(payout))
			if err != nil {
				return 0, nil
			}
			return 201, body
		},
	})
	if errors.Is(err, repository.ErrIdempotencyConflict) {
		return CreatePayoutResult{}, ErrIdempotencyConflict
	}
	if errors.Is(err, repository.ErrNegativePayout) {
		return CreatePayoutResult{}, ErrNegativePayable
	}
	if err != nil {
		return CreatePayoutResult{}, err
	}
	return CreatePayoutResult{
		Payout:   result.Payout,
		Status:   result.Status,
		Body:     result.Body,
		Replayed: result.Replayed,
	}, nil
}

func (s *Service) GetPayout(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Payout, error) {
	return s.store.GetPayout(ctx, tenant, id)
}

func (s *Service) GetPayoutDetail(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Payout, []domain.PayoutAllocation, error) {
	payout, err := s.store.GetPayout(ctx, tenant, id)
	if err != nil {
		return domain.Payout{}, nil, err
	}
	allocations, err := s.store.ListPayoutAllocations(ctx, tenant, id)
	if err != nil {
		return domain.Payout{}, nil, err
	}
	return payout, allocations, nil
}

func (s *Service) Allocate(ctx context.Context, tenant repository.Tenant, audit AuditInfo, id uuid.UUID, input AllocateInput) (repository.AllocatePayoutResult, error) {
	fields := make([]FieldError, 0, 4)
	targetID, err := uuid.Parse(strings.TrimSpace(input.TargetID))
	if err != nil {
		fields = append(fields, FieldError{Field: "target_id", Message: "must be a valid UUID"})
	}
	targetType := domain.PayoutAllocationTargetType(strings.TrimSpace(input.TargetType))
	if targetType != domain.PayoutAllocationTargetTransaction && targetType != domain.PayoutAllocationTargetBatch {
		fields = append(fields, FieldError{Field: "target_type", Message: "must be provider_transaction or settlement_batch"})
	}
	if input.AmountMinor <= 0 {
		fields = append(fields, FieldError{Field: "amount_minor", Message: "must be greater than 0"})
	}
	reason := strings.TrimSpace(input.Reason)
	if len(reason) > 500 {
		fields = append(fields, FieldError{Field: "reason", Message: "must be at most 500 characters"})
	}
	if len(fields) > 0 {
		return repository.AllocatePayoutResult{}, &ValidationError{Fields: fields}
	}
	evidence, err := json.Marshal(map[string]string{"reason": reason})
	if err != nil {
		return repository.AllocatePayoutResult{}, fmt.Errorf("marshal payout allocation evidence: %w", err)
	}
	params := repository.AllocatePayoutParams{
		Tenant:      tenant,
		PayoutID:    id,
		AmountMinor: input.AmountMinor,
		Evidence:    evidence,
		ActorType:   audit.ActorType,
		ActorID:     audit.ActorID,
		Audit: repository.AuditInfo{
			ActorType: audit.ActorType,
			ActorID:   audit.ActorID,
			RequestID: audit.RequestID,
		},
	}
	if targetType == domain.PayoutAllocationTargetTransaction {
		params.ProviderTransactionID = &targetID
	} else {
		params.SettlementBatchID = &targetID
	}
	return s.store.AllocatePayout(ctx, params)
}

func (s *Service) ReturnPayout(ctx context.Context, tenant repository.Tenant, audit AuditInfo, id uuid.UUID, idempotencyKey string, input ReturnInput) (ReturnResult, error) {
	fields := make([]FieldError, 0, 5)
	key := strings.TrimSpace(idempotencyKey)
	if key == "" {
		fields = append(fields, FieldError{Field: "Idempotency-Key", Message: "is required"})
	} else if len(key) > 255 {
		fields = append(fields, FieldError{Field: "Idempotency-Key", Message: "must be at most 255 characters"})
	}
	if input.AmountMinor <= 0 {
		fields = append(fields, FieldError{Field: "amount_minor", Message: "must be greater than 0"})
	}
	var bankEntryID *uuid.UUID
	if raw := strings.TrimSpace(input.BankEntryID); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			fields = append(fields, FieldError{Field: "bank_entry_id", Message: "must be a valid UUID"})
		} else {
			bankEntryID = &parsed
		}
	}
	effectiveDate, err := time.Parse("2006-01-02", strings.TrimSpace(input.EffectiveDate))
	if err != nil {
		fields = append(fields, FieldError{Field: "effective_date", Message: "must be a date (YYYY-MM-DD)"})
	}
	reason := strings.TrimSpace(input.Reason)
	if len(reason) > 500 {
		fields = append(fields, FieldError{Field: "reason", Message: "must be at most 500 characters"})
	}
	if len(fields) > 0 {
		return ReturnResult{}, &ValidationError{Fields: fields}
	}

	requestHash, err := payoutReturnRequestHash(id, input.AmountMinor, bankEntryID, effectiveDate, reason)
	if err != nil {
		return ReturnResult{}, err
	}
	evidence, err := json.Marshal(map[string]string{"reason": reason})
	if err != nil {
		return ReturnResult{}, fmt.Errorf("marshal payout return evidence: %w", err)
	}
	result, err := s.store.ReturnPayoutIdempotent(ctx, repository.ReturnPayoutIdempotentParams{
		ReturnPayoutParams: repository.ReturnPayoutParams{
			Tenant:        tenant,
			PayoutID:      id,
			AmountMinor:   input.AmountMinor,
			BankEntryID:   bankEntryID,
			EffectiveDate: effectiveDate,
			Reason:        reason,
			Evidence:      evidence,
			ActorType:     audit.ActorType,
			ActorID:       audit.ActorID,
			Audit: repository.AuditInfo{
				ActorType: audit.ActorType,
				ActorID:   audit.ActorID,
				RequestID: audit.RequestID,
			},
		},
		Key:         key,
		RequestHash: requestHash,
		ExpiresAt:   time.Now().UTC().Add(idempotencyTTL),
		BuildResponse: func(returned repository.ReturnPayoutResult) (int, []byte) {
			body, err := json.Marshal(returnResponseFrom(returned))
			if err != nil {
				return 0, nil
			}
			return 201, body
		},
	})
	if errors.Is(err, repository.ErrIdempotencyConflict) {
		return ReturnResult{}, ErrIdempotencyConflict
	}
	if err != nil {
		return ReturnResult{}, err
	}
	return ReturnResult{
		Payout:            result.Result.Payout,
		Return:            result.Result.Return,
		CarryForwardMinor: result.Result.CarryForwardMinor,
		ReversedMatches:   result.Result.ReversedMatches,
		Status:            result.Status,
		Body:              result.Body,
		Replayed:          result.Replayed,
	}, nil
}

func (s *Service) ListPayouts(ctx context.Context, tenant repository.Tenant, input ListPayoutsInput) ([]domain.Payout, error) {
	params := repository.ListPayoutsParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		BankAccountID:     input.BankAccountID,
		From:              input.From,
		To:                input.To,
		Limit:             input.Limit,
	}
	if input.Status != nil {
		value := domain.PayoutStatus(strings.TrimSpace(*input.Status))
		if !validPayoutStatus(value) {
			return nil, &ValidationError{Fields: []FieldError{{Field: "status", Message: "is not a valid payout status"}}}
		}
		params.Status = &value
	}
	if input.AllocationStatus != nil {
		value := domain.PayoutAllocationStatus(strings.TrimSpace(*input.AllocationStatus))
		if !validAllocationStatus(value) {
			return nil, &ValidationError{Fields: []FieldError{{Field: "allocation_status", Message: "is not a valid allocation status"}}}
		}
		params.AllocationStatus = &value
	}
	return s.store.ListPayouts(ctx, params)
}

func (s *Service) UpdateStatus(ctx context.Context, tenant repository.Tenant, audit AuditInfo, id uuid.UUID, input UpdateStatusInput) (domain.Payout, error) {
	fields := make([]FieldError, 0, 3)
	status := domain.PayoutStatus(strings.TrimSpace(input.Status))
	if !validPayoutStatus(status) {
		fields = append(fields, FieldError{Field: "status", Message: "is not a valid payout status"})
	}
	var paidAt *time.Time
	if raw := strings.TrimSpace(input.PaidAt); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			fields = append(fields, FieldError{Field: "paid_at", Message: "must use RFC3339"})
		} else {
			paidAt = &parsed
		}
	}
	if len(fields) > 0 {
		return domain.Payout{}, &ValidationError{Fields: fields}
	}
	return s.store.UpdatePayoutStatus(ctx, repository.UpdatePayoutStatusParams{
		Tenant: tenant,
		ID:     id,
		Status: status,
		PaidAt: paidAt,
		Reason: strings.TrimSpace(input.Reason),
		Audit: repository.AuditInfo{
			ActorType: audit.ActorType,
			ActorID:   audit.ActorID,
			RequestID: audit.RequestID,
		},
	})
}

func validPayoutStatus(status domain.PayoutStatus) bool {
	switch status {
	case domain.PayoutStatusExpected,
		domain.PayoutStatusInitiated,
		domain.PayoutStatusPaidOut,
		domain.PayoutStatusAwaitingBankCredit,
		domain.PayoutStatusBankCredited,
		domain.PayoutStatusReturned,
		domain.PayoutStatusMismatch:
		return true
	default:
		return false
	}
}

func validAllocationStatus(status domain.PayoutAllocationStatus) bool {
	switch status {
	case domain.PayoutAllocationUnallocated,
		domain.PayoutAllocationPartiallyAllocated,
		domain.PayoutAllocationAllocated:
		return true
	default:
		return false
	}
}

type Response struct {
	ID                     uuid.UUID  `json:"id"`
	ProviderAccountID      uuid.UUID  `json:"provider_account_id"`
	BankAccountID          uuid.UUID  `json:"bank_account_id"`
	SettlementBatchID      *uuid.UUID `json:"settlement_batch_id,omitempty"`
	FinancialEntryID       uuid.UUID  `json:"financial_entry_id"`
	PayoutRef              string     `json:"payout_ref"`
	AmountMinor            int64      `json:"amount_minor"`
	CarryForwardMinor      int64      `json:"carry_forward_minor"`
	Currency               string     `json:"currency"`
	Status                 string     `json:"status"`
	AllocationStatus       string     `json:"allocation_status"`
	PaidAt                 *time.Time `json:"paid_at,omitempty"`
	AllocatedAmountMinor   int64      `json:"allocated_amount_minor"`
	UnallocatedAmountMinor int64      `json:"unallocated_amount_minor"`
	CreatedAt              time.Time  `json:"created_at"`
}

func ResponseFrom(payout domain.Payout) Response {
	return Response{
		ID:                     payout.ID,
		ProviderAccountID:      payout.ProviderAccountID,
		BankAccountID:          payout.BankAccountID,
		SettlementBatchID:      payout.SettlementBatchID,
		FinancialEntryID:       payout.FinancialEntryID,
		PayoutRef:              payout.PayoutRef,
		AmountMinor:            payout.AmountMinor,
		CarryForwardMinor:      payout.CarryForwardMinor,
		Currency:               payout.Currency,
		Status:                 string(payout.Status),
		AllocationStatus:       string(payout.AllocationStatus),
		PaidAt:                 payout.PaidAt,
		AllocatedAmountMinor:   payout.AllocatedAmountMinor,
		UnallocatedAmountMinor: payout.UnallocatedAmountMinor,
		CreatedAt:              payout.CreatedAt,
	}
}

type AllocationResponse struct {
	ID                    uuid.UUID       `json:"id"`
	PayoutID              uuid.UUID       `json:"payout_id"`
	ProviderTransactionID *uuid.UUID      `json:"provider_transaction_id,omitempty"`
	SettlementBatchID     *uuid.UUID      `json:"settlement_batch_id,omitempty"`
	AmountMinor           int64           `json:"amount_minor"`
	Status                string          `json:"status"`
	ActorType             string          `json:"actor_type"`
	ActorID               *uuid.UUID      `json:"actor_id,omitempty"`
	Evidence              json.RawMessage `json:"evidence,omitempty"`
	CreatedAt             time.Time       `json:"created_at"`
}

type DetailResponse struct {
	Response
	Allocations []AllocationResponse `json:"allocations"`
}

func DetailFrom(payout domain.Payout, allocations []domain.PayoutAllocation) DetailResponse {
	items := make([]AllocationResponse, 0, len(allocations))
	for _, allocation := range allocations {
		var evidence json.RawMessage
		if len(allocation.Evidence) > 0 {
			evidence = allocation.Evidence
		}
		items = append(items, AllocationResponse{
			ID:                    allocation.ID,
			PayoutID:              allocation.PayoutID,
			ProviderTransactionID: allocation.ProviderTransactionID,
			SettlementBatchID:     allocation.SettlementBatchID,
			AmountMinor:           allocation.AmountMinor,
			Status:                string(allocation.Status),
			ActorType:             string(allocation.ActorType),
			ActorID:               allocation.ActorID,
			Evidence:              evidence,
			CreatedAt:             allocation.CreatedAt,
		})
	}
	return DetailResponse{Response: ResponseFrom(payout), Allocations: items}
}

type ReturnRecordResponse struct {
	ID            uuid.UUID `json:"id"`
	PayoutID      uuid.UUID `json:"payout_id"`
	BankEntryID   uuid.UUID `json:"bank_entry_id"`
	AmountMinor   int64     `json:"amount_minor"`
	Currency      string    `json:"currency"`
	EffectiveDate string    `json:"effective_date"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

type ReturnResponse struct {
	Payout            Response             `json:"payout"`
	Return            ReturnRecordResponse `json:"return"`
	CarryForwardMinor int64                `json:"carry_forward_minor"`
	ReversedMatches   int                  `json:"reversed_matches"`
}

func returnResponseFrom(result repository.ReturnPayoutResult) ReturnResponse {
	return ReturnResponse{
		Payout: ResponseFrom(result.Payout),
		Return: ReturnRecordResponse{
			ID:            result.Return.ID,
			PayoutID:      result.Return.PayoutID,
			BankEntryID:   result.Return.BankEntryID,
			AmountMinor:   result.Return.AmountMinor,
			Currency:      result.Return.Currency,
			EffectiveDate: result.Return.EffectiveDate.Format("2006-01-02"),
			Status:        string(result.Return.Status),
			CreatedAt:     result.Return.CreatedAt,
		},
		CarryForwardMinor: result.CarryForwardMinor,
		ReversedMatches:   result.ReversedMatches,
	}
}

func payoutReturnRequestHash(payoutID uuid.UUID, amount int64, bankEntryID *uuid.UUID, effectiveDate time.Time, reason string) (string, error) {
	payload := struct {
		PayoutID      uuid.UUID  `json:"payout_id"`
		AmountMinor   int64      `json:"amount_minor"`
		BankEntryID   *uuid.UUID `json:"bank_entry_id,omitempty"`
		EffectiveDate string     `json:"effective_date"`
		Reason        string     `json:"reason"`
	}{
		PayoutID:      payoutID,
		AmountMinor:   amount,
		BankEntryID:   bankEntryID,
		EffectiveDate: effectiveDate.Format("2006-01-02"),
		Reason:        reason,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal payout return request hash: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func payoutRequestHash(input CreatePayoutInput, providerAccountID, bankAccountID uuid.UUID, settlementBatchID *uuid.UUID, payoutRef string, amount int64, currency string, occurredAt time.Time, source string) (string, error) {
	payload := struct {
		ProviderAccountID uuid.UUID  `json:"provider_account_id"`
		BankAccountID     uuid.UUID  `json:"bank_account_id"`
		SettlementBatchID *uuid.UUID `json:"settlement_batch_id,omitempty"`
		PayoutRef         string     `json:"payout_ref"`
		AmountMinor       int64      `json:"amount_minor"`
		Currency          string     `json:"currency"`
		OccurredAt        string     `json:"occurred_at"`
		Source            string     `json:"source"`
	}{
		ProviderAccountID: providerAccountID,
		BankAccountID:     bankAccountID,
		SettlementBatchID: settlementBatchID,
		PayoutRef:         payoutRef,
		AmountMinor:       amount,
		Currency:          currency,
		OccurredAt:        occurredAt.UTC().Format(time.RFC3339Nano),
		Source:            source,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal payout request hash: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
