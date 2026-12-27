package ingestion

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ProviderSyncStore interface {
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	CreateOutboxEvent(ctx context.Context, params repository.CreateOutboxEventParams) (domain.OutboxEvent, error)
}

type ProviderSyncService struct {
	store ProviderSyncStore
}

func NewProviderSyncService(store ProviderSyncStore) *ProviderSyncService {
	return &ProviderSyncService{store: store}
}

func (s *ProviderSyncService) Queue(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) (uuid.UUID, error) {
	account, err := s.store.GetProviderAccount(ctx, tenant, providerAccountID)
	if err != nil {
		return uuid.Nil, err
	}
	if account.Status != domain.ProviderAccountStatusActive {
		return uuid.Nil, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "must be active"}}}
	}
	payload, err := json.Marshal(map[string]string{
		"organization_id":     tenant.OrganizationID().String(),
		"provider_account_id": account.ID.String(),
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("marshal provider sync payload: %w", err)
	}
	event, err := s.store.CreateOutboxEvent(ctx, repository.CreateOutboxEventParams{
		Tenant:        tenant,
		AggregateType: "provider_account",
		AggregateID:   account.ID,
		EventType:     "provider.sync.requested",
		Payload:       payload,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return event.ID, nil
}

type ProviderSyncProcessorStore interface {
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	ListProviderTransactionsByAccount(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) ([]domain.ProviderTransaction, error)
}

type ProviderSyncProcessor struct {
	store  ProviderSyncProcessorStore
	events *EventService
}

func NewProviderSyncProcessor(store ProviderSyncProcessorStore, events *EventService) *ProviderSyncProcessor {
	return &ProviderSyncProcessor{store: store, events: events}
}

// Process menjalankan sinkronisasi sintetis deterministik dari transaksi yang
// sudah ada. Event ID stabil sehingga sync berulang tidak membuat event baru.
func (p *ProviderSyncProcessor) Process(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) error {
	account, err := p.store.GetProviderAccount(ctx, tenant, providerAccountID)
	if err != nil {
		return err
	}
	transactions, err := p.store.ListProviderTransactionsByAccount(ctx, tenant, account.ID)
	if err != nil {
		return err
	}
	for _, transaction := range transactions {
		eventID := "sync:" + transaction.ProviderTransactionID
		payload, err := json.Marshal(map[string]string{
			"event_id":                eventID,
			"event_type":              "provider.sync",
			"occurred_at":             transaction.OccurredAt.UTC().Format(time.RFC3339Nano),
			"provider_transaction_id": transaction.ProviderTransactionID,
			"status":                  transaction.StatusRaw,
		})
		if err != nil {
			return fmt.Errorf("marshal provider sync event: %w", err)
		}
		result, err := p.events.acceptEvent(ctx, tenant, ProcessEventInput{
			ProviderAccountID:     account.ID,
			ProviderCode:          account.ProviderCode,
			ProviderEventID:       eventID,
			EventType:             "provider.sync",
			ProviderTransactionID: transaction.ProviderTransactionID,
			StatusRaw:             transaction.StatusRaw,
			Payload:               payload,
			SignatureValid:        true,
			OccurredAt:            transaction.OccurredAt,
			DedupKey:              eventID,
		}, false)
		if err != nil {
			return err
		}
		if _, err := p.events.ProcessAcceptedEvent(ctx, tenant, result.EventID); err != nil {
			return err
		}
	}
	return nil
}
