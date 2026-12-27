package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/ingestion"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ProviderSyncService interface {
	Queue(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) (uuid.UUID, error)
}

type providerSyncRequest struct {
	ProviderAccountID string `json:"provider_account_id"`
}

func handleProviderSync(service ProviderSyncService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		var request providerSyncRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		providerAccountID, err := uuid.Parse(strings.TrimSpace(request.ProviderAccountID))
		if err != nil || providerAccountID == uuid.Nil {
			AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
			return
		}

		syncID, err := service.Queue(c.Request.Context(), tenant, providerAccountID)
		var validation *ingestion.ValidationError
		switch {
		case errors.As(err, &validation):
			fields := make([]FieldError, 0, len(validation.Fields))
			for _, field := range validation.Fields {
				fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
			}
			AbortValidation(c, fields)
		case errors.Is(err, repository.ErrNotFound):
			AbortNotFound(c)
		case err != nil:
			logger.Error("queue provider sync failed", "error", err, "request_id", RequestID(c))
			AbortInternal(c)
		default:
			c.JSON(stdhttp.StatusAccepted, gin.H{
				"sync_id": syncID,
				"status":  "queued",
			})
		}
	}
}
