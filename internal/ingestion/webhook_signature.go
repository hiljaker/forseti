package ingestion

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	WebhookTimestampHeader = "X-Forsetti-Timestamp"
	WebhookSignatureHeader = "X-Forsetti-Signature"
	webhookTolerance       = 5 * time.Minute
)

var (
	ErrWebhookSignature     = errors.New("ingestion: invalid webhook signature")
	ErrWebhookTimestamp     = errors.New("ingestion: webhook timestamp outside tolerance")
	ErrWebhookSecretMissing = errors.New("ingestion: webhook secret is not configured")
	ErrWebhookPayload       = errors.New("ingestion: invalid webhook payload")
)

func SignWebhook(secret, providerCode string, providerAccountID uuid.UUID, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(webhookCanonical(providerCode, providerAccountID, timestamp, body))
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func VerifyWebhook(secret, providerCode string, providerAccountID uuid.UUID, timestamp, signature string, body []byte, now time.Time) error {
	if strings.TrimSpace(secret) == "" {
		return ErrWebhookSecretMissing
	}
	parsedTimestamp, err := strconv.ParseInt(strings.TrimSpace(timestamp), 10, 64)
	if err != nil {
		return ErrWebhookTimestamp
	}
	receivedAt := time.Unix(parsedTimestamp, 0).UTC()
	now = now.UTC()
	if receivedAt.Before(now.Add(-webhookTolerance)) || receivedAt.After(now.Add(webhookTolerance)) {
		return ErrWebhookTimestamp
	}
	expected := SignWebhook(secret, providerCode, providerAccountID, timestamp, body)
	if !hmac.Equal([]byte(expected), []byte(strings.TrimSpace(signature))) {
		return ErrWebhookSignature
	}
	return nil
}

func webhookCanonical(providerCode string, providerAccountID uuid.UUID, timestamp string, body []byte) []byte {
	var builder strings.Builder
	builder.WriteString(strings.ToLower(strings.TrimSpace(providerCode)))
	builder.WriteByte('\n')
	builder.WriteString(providerAccountID.String())
	builder.WriteByte('\n')
	builder.WriteString(strings.TrimSpace(timestamp))
	builder.WriteByte('\n')
	builder.Write(body)
	return []byte(builder.String())
}
