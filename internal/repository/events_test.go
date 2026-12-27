package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestProviderEventDedupAndProcessing(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Event Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		ExpectedAmountMinor: 1000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}
	attempt, err := repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenant,
		ExpectedPaymentID:    expected.ID,
		AttemptRef:           "attempt-event",
		PaymentMethod:        "va",
		RequestedAmountMinor: 1000,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("CreatePaymentAttempt() error = %v", err)
	}
	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		PaymentAttemptID:      &attempt.ID,
		ProviderTransactionID: "event-tx",
		AmountMinor:           1000,
		Currency:              "IDR",
		StatusRaw:             "PENDING",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}

	occurredAt := time.Now().UTC()
	event, created, err := repo.CreateProviderEventIfAbsent(ctx, repository.CreateProviderEventIfAbsentParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		ProviderEventID:   "evt-1",
		EventType:         "payment.succeeded",
		Payload:           []byte(`{"status":"SUCCEEDED"}`),
		OccurredAt:        occurredAt,
		DedupKey:          "dedup-event-1",
	})
	if err != nil {
		t.Fatalf("CreateProviderEventIfAbsent() error = %v", err)
	}
	if !created {
		t.Error("created = false, want true")
	}

	duplicate, created, err := repo.CreateProviderEventIfAbsent(ctx, repository.CreateProviderEventIfAbsentParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		ProviderEventID:   "evt-1",
		EventType:         "payment.succeeded",
		Payload:           []byte(`{"status":"SUCCEEDED"}`),
		OccurredAt:        occurredAt,
		DedupKey:          "dedup-event-1",
	})
	if err != nil {
		t.Fatalf("CreateProviderEventIfAbsent(duplicate) error = %v", err)
	}
	if created {
		t.Error("duplicate created = true, want false")
	}
	if duplicate.ID != event.ID {
		t.Errorf("duplicate id = %s, want %s", duplicate.ID, event.ID)
	}

	incremented, err := repo.IncrementProviderEventDelivery(ctx, tenant, event.ID)
	if err != nil {
		t.Fatalf("IncrementProviderEventDelivery() error = %v", err)
	}
	if incremented.DeliveryCount != 2 {
		t.Errorf("delivery count = %d, want 2", incremented.DeliveryCount)
	}

	locked, err := repo.LockProviderTransaction(ctx, tenant, transaction.ID)
	if err != nil {
		t.Fatalf("LockProviderTransaction() error = %v", err)
	}
	if locked.ID != transaction.ID {
		t.Errorf("locked id = %s, want %s", locked.ID, transaction.ID)
	}

	updated, err := repo.UpdateProviderTransactionStatus(ctx, repository.UpdateProviderTransactionStatusParams{
		Tenant:              tenant,
		ID:                  transaction.ID,
		StatusRaw:           "SUCCEEDED",
		AuthorizationStatus: domain.AuthorizationStatusNotRequired,
		CaptureStatus:       domain.CaptureStatusCaptured,
		SettlementStatus:    domain.SettlementStatusNotSettled,
		LastEventOccurredAt: occurredAt,
	})
	if err != nil {
		t.Fatalf("UpdateProviderTransactionStatus() error = %v", err)
	}
	if updated.CaptureStatus != domain.CaptureStatusCaptured {
		t.Errorf("capture = %q, want captured", updated.CaptureStatus)
	}
	if updated.Version != 2 {
		t.Errorf("version = %d, want 2", updated.Version)
	}

	processed, err := repo.UpdateProviderEventProcessing(ctx, repository.UpdateProviderEventProcessingParams{
		Tenant:          tenant,
		ID:              event.ID,
		Status:          domain.EventProcessingStatusQuarantined,
		ProcessingError: "conflict",
	})
	if err != nil {
		t.Fatalf("UpdateProviderEventProcessing() error = %v", err)
	}
	if processed.ProcessingStatus != domain.EventProcessingStatusQuarantined {
		t.Errorf("status = %q, want quarantined", processed.ProcessingStatus)
	}
	if processed.ProcessingError != "conflict" {
		t.Errorf("processing error = %q", processed.ProcessingError)
	}
}

func TestAcceptProviderEventAndOutbox(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Webhook Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	occurredAt := time.Now().UTC()
	params := repository.AcceptProviderEventParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		ProviderEventID:   "evt-webhook-1",
		EventType:         "payment.succeeded",
		Payload:           []byte(`{"status":"SUCCEEDED","provider_transaction_id":"tx-1"}`),
		OccurredAt:        occurredAt,
		DedupKey:          "dedup-webhook-1",
	}
	event, created, err := repo.AcceptProviderEvent(ctx, params)
	if err != nil {
		t.Fatalf("AcceptProviderEvent() error = %v", err)
	}
	if !created {
		t.Fatal("created = false, want true")
	}

	var outboxCount int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE aggregate_id = $1 AND event_type = 'webhook.received'`, event.ID).Scan(&outboxCount); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if outboxCount != 1 {
		t.Errorf("outbox count = %d, want 1", outboxCount)
	}

	duplicate, created, err := repo.AcceptProviderEvent(ctx, params)
	if err != nil {
		t.Fatalf("AcceptProviderEvent(duplicate) error = %v", err)
	}
	if created || duplicate.ID != event.ID {
		t.Errorf("duplicate = %+v created=%v", duplicate, created)
	}
	if duplicate.DeliveryCount != 2 {
		t.Errorf("delivery count = %d, want 2", duplicate.DeliveryCount)
	}
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM outbox_events WHERE aggregate_id = $1`, event.ID).Scan(&outboxCount); err != nil {
		t.Fatalf("query outbox after duplicate: %v", err)
	}
	if outboxCount != 1 {
		t.Errorf("outbox count after duplicate = %d, want 1", outboxCount)
	}
}
