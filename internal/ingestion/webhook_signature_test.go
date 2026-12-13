package ingestion

import (
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestVerifyWebhook(t *testing.T) {
	secret := "test-secret-with-at-least-32-characters"
	accountID := uuid.New()
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	timestamp := strconv.FormatInt(now.Unix(), 10)
	body := []byte(`{"event_id":"evt_1"}`)
	signature := SignWebhook(secret, "alpha", accountID, timestamp, body)

	if err := VerifyWebhook(secret, "alpha", accountID, timestamp, signature, body, now); err != nil {
		t.Fatalf("VerifyWebhook() error = %v", err)
	}
	if err := VerifyWebhook(secret, "alpha", accountID, timestamp, signature, []byte(`{"event_id":"evt_2"}`), now); !errors.Is(err, ErrWebhookSignature) {
		t.Errorf("tampered body error = %v, want ErrWebhookSignature", err)
	}
	if err := VerifyWebhook("wrong-secret-with-at-least-32-characters", "alpha", accountID, timestamp, signature, body, now); !errors.Is(err, ErrWebhookSignature) {
		t.Errorf("wrong secret error = %v, want ErrWebhookSignature", err)
	}
	if err := VerifyWebhook(secret, "alpha", accountID, timestamp, signature, body, now.Add(10*time.Minute)); !errors.Is(err, ErrWebhookTimestamp) {
		t.Errorf("stale timestamp error = %v, want ErrWebhookTimestamp", err)
	}
	if err := VerifyWebhook("", "alpha", accountID, timestamp, signature, body, now); !errors.Is(err, ErrWebhookSecretMissing) {
		t.Errorf("missing secret error = %v, want ErrWebhookSecretMissing", err)
	}
}
