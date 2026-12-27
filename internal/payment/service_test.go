package payment

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	attempts      map[uuid.UUID]domain.PaymentAttempt
	transactions  map[uuid.UUID]domain.ProviderTransaction
	modifications map[string]domain.Modification
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		attempts:      make(map[uuid.UUID]domain.PaymentAttempt),
		transactions:  make(map[uuid.UUID]domain.ProviderTransaction),
		modifications: make(map[string]domain.Modification),
	}
}

func (s *fakeStore) GetPaymentAttempt(_ context.Context, _ repository.Tenant, id uuid.UUID) (domain.PaymentAttempt, error) {
	attempt, ok := s.attempts[id]
	if !ok {
		return domain.PaymentAttempt{}, repository.ErrNotFound
	}
	return attempt, nil
}

func (s *fakeStore) CreatePaymentAttempt(_ context.Context, params repository.CreatePaymentAttemptParams) (domain.PaymentAttempt, error) {
	attempt := domain.PaymentAttempt{
		ID:                   uuid.New(),
		ExpectedPaymentID:    params.ExpectedPaymentID,
		AttemptRef:           params.AttemptRef,
		ProviderIntentRef:    stringPtr(params.ProviderIntentRef),
		PaymentMethod:        params.PaymentMethod,
		RequestedAmountMinor: params.RequestedAmountMinor,
		Currency:             params.Currency,
		Status:               params.Status,
		RetryOfAttemptID:     params.RetryOfAttemptID,
		CompletedAt:          params.CompletedAt,
	}
	s.attempts[attempt.ID] = attempt
	return attempt, nil
}

func (s *fakeStore) UpdatePaymentAttemptStatus(_ context.Context, params repository.UpdatePaymentAttemptStatusParams) (domain.PaymentAttempt, error) {
	attempt, ok := s.attempts[params.ID]
	if !ok {
		return domain.PaymentAttempt{}, repository.ErrNotFound
	}
	if attempt.Status != domain.PaymentAttemptStatusInitiated && attempt.Status != domain.PaymentAttemptStatusPending {
		return domain.PaymentAttempt{}, repository.ErrConflict
	}
	attempt.Status = params.Status
	attempt.CompletedAt = params.CompletedAt
	s.attempts[attempt.ID] = attempt
	return attempt, nil
}

func (s *fakeStore) GetProviderTransaction(_ context.Context, _ repository.Tenant, id uuid.UUID) (domain.ProviderTransaction, error) {
	transaction, ok := s.transactions[id]
	if !ok {
		return domain.ProviderTransaction{}, repository.ErrNotFound
	}
	return transaction, nil
}

func (s *fakeStore) CreateModificationIfAbsent(_ context.Context, params repository.CreateModificationParams) (domain.Modification, bool, error) {
	key := params.ProviderAccountID.String() + "|" + params.ProviderModificationID
	if modification, ok := s.modifications[key]; ok {
		return modification, false, nil
	}
	modification := domain.Modification{
		ID:                     uuid.New(),
		ProviderAccountID:      params.ProviderAccountID,
		ProviderTransactionID:  params.ProviderTransactionID,
		ProviderModificationID: params.ProviderModificationID,
		Type:                   params.Type,
		AmountMinor:            params.AmountMinor,
		Currency:               params.Currency,
		Status:                 params.Status,
		OccurredAt:             params.OccurredAt,
		OriginalReference:      stringPtr(params.OriginalReference),
		RawSourceID:            params.RawSourceID,
	}
	s.modifications[key] = modification
	return modification, true, nil
}

func TestRetryAttempt(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)
	tenant := testTenant(t)
	expectedID := uuid.New()
	failed, err := service.CreateAttempt(context.Background(), tenant, CreateAttemptInput{
		ExpectedPaymentID:    expectedID,
		AttemptRef:           "attempt-1",
		PaymentMethod:        "va",
		RequestedAmountMinor: 1000,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("CreateAttempt() error = %v", err)
	}
	failed, err = service.CompleteAttempt(context.Background(), tenant, failed.ID, domain.PaymentAttemptStatusFailed, time.Time{})
	if err != nil {
		t.Fatalf("CompleteAttempt(failed) error = %v", err)
	}

	retry, err := service.RetryAttempt(context.Background(), tenant, RetryAttemptInput{
		PreviousAttemptID:    failed.ID,
		AttemptRef:           "attempt-2",
		PaymentMethod:        "qris",
		RequestedAmountMinor: 1000,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("RetryAttempt() error = %v", err)
	}
	if retry.RetryOfAttemptID == nil || *retry.RetryOfAttemptID != failed.ID {
		t.Errorf("RetryOfAttemptID = %v, want %s", retry.RetryOfAttemptID, failed.ID)
	}
	if retry.ExpectedPaymentID != expectedID {
		t.Errorf("ExpectedPaymentID = %s, want %s", retry.ExpectedPaymentID, expectedID)
	}

	failed.Status = domain.PaymentAttemptStatusSucceeded
	store.attempts[failed.ID] = failed
	if _, err := service.RetryAttempt(context.Background(), tenant, RetryAttemptInput{
		PreviousAttemptID:    failed.ID,
		AttemptRef:           "attempt-3",
		PaymentMethod:        "va",
		RequestedAmountMinor: 1000,
		Currency:             "IDR",
	}); !errors.Is(err, ErrStateConflict) {
		t.Errorf("retry succeeded attempt error = %v, want ErrStateConflict", err)
	}
}

func TestCompleteAttempt(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)
	tenant := testTenant(t)
	attempt := domain.PaymentAttempt{
		ID:                   uuid.New(),
		ExpectedPaymentID:    uuid.New(),
		AttemptRef:           "attempt-1",
		PaymentMethod:        "va",
		RequestedAmountMinor: 1000,
		Currency:             "IDR",
		Status:               domain.PaymentAttemptStatusInitiated,
	}
	store.attempts[attempt.ID] = attempt

	completed, err := service.CompleteAttempt(context.Background(), tenant, attempt.ID, domain.PaymentAttemptStatusFailed, time.Time{})
	if err != nil {
		t.Fatalf("CompleteAttempt() error = %v", err)
	}
	if completed.Status != domain.PaymentAttemptStatusFailed || completed.CompletedAt == nil {
		t.Errorf("completed = %+v", completed)
	}
	idempotent, err := service.CompleteAttempt(context.Background(), tenant, attempt.ID, domain.PaymentAttemptStatusFailed, time.Time{})
	if err != nil {
		t.Fatalf("CompleteAttempt(idempotent) error = %v", err)
	}
	if idempotent.Status != domain.PaymentAttemptStatusFailed {
		t.Errorf("idempotent status = %q", idempotent.Status)
	}
	if _, err := service.CompleteAttempt(context.Background(), tenant, attempt.ID, domain.PaymentAttemptStatusSucceeded, time.Time{}); !errors.Is(err, ErrStateConflict) {
		t.Errorf("conflicting status error = %v, want ErrStateConflict", err)
	}
}

func TestRecordModification(t *testing.T) {
	store := newFakeStore()
	service := NewService(store)
	tenant := testTenant(t)
	accountID := uuid.New()
	transaction := domain.ProviderTransaction{
		ID:                    uuid.New(),
		ProviderAccountID:     accountID,
		ProviderTransactionID: "py_1",
		AmountMinor:           1000,
		Currency:              "IDR",
	}
	store.transactions[transaction.ID] = transaction
	input := RecordModificationInput{
		ProviderAccountID:      accountID,
		ProviderTransactionID:  transaction.ID,
		ProviderModificationID: "rf_1",
		Type:                   domain.ModificationTypeRefund,
		AmountMinor:            500,
		Currency:               "idr",
		Status:                 domain.ModificationStatusSucceeded,
		OccurredAt:             time.Now().UTC(),
	}
	modification, err := service.RecordModification(context.Background(), tenant, input)
	if err != nil {
		t.Fatalf("RecordModification() error = %v", err)
	}
	if modification.ProviderTransactionID != transaction.ID {
		t.Errorf("ProviderTransactionID = %s, want %s", modification.ProviderTransactionID, transaction.ID)
	}
	if modification.OriginalReference == nil || *modification.OriginalReference != "py_1" {
		t.Errorf("OriginalReference = %v, want py_1", modification.OriginalReference)
	}
	if modification.Currency != "IDR" {
		t.Errorf("Currency = %q, want IDR", modification.Currency)
	}

	duplicate, err := service.RecordModification(context.Background(), tenant, input)
	if err != nil {
		t.Fatalf("RecordModification(duplicate) error = %v", err)
	}
	if duplicate.ID != modification.ID {
		t.Errorf("duplicate ID = %s, want %s", duplicate.ID, modification.ID)
	}

	input.ProviderAccountID = uuid.New()
	if _, err := service.RecordModification(context.Background(), tenant, input); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("cross-account error = %v, want ErrNotFound", err)
	}

	input = RecordModificationInput{
		ProviderAccountID:      accountID,
		ProviderTransactionID:  transaction.ID,
		ProviderModificationID: "rf_currency",
		Type:                   domain.ModificationTypeRefund,
		AmountMinor:            500,
		Currency:               "USD",
		Status:                 domain.ModificationStatusSucceeded,
		OccurredAt:             time.Now().UTC(),
	}
	var validation *ValidationError
	if _, err := service.RecordModification(context.Background(), tenant, input); !errors.As(err, &validation) {
		t.Errorf("currency mismatch error = %v, want ValidationError", err)
	}
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func stringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
