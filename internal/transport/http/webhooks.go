package httpserver

import (
	"context"
	"errors"
	"io"
	"log/slog"
	stdhttp "net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/ingestion"
)

type WebhookService interface {
	MaxBytes() int64
	Accept(ctx context.Context, input ingestion.WebhookInput) (ingestion.WebhookResult, error)
}

type webhookResponse struct {
	EventID   uuid.UUID `json:"event_id"`
	Status    string    `json:"status"`
	Duplicate bool      `json:"duplicate"`
}

func handleWebhook(service WebhookService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		providerAccountID, err := uuid.Parse(c.Param("provider_account_id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
			return
		}

		maxBytes := service.MaxBytes()
		if maxBytes < 1 {
			maxBytes = 1 << 20
		}
		c.Request.Body = stdhttp.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			var tooLarge *stdhttp.MaxBytesError
			if errors.As(err, &tooLarge) {
				AbortPayloadTooLarge(c)
				return
			}
			logger.Error("read webhook body failed", "error", err, "request_id", RequestID(c))
			AbortInternal(c)
			return
		}

		result, err := service.Accept(c.Request.Context(), ingestion.WebhookInput{
			ProviderCode:      c.Param("provider_code"),
			ProviderAccountID: providerAccountID,
			Timestamp:         c.GetHeader(ingestion.WebhookTimestampHeader),
			Signature:         c.GetHeader(ingestion.WebhookSignatureHeader),
			Body:              body,
		})
		switch {
		case errors.Is(err, ingestion.ErrWebhookSignature), errors.Is(err, ingestion.ErrWebhookTimestamp), errors.Is(err, ingestion.ErrWebhookRejected):
			Abort(c, stdhttp.StatusUnauthorized, CodeUnauthorized, "invalid webhook signature")
		case errors.Is(err, ingestion.ErrWebhookSecretMissing):
			AbortUnavailable(c, "webhook signature is not configured")
		case errors.Is(err, ingestion.ErrWebhookPayloadTooLarge):
			AbortPayloadTooLarge(c)
		case errors.Is(err, ingestion.ErrWebhookPayload):
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be a valid webhook payload"}})
		case err != nil:
			logger.Error("accept webhook failed", "error", err, "request_id", RequestID(c))
			AbortInternal(c)
		default:
			c.JSON(stdhttp.StatusAccepted, webhookResponse{
				EventID:   result.EventID,
				Status:    "received",
				Duplicate: result.Duplicate,
			})
		}
	}
}
