package ingestion

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeWebhookStore struct {
	account domain.ProviderAccount
	err     error
}

func (s *fakeWebhookStore) GetProviderAccountByID(context.Context, uuid.UUID) (domain.ProviderAccount, error) {
	if s.err != nil {
		return domain.ProviderAccount{}, s.err
	}
	return s.account, nil
}

func TestWebhookAccept(t *testing.T) {
	accountID := uuid.New()
	orgID := uuid.New()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	body := []byte(`{"event_id":"evt_1","event_type":"payment.succeeded","occurred_at":"2026-12-13T10:00:00Z","provider_transaction_id":"py_1","status":"SUCCEEDED"}`)
	secret := "test-secret-with-at-least-32-characters"
	store := &fakeWebhookStore{account: domain.ProviderAccount{
		ID:             accountID,
		OrganizationID: orgID,
		ProviderCode:   "alpha",
		Status:         domain.ProviderAccountStatusActive,
	}}
	eventStore := newFakeEventStore()
	service := NewWebhookService(store, NewEventService(eventStore), map[string]string{"alpha": secret}, 1<<20)
	service.now = func() time.Time { return now }

	result, err := service.Accept(context.Background(), WebhookInput{
		ProviderCode:      "alpha",
		ProviderAccountID: accountID,
		Timestamp:         timestamp,
		Signature:         SignWebhook(secret, "alpha", accountID, timestamp, body),
		Body:              body,
	})
	if err != nil {
		t.Fatalf("Accept() error = %v", err)
	}
	if result.EventID == uuid.Nil || result.Duplicate {
		t.Errorf("result = %+v", result)
	}

	duplicate, err := service.Accept(context.Background(), WebhookInput{
		ProviderCode:      "alpha",
		ProviderAccountID: accountID,
		Timestamp:         timestamp,
		Signature:         SignWebhook(secret, "alpha", accountID, timestamp, body),
		Body:              body,
	})
	if err != nil {
		t.Fatalf("Accept(duplicate) error = %v", err)
	}
	if !duplicate.Duplicate || duplicate.EventID != result.EventID {
		t.Errorf("duplicate = %+v, want %s", duplicate, result.EventID)
	}
}

func TestWebhookRejectsInvalidInput(t *testing.T) {
	accountID := uuid.New()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	body := []byte(`{"event_id":"evt_1","event_type":"payment.succeeded","occurred_at":"2026-12-13T10:00:00Z"}`)
	secret := "test-secret-with-at-least-32-characters"
	store := &fakeWebhookStore{account: domain.ProviderAccount{
		ID:             accountID,
		OrganizationID: uuid.New(),
		ProviderCode:   "alpha",
		Status:         domain.ProviderAccountStatusActive,
	}}
	service := NewWebhookService(store, NewEventService(newFakeEventStore()), map[string]string{"alpha": secret}, 1<<20)
	service.now = func() time.Time { return now }

	tests := []struct {
		name  string
		input WebhookInput
		want  error
	}{
		{
			name:  "invalid signature",
			input: WebhookInput{ProviderCode: "alpha", ProviderAccountID: accountID, Timestamp: timestamp, Signature: "sha256=bad", Body: body},
			want:  ErrWebhookSignature,
		},
		{
			name:  "provider code mismatch",
			input: WebhookInput{ProviderCode: "beta", ProviderAccountID: accountID, Timestamp: timestamp, Signature: SignWebhook(secret, "beta", accountID, timestamp, body), Body: body},
			want:  ErrWebhookRejected,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Accept(context.Background(), test.input)
			if !errors.Is(err, test.want) {
				t.Errorf("error = %v, want %v", err, test.want)
			}
			if err != nil && strings.Contains(err.Error(), secret) {
				t.Errorf("error leaks webhook secret: %v", err)
			}
		})
	}
}

func TestWebhookPayloadTooLarge(t *testing.T) {
	accountID := uuid.New()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	store := &fakeWebhookStore{account: domain.ProviderAccount{
		ID:             accountID,
		OrganizationID: uuid.New(),
		ProviderCode:   "alpha",
		Status:         domain.ProviderAccountStatusActive,
	}}
	service := NewWebhookService(store, NewEventService(newFakeEventStore()), map[string]string{"alpha": "test-secret-with-at-least-32-characters"}, 4)
	service.now = func() time.Time { return now }
	_, err := service.Accept(context.Background(), WebhookInput{
		ProviderCode:      "alpha",
		ProviderAccountID: accountID,
		Timestamp:         strconv.FormatInt(now.Unix(), 10),
		Signature:         "sha256=bad",
		Body:              []byte(`{"event_id":"evt_1"}`),
	})
	if !errors.Is(err, ErrWebhookPayloadTooLarge) {
		t.Errorf("error = %v, want ErrWebhookPayloadTooLarge", err)
	}
}

func TestWebhookSecretMissing(t *testing.T) {
	accountID := uuid.New()
	store := &fakeWebhookStore{account: domain.ProviderAccount{
		ID:             accountID,
		OrganizationID: uuid.New(),
		ProviderCode:   "alpha",
		Status:         domain.ProviderAccountStatusActive,
	}}
	service := NewWebhookService(store, NewEventService(newFakeEventStore()), nil, 1<<20)
	_, err := service.Accept(context.Background(), WebhookInput{
		ProviderCode:      "alpha",
		ProviderAccountID: accountID,
		Timestamp:         strconv.FormatInt(time.Now().Unix(), 10),
		Signature:         "sha256=bad",
		Body:              []byte(`{}`),
	})
	if !errors.Is(err, ErrWebhookSecretMissing) {
		t.Errorf("error = %v, want ErrWebhookSecretMissing", err)
	}
}

func TestWebhookRejectsUnknownAccount(t *testing.T) {
	store := &fakeWebhookStore{err: repository.ErrNotFound}
	service := NewWebhookService(store, NewEventService(newFakeEventStore()), nil, 1<<20)
	_, err := service.Accept(context.Background(), WebhookInput{
		ProviderCode:      "alpha",
		ProviderAccountID: uuid.New(),
		Timestamp:         strconv.FormatInt(time.Now().Unix(), 10),
		Signature:         "sha256=bad",
		Body:              []byte(`{}`),
	})
	if !errors.Is(err, ErrWebhookRejected) {
		t.Errorf("error = %v, want ErrWebhookRejected", err)
	}
}

func TestWebhookWithoutEventIDUsesHash(t *testing.T) {
	accountID := uuid.New()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	body := []byte(`{"event_type":"payment.succeeded","occurred_at":"2026-12-13T10:00:00Z","provider_transaction_id":"py_1","status":"SUCCEEDED"}`)
	secret := "test-secret-with-at-least-32-characters"
	store := &fakeWebhookStore{account: domain.ProviderAccount{
		ID:             accountID,
		OrganizationID: uuid.New(),
		ProviderCode:   "alpha",
		Status:         domain.ProviderAccountStatusActive,
	}}
	eventStore := newFakeEventStore()
	service := NewWebhookService(store, NewEventService(eventStore), map[string]string{"alpha": secret}, 1<<20)
	service.now = func() time.Time { return now }
	input := WebhookInput{
		ProviderCode:      "alpha",
		ProviderAccountID: accountID,
		Timestamp:         timestamp,
		Signature:         SignWebhook(secret, "alpha", accountID, timestamp, body),
		Body:              body,
	}
	first, err := service.Accept(context.Background(), input)
	if err != nil {
		t.Fatalf("Accept() error = %v", err)
	}
	if len(eventStore.events) != 1 {
		t.Fatalf("events = %d, want 1", len(eventStore.events))
	}
	for key := range eventStore.events {
		if key == "" {
			t.Error("dedup key is empty")
		}
	}
	second, err := service.Accept(context.Background(), input)
	if err != nil {
		t.Fatalf("Accept(second) error = %v", err)
	}
	if !second.Duplicate || second.EventID != first.EventID {
		t.Errorf("second = %+v, want duplicate %s", second, first.EventID)
	}
}
