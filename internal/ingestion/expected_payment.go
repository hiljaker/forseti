package ingestion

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

const idempotencyTTL = 24 * time.Hour

type CreateExpectedPaymentInput struct {
	ProviderAccountID   string
	MerchantOrderRef    string
	MerchantInvoiceRef  string
	MerchantExpectedRef string
	ExpectedAmountMinor int64
	Currency            string
	DueAt               string
}

type ExpectedPaymentResult struct {
	Payment  domain.ExpectedPayment
	Status   int
	Body     []byte
	Replayed bool
}

type expectedPaymentResponse struct {
	ID                     uuid.UUID `json:"id"`
	ProviderAccountID      uuid.UUID `json:"provider_account_id"`
	MerchantOrderRef       *string   `json:"merchant_order_ref,omitempty"`
	MerchantInvoiceRef     *string   `json:"merchant_invoice_ref,omitempty"`
	MerchantExpectedRef    *string   `json:"merchant_expected_ref,omitempty"`
	ExpectedAmountMinor    int64     `json:"expected_amount_minor"`
	Currency               string    `json:"currency"`
	Status                 string    `json:"status"`
	ReconciliationStatus   string    `json:"reconciliation_status"`
	AmountAllocatedMinor   int64     `json:"amount_allocated_minor"`
	AmountUnallocatedMinor int64     `json:"amount_unallocated_minor"`
	DueAt                  time.Time `json:"due_at"`
	Version                int       `json:"version"`
	CreatedAt              time.Time `json:"created_at"`
}

func (s *Service) CreateExpectedPayment(ctx context.Context, tenant repository.Tenant, audit AuditInfo, idempotencyKey string, input CreateExpectedPaymentInput) (ExpectedPaymentResult, error) {
	key := strings.TrimSpace(idempotencyKey)
	fields := make([]FieldError, 0, 5)
	if key == "" {
		fields = append(fields, FieldError{Field: "Idempotency-Key", Message: "is required"})
	} else if len(key) > 255 {
		fields = append(fields, FieldError{Field: "Idempotency-Key", Message: "must be at most 255 characters"})
	}

	providerAccountID, err := uuid.Parse(strings.TrimSpace(input.ProviderAccountID))
	if err != nil {
		fields = append(fields, FieldError{Field: "provider_account_id", Message: "must be a valid UUID"})
	}
	if input.ExpectedAmountMinor <= 0 {
		fields = append(fields, FieldError{Field: "expected_amount_minor", Message: "must be greater than 0"})
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if !validCurrency(currency) {
		fields = append(fields, FieldError{Field: "currency", Message: "must be a 3-letter ISO 4217 code"})
	}
	dueAt, err := time.Parse(time.RFC3339, strings.TrimSpace(input.DueAt))
	if err != nil {
		fields = append(fields, FieldError{Field: "due_at", Message: "must use RFC3339"})
	}
	merchantOrderRef := strings.TrimSpace(input.MerchantOrderRef)
	merchantInvoiceRef := strings.TrimSpace(input.MerchantInvoiceRef)
	merchantExpectedRef := strings.TrimSpace(input.MerchantExpectedRef)
	if len(merchantOrderRef) > 255 || len(merchantInvoiceRef) > 255 || len(merchantExpectedRef) > 255 {
		fields = append(fields, FieldError{Field: "merchant_reference", Message: "must be at most 255 characters"})
	}
	if len(fields) > 0 {
		return ExpectedPaymentResult{}, &ValidationError{Fields: fields}
	}

	account, err := s.store.GetProviderAccount(ctx, tenant, providerAccountID)
	if errors.Is(err, repository.ErrNotFound) {
		return ExpectedPaymentResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "does not exist in this organization"}}}
	}
	if err != nil {
		return ExpectedPaymentResult{}, err
	}
	if account.Status != domain.ProviderAccountStatusActive {
		return ExpectedPaymentResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "must be active"}}}
	}

	requestHash, err := expectedPaymentRequestHash(providerAccountID, merchantOrderRef, merchantInvoiceRef, merchantExpectedRef, input.ExpectedAmountMinor, currency, dueAt)
	if err != nil {
		return ExpectedPaymentResult{}, err
	}

	result, err := s.store.CreateExpectedPaymentIdempotent(ctx, repository.CreateExpectedPaymentIdempotentParams{
		CreateExpectedPaymentParams: repository.CreateExpectedPaymentParams{
			Tenant:              tenant,
			ProviderAccountID:   providerAccountID,
			MerchantOrderRef:    merchantOrderRef,
			MerchantInvoiceRef:  merchantInvoiceRef,
			MerchantExpectedRef: merchantExpectedRef,
			ExpectedAmountMinor: input.ExpectedAmountMinor,
			Currency:            currency,
			DueAt:               dueAt.UTC(),
		},
		Key:         key,
		RequestHash: requestHash,
		ExpiresAt:   time.Now().UTC().Add(idempotencyTTL),
		Audit: repository.AuditInfo{
			ActorType: audit.ActorType,
			ActorID:   audit.ActorID,
			RequestID: audit.RequestID,
		},
		BuildResponse: func(payment domain.ExpectedPayment) (int, []byte) {
			body, err := json.Marshal(expectedPaymentResponseFrom(payment))
			if err != nil {
				return 0, nil
			}
			return 201, body
		},
	})
	if errors.Is(err, repository.ErrIdempotencyConflict) {
		return ExpectedPaymentResult{}, ErrIdempotencyConflict
	}
	if err != nil {
		return ExpectedPaymentResult{}, err
	}
	return ExpectedPaymentResult{
		Payment:  result.Payment,
		Status:   result.Status,
		Body:     result.Body,
		Replayed: result.Replayed,
	}, nil
}

func expectedPaymentRequestHash(providerAccountID uuid.UUID, orderRef, invoiceRef, expectedRef string, amount int64, currency string, dueAt time.Time) (string, error) {
	payload := struct {
		ProviderAccountID   uuid.UUID `json:"provider_account_id"`
		MerchantOrderRef    string    `json:"merchant_order_ref"`
		MerchantInvoiceRef  string    `json:"merchant_invoice_ref"`
		MerchantExpectedRef string    `json:"merchant_expected_ref"`
		ExpectedAmountMinor int64     `json:"expected_amount_minor"`
		Currency            string    `json:"currency"`
		DueAt               string    `json:"due_at"`
	}{
		ProviderAccountID:   providerAccountID,
		MerchantOrderRef:    orderRef,
		MerchantInvoiceRef:  invoiceRef,
		MerchantExpectedRef: expectedRef,
		ExpectedAmountMinor: amount,
		Currency:            currency,
		DueAt:               dueAt.UTC().Format(time.RFC3339Nano),
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal expected payment request hash: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func expectedPaymentResponseFrom(payment domain.ExpectedPayment) expectedPaymentResponse {
	return expectedPaymentResponse{
		ID:                     payment.ID,
		ProviderAccountID:      payment.ProviderAccountID,
		MerchantOrderRef:       payment.MerchantOrderRef,
		MerchantInvoiceRef:     payment.MerchantInvoiceRef,
		MerchantExpectedRef:    payment.MerchantExpectedRef,
		ExpectedAmountMinor:    payment.ExpectedAmountMinor,
		Currency:               payment.Currency,
		Status:                 string(payment.Status),
		ReconciliationStatus:   string(payment.ReconciliationStatus),
		AmountAllocatedMinor:   payment.AmountAllocatedMinor,
		AmountUnallocatedMinor: payment.AmountUnallocatedMinor,
		DueAt:                  payment.DueAt,
		Version:                payment.Version,
		CreatedAt:              payment.CreatedAt,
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
