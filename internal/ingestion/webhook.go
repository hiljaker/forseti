package ingestion

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var (
	ErrWebhookRejected        = errors.New("ingestion: webhook rejected")
	ErrWebhookPayloadTooLarge = errors.New("ingestion: webhook payload too large")
)

type WebhookStore interface {
	GetProviderAccountByID(ctx context.Context, accountID uuid.UUID) (domain.ProviderAccount, error)
}

type WebhookService struct {
	store    WebhookStore
	events   *EventService
	secrets  map[string]string
	maxBytes int64
	now      func() time.Time
}

func NewWebhookService(store WebhookStore, events *EventService, secrets map[string]string, maxBytes int64) *WebhookService {
	if maxBytes < 1 {
		maxBytes = 1 << 20
	}
	return &WebhookService{
		store:    store,
		events:   events,
		secrets:  secrets,
		maxBytes: maxBytes,
		now:      time.Now,
	}
}

type WebhookInput struct {
	ProviderCode      string
	ProviderAccountID uuid.UUID
	Timestamp         string
	Signature         string
	Body              []byte
}

type WebhookResult struct {
	EventID   uuid.UUID
	Duplicate bool
}

type webhookPayload struct {
	EventID               string    `json:"event_id"`
	EventType             string    `json:"event_type"`
	OccurredAt            time.Time `json:"occurred_at"`
	ProviderTransactionID string    `json:"provider_transaction_id"`
	Status                string    `json:"status"`
}

func (s *WebhookService) MaxBytes() int64 {
	return s.maxBytes
}

func (s *WebhookService) Accept(ctx context.Context, input WebhookInput) (WebhookResult, error) {
	if int64(len(input.Body)) > s.maxBytes {
		return WebhookResult{}, ErrWebhookPayloadTooLarge
	}
	account, err := s.store.GetProviderAccountByID(ctx, input.ProviderAccountID)
	if errors.Is(err, repository.ErrNotFound) {
		return WebhookResult{}, ErrWebhookRejected
	}
	if err != nil {
		return WebhookResult{}, err
	}
	providerCode := strings.ToLower(strings.TrimSpace(input.ProviderCode))
	if account.Status != domain.ProviderAccountStatusActive || strings.ToLower(strings.TrimSpace(account.ProviderCode)) != providerCode {
		return WebhookResult{}, ErrWebhookRejected
	}
	secret := strings.TrimSpace(s.secrets[providerCode])
	if secret == "" {
		return WebhookResult{}, ErrWebhookSecretMissing
	}
	if err := VerifyWebhook(secret, providerCode, account.ID, input.Timestamp, input.Signature, input.Body, s.now()); err != nil {
		return WebhookResult{}, err
	}

	var payload webhookPayload
	if err := json.Unmarshal(input.Body, &payload); err != nil {
		return WebhookResult{}, ErrWebhookPayload
	}
	tenant, err := repository.NewTenant(account.OrganizationID)
	if err != nil {
		return WebhookResult{}, err
	}
	result, err := s.events.AcceptEvent(ctx, tenant, ProcessEventInput{
		ProviderAccountID:     account.ID,
		ProviderCode:          account.ProviderCode,
		ProviderEventID:       payload.EventID,
		EventType:             payload.EventType,
		ProviderTransactionID: payload.ProviderTransactionID,
		StatusRaw:             payload.Status,
		Payload:               input.Body,
		SignatureValid:        true,
		OccurredAt:            payload.OccurredAt,
	})
	if err != nil {
		return WebhookResult{}, err
	}
	return WebhookResult(result), nil
}
