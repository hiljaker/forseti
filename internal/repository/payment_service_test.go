package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/payment"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestPaymentServiceRetryAndModification(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Payment Service Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		ExpectedAmountMinor: 1000000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}

	service := payment.NewService(repo)
	failed, err := service.CreateAttempt(ctx, tenant, payment.CreateAttemptInput{
		ExpectedPaymentID:    expected.ID,
		AttemptRef:           "attempt-failed",
		PaymentMethod:        "va",
		RequestedAmountMinor: 1000000,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("CreateAttempt() error = %v", err)
	}
	failed, err = service.CompleteAttempt(ctx, tenant, failed.ID, domain.PaymentAttemptStatusFailed, time.Now().UTC())
	if err != nil {
		t.Fatalf("CompleteAttempt(failed) error = %v", err)
	}
	retry, err := service.RetryAttempt(ctx, tenant, payment.RetryAttemptInput{
		PreviousAttemptID:    failed.ID,
		AttemptRef:           "attempt-retry",
		PaymentMethod:        "qris",
		RequestedAmountMinor: 1000000,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("RetryAttempt() error = %v", err)
	}
	if retry.RetryOfAttemptID == nil || *retry.RetryOfAttemptID != failed.ID {
		t.Errorf("RetryOfAttemptID = %v, want %s", retry.RetryOfAttemptID, failed.ID)
	}
	completed, err := service.CompleteAttempt(ctx, tenant, retry.ID, domain.PaymentAttemptStatusSucceeded, time.Now().UTC())
	if err != nil {
		t.Fatalf("CompleteAttempt() error = %v", err)
	}
	if completed.Status != domain.PaymentAttemptStatusSucceeded || completed.CompletedAt == nil {
		t.Errorf("completed = %+v", completed)
	}

	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		PaymentAttemptID:      &retry.ID,
		ProviderTransactionID: "py-service-1",
		AmountMinor:           1000000,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}

	modification, err := service.RecordModification(ctx, tenant, payment.RecordModificationInput{
		ProviderAccountID:      account.ID,
		ProviderTransactionID:  transaction.ID,
		ProviderModificationID: "rf-service-1",
		Type:                   domain.ModificationTypeRefund,
		AmountMinor:            250000,
		Currency:               "IDR",
		Status:                 domain.ModificationStatusSucceeded,
		OccurredAt:             time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("RecordModification() error = %v", err)
	}
	if modification.ProviderTransactionID != transaction.ID {
		t.Errorf("modification transaction = %s, want %s", modification.ProviderTransactionID, transaction.ID)
	}
	duplicate, err := service.RecordModification(ctx, tenant, payment.RecordModificationInput{
		ProviderAccountID:      account.ID,
		ProviderTransactionID:  transaction.ID,
		ProviderModificationID: "rf-service-1",
		Type:                   domain.ModificationTypeRefund,
		AmountMinor:            250000,
		Currency:               "IDR",
		Status:                 domain.ModificationStatusSucceeded,
		OccurredAt:             modification.OccurredAt,
	})
	if err != nil {
		t.Fatalf("RecordModification(duplicate) error = %v", err)
	}
	if duplicate.ID != modification.ID {
		t.Errorf("duplicate modification = %s, want %s", duplicate.ID, modification.ID)
	}

	var modificationCount int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM modifications WHERE provider_transaction_id = $1`, transaction.ID).Scan(&modificationCount); err != nil {
		t.Fatalf("count modifications: %v", err)
	}
	if modificationCount != 1 {
		t.Errorf("modifications = %d, want 1", modificationCount)
	}
	unchanged, err := repo.GetProviderTransaction(ctx, tenant, transaction.ID)
	if err != nil {
		t.Fatalf("GetProviderTransaction() error = %v", err)
	}
	if unchanged.AmountMinor != 1000000 {
		t.Errorf("transaction amount = %d, want 1000000", unchanged.AmountMinor)
	}
}
