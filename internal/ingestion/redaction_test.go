package ingestion

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestRedactPayloadRemovesPIIAndKeepsProcessingFields(t *testing.T) {
	payload := json.RawMessage(`{
		"event_id":"evt_pii",
		"event_type":"payment.succeeded",
		"provider_transaction_id":"py_pii",
		"status":"SUCCEEDED",
		"amount_minor":1000000,
		"customer":{
			"name":"Budi Santoso",
			"email":"budi@example.test",
			"phone":"+628123456789",
			"address":"Jl. Contoh 1"
		},
		"payment_methods":[
			{"type":"card","card_number":"4111111111111111","bank_account_number":"1234567890"},
			{"type":"va","virtual_account":"8888888888"}
		],
		"modification":{
			"provider_modification_id":"rf_1",
			"type":"refund",
			"amount_minor":500,
			"currency":"IDR",
			"status":"succeeded",
			"occurred_at":"2026-12-13T10:00:00Z",
			"original_reference":"py_pii"
		}
	}`)

	redacted := RedactPayload(payload)
	text := string(redacted)
	for _, sensitive := range []string{
		"Budi Santoso", "budi@example.test", "+628123456789", "Jl. Contoh 1",
		"4111111111111111", "1234567890",
	} {
		if strings.Contains(text, sensitive) {
			t.Errorf("redacted payload still contains %q: %s", sensitive, text)
		}
	}
	if strings.Count(text, redactedPayloadValue) != 6 {
		t.Errorf("redacted value count = %d, want 6: %s", strings.Count(text, redactedPayloadValue), text)
	}

	var decoded map[string]any
	if err := json.Unmarshal(redacted, &decoded); err != nil {
		t.Fatalf("decode redacted payload: %v", err)
	}
	if decoded["event_id"] != "evt_pii" || decoded["provider_transaction_id"] != "py_pii" || decoded["status"] != "SUCCEEDED" {
		t.Errorf("processing fields changed: %v", decoded)
	}
	if decoded["amount_minor"] != float64(1_000_000) {
		t.Errorf("amount_minor = %v, want 1000000", decoded["amount_minor"])
	}
	modification, ok := decoded["modification"].(map[string]any)
	if !ok || modification["provider_modification_id"] != "rf_1" || modification["original_reference"] != "py_pii" {
		t.Errorf("modification fields changed: %v", decoded["modification"])
	}
	// virtual_account bukan field PII yang diredaksi policy default.
	methods, ok := decoded["payment_methods"].([]any)
	if !ok || len(methods) != 2 {
		t.Fatalf("payment_methods = %v", decoded["payment_methods"])
	}
	second, ok := methods[1].(map[string]any)
	if !ok || second["virtual_account"] != "8888888888" {
		t.Errorf("non-sensitive field changed: %v", methods[1])
	}
}

func TestRedactPayloadHandlesEmptyAndInvalidInput(t *testing.T) {
	for _, input := range []json.RawMessage{nil, json.RawMessage(`   `), json.RawMessage(`not-json`), json.RawMessage(`{"email":`)} {
		redacted := RedactPayload(input)
		if string(redacted) != `{}` {
			t.Errorf("RedactPayload(%q) = %s, want {}", input, redacted)
		}
	}
	if got := string(RedactPayload(json.RawMessage(`"plain"`))); got != `"plain"` {
		t.Errorf("RedactPayload(plain) = %s, want %q", got, `"plain"`)
	}
}

func TestWebhookStoresRedactedPayloadAndStillProcesses(t *testing.T) {
	accountID := uuid.New()
	orgID := uuid.New()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	body := []byte(`{
		"event_id":"evt_redact",
		"event_type":"payment.succeeded",
		"occurred_at":"2026-12-13T10:00:00Z",
		"provider_transaction_id":"py_redact",
		"status":"SUCCEEDED",
		"customer_email":"rahasia@example.test",
		"customer_name":"Rahasia"
	}`)
	secret := "test-secret-with-at-least-32-characters"
	store := &fakeWebhookStore{account: domain.ProviderAccount{
		ID:             accountID,
		OrganizationID: orgID,
		ProviderCode:   "beta",
		Status:         domain.ProviderAccountStatusActive,
	}}
	eventStore := newFakeEventStore()
	eventStore.transaction = domain.ProviderTransaction{
		ID:                    uuid.New(),
		ProviderAccountID:     accountID,
		ProviderTransactionID: "py_redact",
		AmountMinor:           1000,
		Currency:              "IDR",
		StatusRaw:             "PENDING",
		AuthorizationStatus:   domain.AuthorizationStatusNotRequired,
		CaptureStatus:         domain.CaptureStatusNotCaptured,
		SettlementStatus:      domain.SettlementStatusNotSettled,
		OccurredAt:            now,
		Version:               1,
	}
	service := NewWebhookService(store, NewEventService(eventStore), map[string]string{"beta": secret}, 1<<20)
	service.now = func() time.Time { return now }

	result, err := service.Accept(context.Background(), WebhookInput{
		ProviderCode:      "beta",
		ProviderAccountID: accountID,
		Timestamp:         timestamp,
		Signature:         SignWebhook(secret, "beta", accountID, timestamp, body),
		Body:              body,
	})
	if err != nil {
		t.Fatalf("Accept() error = %v", err)
	}
	if len(eventStore.events) != 1 {
		t.Fatalf("events = %d, want 1", len(eventStore.events))
	}
	for _, event := range eventStore.events {
		stored := string(event.Payload)
		for _, sensitive := range []string{"rahasia@example.test", "Rahasia"} {
			if strings.Contains(stored, sensitive) {
				t.Errorf("stored payload still contains %q: %s", sensitive, stored)
			}
		}
		if !strings.Contains(stored, `customer_email":"[REDACTED]"`) || !strings.Contains(stored, `customer_name":"[REDACTED]"`) {
			t.Errorf("stored payload missing redaction marker: %s", stored)
		}
		if !strings.Contains(stored, `"provider_transaction_id":"py_redact"`) {
			t.Errorf("stored payload missing processing field: %s", stored)
		}
	}

	tenant, err := repository.NewTenant(orgID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	processed, err := NewEventService(eventStore).ProcessAcceptedEvent(context.Background(), tenant, result.EventID)
	if err != nil {
		t.Fatalf("ProcessAcceptedEvent() error = %v", err)
	}
	if !processed.Applied {
		t.Errorf("ProcessAcceptedEvent() = %+v, want applied", processed)
	}
}

func TestAcceptEventDedupUsesRawPayloadBeforeRedaction(t *testing.T) {
	store := newFakeEventStore()
	service := NewEventService(store)
	tenant, _ := repository.NewTenant(uuid.New())
	occurredAt := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	input := ProcessEventInput{
		ProviderAccountID: uuid.New(),
		ProviderCode:      "beta",
		EventType:         "payment.succeeded",
		OccurredAt:        occurredAt,
		Payload:           json.RawMessage(`{"customer_email":"first@example.test","status":"PENDING"}`),
	}
	first, err := service.AcceptEvent(context.Background(), tenant, input)
	if err != nil {
		t.Fatalf("AcceptEvent(first) error = %v", err)
	}
	input.Payload = json.RawMessage(`{"customer_email":"second@example.test","status":"PENDING"}`)
	second, err := service.AcceptEvent(context.Background(), tenant, input)
	if err != nil {
		t.Fatalf("AcceptEvent(second) error = %v", err)
	}
	if first.Duplicate || second.Duplicate {
		t.Errorf("first=%+v second=%+v, want both distinct", first, second)
	}
	if len(store.events) != 2 {
		t.Fatalf("stored events = %d, want 2", len(store.events))
	}
	for dedupKey, event := range store.events {
		if strings.Contains(string(event.Payload), "@example.test") {
			t.Errorf("event %s stored email: %s", dedupKey, event.Payload)
		}
	}

	duplicate, err := service.AcceptEvent(context.Background(), tenant, input)
	if err != nil {
		t.Fatalf("AcceptEvent(duplicate) error = %v", err)
	}
	if !duplicate.Duplicate || duplicate.EventID != second.EventID {
		t.Errorf("duplicate = %+v, want duplicate of %s", duplicate, second.EventID)
	}
}
