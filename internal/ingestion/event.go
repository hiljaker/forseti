package ingestion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/normalization"
	"github.com/hiljaker/forseti/internal/repository"
)

type EventStore interface {
	CreateProviderEventIfAbsent(ctx context.Context, params repository.CreateProviderEventIfAbsentParams) (domain.ProviderEvent, bool, error)
	IncrementProviderEventDelivery(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID) (domain.ProviderEvent, error)
	GetProviderTransactionByExternalID(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, externalID string) (domain.ProviderTransaction, error)
	LockProviderTransaction(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ProviderTransaction, error)
	UpdateProviderTransactionStatus(ctx context.Context, params repository.UpdateProviderTransactionStatusParams) (domain.ProviderTransaction, error)
	UpdateProviderEventProcessing(ctx context.Context, params repository.UpdateProviderEventProcessingParams) (domain.ProviderEvent, error)
}

type EventService struct {
	store EventStore
}

func NewEventService(store EventStore) *EventService {
	return &EventService{store: store}
}

type ProcessEventInput struct {
	ProviderAccountID     uuid.UUID
	ProviderCode          string
	ProviderEventID       string
	EventType             string
	ProviderTransactionID string
	StatusRaw             string
	Payload               json.RawMessage
	SignatureValid        bool
	OccurredAt            time.Time
	DedupKey              string
}

type ProcessEventResult struct {
	EventID     uuid.UUID
	Duplicate   bool
	Quarantined bool
	Applied     bool
}

func (s *EventService) ProcessEvent(ctx context.Context, tenant repository.Tenant, input ProcessEventInput) (ProcessEventResult, error) {
	if input.ProviderAccountID == uuid.Nil {
		return ProcessEventResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "is required"}}}
	}
	if strings.TrimSpace(input.ProviderCode) == "" {
		return ProcessEventResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_code", Message: "is required"}}}
	}
	if strings.TrimSpace(input.EventType) == "" {
		return ProcessEventResult{}, &ValidationError{Fields: []FieldError{{Field: "event_type", Message: "is required"}}}
	}
	if input.OccurredAt.IsZero() {
		return ProcessEventResult{}, &ValidationError{Fields: []FieldError{{Field: "occurred_at", Message: "is required"}}}
	}
	if len(input.Payload) == 0 {
		input.Payload = json.RawMessage(`{}`)
	}

	dedupKey := strings.TrimSpace(input.DedupKey)
	if dedupKey == "" {
		dedupKey = fallbackDedupKey(input)
	}

	event, created, err := s.store.CreateProviderEventIfAbsent(ctx, repository.CreateProviderEventIfAbsentParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		ProviderEventID:   strings.TrimSpace(input.ProviderEventID),
		EventType:         strings.TrimSpace(input.EventType),
		Payload:           input.Payload,
		SignatureValid:    input.SignatureValid,
		OccurredAt:        input.OccurredAt.UTC(),
		DedupKey:          dedupKey,
	})
	if err != nil {
		return ProcessEventResult{}, err
	}
	if !created {
		event, err = s.store.IncrementProviderEventDelivery(ctx, tenant, event.ID)
		if err != nil {
			return ProcessEventResult{}, err
		}
		return ProcessEventResult{EventID: event.ID, Duplicate: true}, nil
	}

	externalID := strings.TrimSpace(input.ProviderTransactionID)
	if externalID == "" {
		return ProcessEventResult{EventID: event.ID}, nil
	}
	transaction, err := s.store.GetProviderTransactionByExternalID(ctx, tenant, input.ProviderAccountID, externalID)
	if errors.Is(err, repository.ErrNotFound) {
		return ProcessEventResult{EventID: event.ID}, nil
	}
	if err != nil {
		return ProcessEventResult{}, err
	}
	transaction, err = s.store.LockProviderTransaction(ctx, tenant, transaction.ID)
	if err != nil {
		return ProcessEventResult{}, err
	}

	if transaction.LastEventOccurredAt != nil && input.OccurredAt.Before(*transaction.LastEventOccurredAt) {
		if _, err := s.store.UpdateProviderEventProcessing(ctx, repository.UpdateProviderEventProcessingParams{
			Tenant:          tenant,
			ID:              event.ID,
			Status:          domain.EventProcessingStatusProcessed,
			ProcessingError: "OUT_OF_ORDER",
		}); err != nil {
			return ProcessEventResult{}, err
		}
		return ProcessEventResult{EventID: event.ID}, nil
	}

	statusRaw := strings.TrimSpace(input.StatusRaw)
	if statusRaw == "" {
		statusRaw = statusFromPayload(input.Payload)
	}
	patch, err := normalization.Map(input.ProviderCode, statusRaw)
	if err != nil {
		return s.quarantine(ctx, tenant, event.ID, err)
	}
	current := normalization.Axes{
		Authorization: transaction.AuthorizationStatus,
		Capture:       transaction.CaptureStatus,
		Settlement:    transaction.SettlementStatus,
	}
	next, err := normalization.Apply(current, patch)
	if err != nil {
		return s.quarantine(ctx, tenant, event.ID, err)
	}

	settledAt := transaction.SettledAt
	if next.Settlement == domain.SettlementStatusSettled && settledAt == nil {
		value := input.OccurredAt.UTC()
		settledAt = &value
	}
	if _, err := s.store.UpdateProviderTransactionStatus(ctx, repository.UpdateProviderTransactionStatusParams{
		Tenant:              tenant,
		ID:                  transaction.ID,
		StatusRaw:           statusRaw,
		AuthorizationStatus: next.Authorization,
		CaptureStatus:       next.Capture,
		SettlementStatus:    next.Settlement,
		SettledAt:           settledAt,
		LastEventOccurredAt: input.OccurredAt.UTC(),
	}); err != nil {
		return ProcessEventResult{}, err
	}
	if _, err := s.store.UpdateProviderEventProcessing(ctx, repository.UpdateProviderEventProcessingParams{
		Tenant: tenant,
		ID:     event.ID,
		Status: domain.EventProcessingStatusProcessed,
	}); err != nil {
		return ProcessEventResult{}, err
	}
	return ProcessEventResult{EventID: event.ID, Applied: true}, nil
}

func (s *EventService) quarantine(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID, cause error) (ProcessEventResult, error) {
	if _, err := s.store.UpdateProviderEventProcessing(ctx, repository.UpdateProviderEventProcessingParams{
		Tenant:          tenant,
		ID:              eventID,
		Status:          domain.EventProcessingStatusQuarantined,
		ProcessingError: cause.Error(),
	}); err != nil {
		return ProcessEventResult{}, err
	}
	return ProcessEventResult{EventID: eventID, Quarantined: true}, nil
}

func fallbackDedupKey(input ProcessEventInput) string {
	objectID := strings.TrimSpace(input.ProviderTransactionID)
	if objectID == "" {
		objectID = strings.TrimSpace(input.ProviderEventID)
	}
	if objectID == "" {
		objectID = string(input.Payload)
	}
	value := objectID + "|" + strings.TrimSpace(input.EventType) + "|" + input.OccurredAt.UTC().Format(time.RFC3339Nano)
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func statusFromPayload(payload json.RawMessage) string {
	var value struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return ""
	}
	return value.Status
}
