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

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/normalization"
	"github.com/hiljaker/forsetti/internal/payment"
	"github.com/hiljaker/forsetti/internal/repository"
)

type EventStore interface {
	AcceptProviderEvent(ctx context.Context, params repository.AcceptProviderEventParams) (domain.ProviderEvent, bool, error)
	GetProviderEventByID(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID) (domain.ProviderEvent, error)
	GetProviderAccountByID(ctx context.Context, accountID uuid.UUID) (domain.ProviderAccount, error)
	GetProviderTransactionByExternalID(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, externalID string) (domain.ProviderTransaction, error)
	LockProviderTransaction(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ProviderTransaction, error)
	UpdateProviderTransactionStatus(ctx context.Context, params repository.UpdateProviderTransactionStatusParams) (domain.ProviderTransaction, error)
	UpdateProviderEventProcessing(ctx context.Context, params repository.UpdateProviderEventProcessingParams) (domain.ProviderEvent, error)
}

type ModificationRecorder interface {
	RecordModification(ctx context.Context, tenant repository.Tenant, input payment.RecordModificationInput) (domain.Modification, error)
}

type SettlementFeeApplier interface {
	ApplyFeeAtSettlement(ctx context.Context, tenant repository.Tenant, providerAccountID, providerTransactionID uuid.UUID, grossMinor int64, currency string, occurredAt time.Time) error
}

type EventService struct {
	store         EventStore
	modifications ModificationRecorder
	fees          SettlementFeeApplier
}

func NewEventService(store EventStore, recorders ...ModificationRecorder) *EventService {
	service := &EventService{store: store}
	if len(recorders) > 0 {
		service.modifications = recorders[0]
	}
	return service
}

func (s *EventService) SetSettlementFeeApplier(applier SettlementFeeApplier) {
	s.fees = applier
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
	Modification          *ModificationInput
}

type ModificationInput struct {
	ProviderModificationID string                    `json:"provider_modification_id"`
	Type                   domain.ModificationType   `json:"type"`
	AmountMinor            int64                     `json:"amount_minor"`
	Currency               string                    `json:"currency"`
	Status                 domain.ModificationStatus `json:"status"`
	OccurredAt             time.Time                 `json:"occurred_at"`
	OriginalReference      string                    `json:"original_reference"`
}

type EventAcceptResult struct {
	EventID   uuid.UUID
	Duplicate bool
}

type ProcessEventResult struct {
	EventID     uuid.UUID
	Duplicate   bool
	Quarantined bool
	Applied     bool
}

// AcceptEvent memvalidasi, menghitung dedup key, lalu menyimpan event dan
// outbox publish dalam satu transaksi. Pemrosesan status dilakukan terpisah
// oleh ProcessAcceptedEvent agar handler webhook bisa merespons cepat.
func (s *EventService) AcceptEvent(ctx context.Context, tenant repository.Tenant, input ProcessEventInput) (EventAcceptResult, error) {
	return s.acceptEvent(ctx, tenant, input, true)
}

func (s *EventService) acceptEvent(ctx context.Context, tenant repository.Tenant, input ProcessEventInput, enqueue bool) (EventAcceptResult, error) {
	if err := validateProcessEventInput(input); err != nil {
		return EventAcceptResult{}, err
	}
	if len(input.Payload) == 0 {
		input.Payload = json.RawMessage(`{}`)
	}
	dedupKey := strings.TrimSpace(input.DedupKey)
	if dedupKey == "" {
		// Dedup key dihitung dari payload asli sebelum redaksi agar dua event
		// dengan PII berbeda tidak dianggap duplikat.
		dedupKey = fallbackDedupKey(input)
	}
	payload := RedactPayload(input.Payload)

	event, created, err := s.store.AcceptProviderEvent(ctx, repository.AcceptProviderEventParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		ProviderEventID:   strings.TrimSpace(input.ProviderEventID),
		EventType:         strings.TrimSpace(input.EventType),
		Payload:           payload,
		SignatureValid:    input.SignatureValid,
		OccurredAt:        input.OccurredAt.UTC(),
		DedupKey:          dedupKey,
		SkipOutbox:        !enqueue,
	})
	if err != nil {
		return EventAcceptResult{}, err
	}
	return EventAcceptResult{EventID: event.ID, Duplicate: !created}, nil
}

// ProcessEvent adalah convenience untuk caller yang ingin accept dan apply
// dalam satu panggilan. Worker memakai AcceptEvent + ProcessAcceptedEvent.
func (s *EventService) ProcessEvent(ctx context.Context, tenant repository.Tenant, input ProcessEventInput) (ProcessEventResult, error) {
	accepted, err := s.AcceptEvent(ctx, tenant, input)
	if err != nil {
		return ProcessEventResult{}, err
	}
	if accepted.Duplicate {
		return ProcessEventResult{EventID: accepted.EventID, Duplicate: true}, nil
	}
	return s.applyEvent(ctx, tenant, accepted.EventID, input)
}

// ProcessAcceptedEventID adalah adapter worker yang hanya membutuhkan error.
func (s *EventService) ProcessAcceptedEventID(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID) error {
	_, err := s.ProcessAcceptedEvent(ctx, tenant, eventID)
	return err
}

// ProcessAcceptedEvent memuat event yang sudah tersimpan, lalu menerapkan
// status ke provider transaction. Event yang sudah final tidak diproses ulang.
func (s *EventService) ProcessAcceptedEvent(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID) (ProcessEventResult, error) {
	event, err := s.store.GetProviderEventByID(ctx, tenant, eventID)
	if errors.Is(err, repository.ErrNotFound) {
		return ProcessEventResult{}, err
	}
	if err != nil {
		return ProcessEventResult{}, err
	}
	if event.ProcessingStatus == domain.EventProcessingStatusProcessed || event.ProcessingStatus == domain.EventProcessingStatusQuarantined {
		return ProcessEventResult{EventID: event.ID}, nil
	}

	account, err := s.store.GetProviderAccountByID(ctx, event.ProviderAccountID)
	if errors.Is(err, repository.ErrNotFound) {
		return s.quarantine(ctx, tenant, event.ID, errors.New("provider account not found"))
	}
	if err != nil {
		return ProcessEventResult{}, err
	}
	if account.Status != domain.ProviderAccountStatusActive {
		return s.quarantine(ctx, tenant, event.ID, errors.New("provider account is inactive"))
	}

	return s.applyEvent(ctx, tenant, event.ID, ProcessEventInput{
		ProviderAccountID:     event.ProviderAccountID,
		ProviderCode:          account.ProviderCode,
		ProviderEventID:       stringValue(event.ProviderEventID),
		EventType:             event.EventType,
		ProviderTransactionID: providerTransactionIDFromPayload(event.Payload),
		StatusRaw:             statusFromPayload(event.Payload),
		Payload:               event.Payload,
		SignatureValid:        event.SignatureValid,
		OccurredAt:            event.OccurredAt,
		DedupKey:              event.DedupKey,
		Modification:          modificationFromPayload(event.Payload),
	})
}

func (s *EventService) applyEvent(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID, input ProcessEventInput) (ProcessEventResult, error) {
	externalID := strings.TrimSpace(input.ProviderTransactionID)
	if externalID == "" {
		return ProcessEventResult{EventID: eventID}, nil
	}
	transaction, err := s.store.GetProviderTransactionByExternalID(ctx, tenant, input.ProviderAccountID, externalID)
	if errors.Is(err, repository.ErrNotFound) {
		return ProcessEventResult{EventID: eventID}, nil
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
			ID:              eventID,
			Status:          domain.EventProcessingStatusProcessed,
			ProcessingError: "OUT_OF_ORDER",
		}); err != nil {
			return ProcessEventResult{}, err
		}
		return ProcessEventResult{EventID: eventID}, nil
	}

	statusRaw := strings.TrimSpace(input.StatusRaw)
	if statusRaw == "" {
		statusRaw = statusFromPayload(input.Payload)
	}
	patch, err := normalization.Map(input.ProviderCode, statusRaw)
	if err != nil {
		return s.quarantine(ctx, tenant, eventID, err)
	}
	current := normalization.Axes{
		Authorization: transaction.AuthorizationStatus,
		Capture:       transaction.CaptureStatus,
		Settlement:    transaction.SettlementStatus,
	}
	next, err := normalization.Apply(current, patch)
	if err != nil {
		return s.quarantine(ctx, tenant, eventID, err)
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
	if next.Settlement == domain.SettlementStatusSettled && s.fees != nil {
		feeAt := input.OccurredAt.UTC()
		if settledAt != nil {
			feeAt = settledAt.UTC()
		}
		if err := s.fees.ApplyFeeAtSettlement(ctx, tenant, transaction.ProviderAccountID, transaction.ID, transaction.AmountMinor, transaction.Currency, feeAt); err != nil {
			return ProcessEventResult{}, err
		}
	}
	if input.Modification != nil && s.modifications != nil {
		if _, err := s.modifications.RecordModification(ctx, tenant, payment.RecordModificationInput{
			ProviderAccountID:      input.ProviderAccountID,
			ProviderTransactionID:  transaction.ID,
			ProviderModificationID: input.Modification.ProviderModificationID,
			Type:                   input.Modification.Type,
			AmountMinor:            input.Modification.AmountMinor,
			Currency:               input.Modification.Currency,
			Status:                 input.Modification.Status,
			OccurredAt:             input.Modification.OccurredAt,
			OriginalReference:      input.Modification.OriginalReference,
		}); err != nil {
			var validation *payment.ValidationError
			if errors.As(err, &validation) {
				return s.quarantine(ctx, tenant, eventID, err)
			}
			return ProcessEventResult{}, err
		}
	}
	if _, err := s.store.UpdateProviderEventProcessing(ctx, repository.UpdateProviderEventProcessingParams{
		Tenant: tenant,
		ID:     eventID,
		Status: domain.EventProcessingStatusProcessed,
	}); err != nil {
		return ProcessEventResult{}, err
	}
	return ProcessEventResult{EventID: eventID, Applied: true}, nil
}

func validateProcessEventInput(input ProcessEventInput) error {
	if input.ProviderAccountID == uuid.Nil {
		return &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "is required"}}}
	}
	if strings.TrimSpace(input.ProviderCode) == "" {
		return &ValidationError{Fields: []FieldError{{Field: "provider_code", Message: "is required"}}}
	}
	if strings.TrimSpace(input.EventType) == "" {
		return &ValidationError{Fields: []FieldError{{Field: "event_type", Message: "is required"}}}
	}
	if input.OccurredAt.IsZero() {
		return &ValidationError{Fields: []FieldError{{Field: "occurred_at", Message: "is required"}}}
	}
	return nil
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
	objectID := strings.TrimSpace(input.ProviderEventID)
	if objectID == "" {
		objectID = strings.TrimSpace(input.ProviderTransactionID)
	}
	if objectID == "" {
		objectID = string(input.Payload)
	}
	value := objectID + "|" + strings.TrimSpace(input.EventType) + "|" + input.OccurredAt.UTC().Format(time.RFC3339Nano)
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func modificationFromPayload(payload json.RawMessage) *ModificationInput {
	var value struct {
		Modification *ModificationInput `json:"modification"`
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return nil
	}
	return value.Modification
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

func providerTransactionIDFromPayload(payload json.RawMessage) string {
	var value struct {
		ProviderTransactionID string `json:"provider_transaction_id"`
	}
	if err := json.Unmarshal(payload, &value); err != nil {
		return ""
	}
	return value.ProviderTransactionID
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
