// Package payment menangani lifecycle payment attempt, retry, dan modification.
package payment

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var ErrStateConflict = errors.New("payment: state conflict")

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "payment: validation failed"
}

type Store interface {
	GetPaymentAttempt(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.PaymentAttempt, error)
	CreatePaymentAttempt(ctx context.Context, params repository.CreatePaymentAttemptParams) (domain.PaymentAttempt, error)
	UpdatePaymentAttemptStatus(ctx context.Context, params repository.UpdatePaymentAttemptStatusParams) (domain.PaymentAttempt, error)
	GetProviderTransaction(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ProviderTransaction, error)
	CreateModificationIfAbsent(ctx context.Context, params repository.CreateModificationParams) (domain.Modification, bool, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

type CreateAttemptInput struct {
	ExpectedPaymentID    uuid.UUID
	AttemptRef           string
	ProviderIntentRef    string
	PaymentMethod        string
	RequestedAmountMinor int64
	Currency             string
	Status               domain.PaymentAttemptStatus
	RetryOfAttemptID     *uuid.UUID
}

func (s *Service) CreateAttempt(ctx context.Context, tenant repository.Tenant, input CreateAttemptInput) (domain.PaymentAttempt, error) {
	attemptRef := strings.TrimSpace(input.AttemptRef)
	paymentMethod := strings.TrimSpace(input.PaymentMethod)
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	status := input.Status
	if status == "" {
		status = domain.PaymentAttemptStatusInitiated
	}
	fields := make([]FieldError, 0, 5)
	if input.ExpectedPaymentID == uuid.Nil {
		fields = append(fields, FieldError{Field: "expected_payment_id", Message: "is required"})
	}
	if attemptRef == "" {
		fields = append(fields, FieldError{Field: "attempt_ref", Message: "is required"})
	}
	if paymentMethod == "" {
		fields = append(fields, FieldError{Field: "payment_method", Message: "is required"})
	}
	if input.RequestedAmountMinor <= 0 {
		fields = append(fields, FieldError{Field: "requested_amount_minor", Message: "must be greater than 0"})
	}
	if !validCurrency(currency) {
		fields = append(fields, FieldError{Field: "currency", Message: "must be a 3-letter ISO 4217 code"})
	}
	if status != domain.PaymentAttemptStatusInitiated && status != domain.PaymentAttemptStatusPending {
		fields = append(fields, FieldError{Field: "status", Message: "must be initiated or pending"})
	}
	if len(fields) > 0 {
		return domain.PaymentAttempt{}, &ValidationError{Fields: fields}
	}

	if input.RetryOfAttemptID != nil {
		if _, err := s.validateRetry(ctx, tenant, input.ExpectedPaymentID, *input.RetryOfAttemptID); err != nil {
			return domain.PaymentAttempt{}, err
		}
	}

	return s.store.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenant,
		ExpectedPaymentID:    input.ExpectedPaymentID,
		AttemptRef:           attemptRef,
		ProviderIntentRef:    strings.TrimSpace(input.ProviderIntentRef),
		PaymentMethod:        paymentMethod,
		RequestedAmountMinor: input.RequestedAmountMinor,
		Currency:             currency,
		Status:               status,
		RetryOfAttemptID:     input.RetryOfAttemptID,
	})
}

type RetryAttemptInput struct {
	PreviousAttemptID    uuid.UUID
	AttemptRef           string
	ProviderIntentRef    string
	PaymentMethod        string
	RequestedAmountMinor int64
	Currency             string
}

// RetryAttempt membuat attempt baru yang tertaut ke attempt gagal. Attempt
// sukses tidak boleh dijadikan sumber retry karena itu duplicate/overpayment.
func (s *Service) RetryAttempt(ctx context.Context, tenant repository.Tenant, input RetryAttemptInput) (domain.PaymentAttempt, error) {
	previous, err := s.validateRetry(ctx, tenant, uuid.Nil, input.PreviousAttemptID)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	return s.CreateAttempt(ctx, tenant, CreateAttemptInput{
		ExpectedPaymentID:    previous.ExpectedPaymentID,
		AttemptRef:           input.AttemptRef,
		ProviderIntentRef:    input.ProviderIntentRef,
		PaymentMethod:        input.PaymentMethod,
		RequestedAmountMinor: input.RequestedAmountMinor,
		Currency:             input.Currency,
		RetryOfAttemptID:     &previous.ID,
	})
}

func (s *Service) validateRetry(ctx context.Context, tenant repository.Tenant, expectedPaymentID, attemptID uuid.UUID) (domain.PaymentAttempt, error) {
	previous, err := s.store.GetPaymentAttempt(ctx, tenant, attemptID)
	if errors.Is(err, repository.ErrNotFound) {
		return domain.PaymentAttempt{}, &ValidationError{Fields: []FieldError{{Field: "retry_of_attempt_id", Message: "does not exist in this organization"}}}
	}
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	if expectedPaymentID != uuid.Nil && previous.ExpectedPaymentID != expectedPaymentID {
		return domain.PaymentAttempt{}, ErrStateConflict
	}
	switch previous.Status {
	case domain.PaymentAttemptStatusFailed, domain.PaymentAttemptStatusCanceled, domain.PaymentAttemptStatusExpired:
		return previous, nil
	default:
		return domain.PaymentAttempt{}, ErrStateConflict
	}
}

// CompleteAttempt menutup attempt yang masih initiated/pending. Status terminal
// yang sama bersifat idempotent; status terminal berbeda adalah konflik.
func (s *Service) CompleteAttempt(ctx context.Context, tenant repository.Tenant, attemptID uuid.UUID, status domain.PaymentAttemptStatus, completedAt time.Time) (domain.PaymentAttempt, error) {
	switch status {
	case domain.PaymentAttemptStatusSucceeded, domain.PaymentAttemptStatusFailed, domain.PaymentAttemptStatusCanceled, domain.PaymentAttemptStatusExpired:
	default:
		return domain.PaymentAttempt{}, &ValidationError{Fields: []FieldError{{Field: "status", Message: "must be a terminal attempt status"}}}
	}
	current, err := s.store.GetPaymentAttempt(ctx, tenant, attemptID)
	if errors.Is(err, repository.ErrNotFound) {
		return domain.PaymentAttempt{}, err
	}
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	if current.Status == status {
		return current, nil
	}
	if current.Status != domain.PaymentAttemptStatusInitiated && current.Status != domain.PaymentAttemptStatusPending {
		return domain.PaymentAttempt{}, ErrStateConflict
	}
	if completedAt.IsZero() {
		completedAt = time.Now().UTC()
	}
	return s.store.UpdatePaymentAttemptStatus(ctx, repository.UpdatePaymentAttemptStatusParams{
		Tenant:      tenant,
		ID:          attemptID,
		Status:      status,
		CompletedAt: &completedAt,
	})
}

type RecordModificationInput struct {
	ProviderAccountID      uuid.UUID
	ProviderTransactionID  uuid.UUID
	ProviderModificationID string
	Type                   domain.ModificationType
	AmountMinor            int64
	Currency               string
	Status                 domain.ModificationStatus
	OccurredAt             time.Time
	OriginalReference      string
	RawSourceID            *uuid.UUID
}

// RecordModification mencatat refund/chargeback/cancel/reversal tanpa mengubah
// transaksi asal dan tanpa membuat financial entry.
func (s *Service) RecordModification(ctx context.Context, tenant repository.Tenant, input RecordModificationInput) (domain.Modification, error) {
	fields := make([]FieldError, 0, 5)
	if input.ProviderAccountID == uuid.Nil {
		fields = append(fields, FieldError{Field: "provider_account_id", Message: "is required"})
	}
	if input.ProviderTransactionID == uuid.Nil {
		fields = append(fields, FieldError{Field: "provider_transaction_id", Message: "is required"})
	}
	if strings.TrimSpace(input.ProviderModificationID) == "" {
		fields = append(fields, FieldError{Field: "provider_modification_id", Message: "is required"})
	}
	if !validModificationType(input.Type) {
		fields = append(fields, FieldError{Field: "type", Message: "must be capture, refund, cancel, reversal, or chargeback"})
	}
	if input.AmountMinor <= 0 {
		fields = append(fields, FieldError{Field: "amount_minor", Message: "must be greater than 0"})
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if !validCurrency(currency) {
		fields = append(fields, FieldError{Field: "currency", Message: "must be a 3-letter ISO 4217 code"})
	}
	if !validModificationStatus(input.Status) {
		fields = append(fields, FieldError{Field: "status", Message: "must be pending, succeeded, failed, or reversed"})
	}
	if input.OccurredAt.IsZero() {
		fields = append(fields, FieldError{Field: "occurred_at", Message: "is required"})
	}
	if len(fields) > 0 {
		return domain.Modification{}, &ValidationError{Fields: fields}
	}

	transaction, err := s.store.GetProviderTransaction(ctx, tenant, input.ProviderTransactionID)
	if errors.Is(err, repository.ErrNotFound) {
		return domain.Modification{}, err
	}
	if err != nil {
		return domain.Modification{}, err
	}
	if transaction.ProviderAccountID != input.ProviderAccountID {
		return domain.Modification{}, repository.ErrNotFound
	}
	if !strings.EqualFold(currency, transaction.Currency) {
		return domain.Modification{}, &ValidationError{Fields: []FieldError{{Field: "currency", Message: "must match the original transaction currency"}}}
	}
	originalReference := strings.TrimSpace(input.OriginalReference)
	if originalReference == "" {
		originalReference = transaction.ProviderTransactionID
	}

	modification, _, err := s.store.CreateModificationIfAbsent(ctx, repository.CreateModificationParams{
		Tenant:                 tenant,
		ProviderAccountID:      input.ProviderAccountID,
		ProviderTransactionID:  transaction.ID,
		ProviderModificationID: strings.TrimSpace(input.ProviderModificationID),
		Type:                   input.Type,
		AmountMinor:            input.AmountMinor,
		Currency:               currency,
		Status:                 input.Status,
		OccurredAt:             input.OccurredAt.UTC(),
		OriginalReference:      originalReference,
		RawSourceID:            input.RawSourceID,
	})
	if err != nil {
		return domain.Modification{}, err
	}
	return modification, nil
}

func validModificationType(value domain.ModificationType) bool {
	switch value {
	case domain.ModificationTypeCapture, domain.ModificationTypeRefund, domain.ModificationTypeCancel, domain.ModificationTypeReversal, domain.ModificationTypeChargeback:
		return true
	default:
		return false
	}
}

func validModificationStatus(value domain.ModificationStatus) bool {
	switch value {
	case domain.ModificationStatusPending, domain.ModificationStatusSucceeded, domain.ModificationStatusFailed, domain.ModificationStatusReversed:
		return true
	default:
		return false
	}
}

func validCurrency(value string) bool {
	if len(value) != 3 {
		return false
	}
	for _, char := range value {
		if char < 'A' || char > 'Z' {
			return false
		}
	}
	return true
}
