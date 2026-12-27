package ingestion

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeSyncStore struct {
	account      domain.ProviderAccount
	transactions []domain.ProviderTransaction
	outbox       []repository.CreateOutboxEventParams
}

func (s *fakeSyncStore) GetProviderAccount(context.Context, repository.Tenant, uuid.UUID) (domain.ProviderAccount, error) {
	return s.account, nil
}

func (s *fakeSyncStore) CreateOutboxEvent(_ context.Context, params repository.CreateOutboxEventParams) (domain.OutboxEvent, error) {
	s.outbox = append(s.outbox, params)
	return domain.OutboxEvent{ID: uuid.New(), EventType: params.EventType}, nil
}

func (s *fakeSyncStore) ListProviderTransactionsByAccount(context.Context, repository.Tenant, uuid.UUID) ([]domain.ProviderTransaction, error) {
	return s.transactions, nil
}

func TestProviderSyncQueue(t *testing.T) {
	accountID := uuid.New()
	orgID := uuid.New()
	store := &fakeSyncStore{account: domain.ProviderAccount{
		ID:             accountID,
		OrganizationID: orgID,
		ProviderCode:   "alpha",
		Status:         domain.ProviderAccountStatusActive,
	}}
	tenant, err := repository.NewTenant(orgID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	service := NewProviderSyncService(store)
	syncID, err := service.Queue(context.Background(), tenant, accountID)
	if err != nil {
		t.Fatalf("Queue() error = %v", err)
	}
	if syncID == uuid.Nil {
		t.Error("sync ID is nil")
	}
	if len(store.outbox) != 1 || store.outbox[0].EventType != "provider.sync.requested" {
		t.Errorf("outbox = %+v", store.outbox)
	}
}

func TestProviderSyncProcessIdempotent(t *testing.T) {
	accountID := uuid.New()
	orgID := uuid.New()
	transaction := domain.ProviderTransaction{
		ID:                    uuid.New(),
		ProviderAccountID:     accountID,
		ProviderTransactionID: "py_1",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC),
	}
	store := &fakeSyncStore{
		account: domain.ProviderAccount{
			ID:             accountID,
			OrganizationID: orgID,
			ProviderCode:   "beta",
			Status:         domain.ProviderAccountStatusActive,
		},
		transactions: []domain.ProviderTransaction{transaction},
	}
	eventStore := newFakeEventStore()
	eventStore.transaction = transaction
	processor := NewProviderSyncProcessor(store, NewEventService(eventStore))
	tenant, err := repository.NewTenant(orgID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	if err := processor.Process(context.Background(), tenant, accountID); err != nil {
		t.Fatalf("Process() error = %v", err)
	}
	if len(eventStore.events) != 1 {
		t.Fatalf("events = %d, want 1", len(eventStore.events))
	}
	if err := processor.Process(context.Background(), tenant, accountID); err != nil {
		t.Fatalf("Process(second) error = %v", err)
	}
	if len(eventStore.events) != 1 {
		t.Errorf("events after second sync = %d, want 1", len(eventStore.events))
	}
	for _, event := range eventStore.events {
		if event.ProcessingStatus != domain.EventProcessingStatusProcessed {
			t.Errorf("event status = %q, want processed", event.ProcessingStatus)
		}
	}
}
