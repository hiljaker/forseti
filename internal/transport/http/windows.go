package httpserver

import (
	"log/slog"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/configuration"
	"github.com/hiljaker/forsetti/internal/domain"
)

type expectedWindowCreateRequest struct {
	ProviderAccountID uuid.UUID `json:"provider_account_id"`
	PaymentMethod     string    `json:"payment_method"`
	WindowDays        int       `json:"window_days"`
	EffectiveFrom     string    `json:"effective_from"`
	EffectiveTo       string    `json:"effective_to"`
}

type expectedWindowUpdateRequest struct {
	Status            *string    `json:"status"`
	EffectiveTo       *string    `json:"effective_to"`
	ProviderAccountID *uuid.UUID `json:"provider_account_id"`
	PaymentMethod     *string    `json:"payment_method"`
	WindowDays        *int       `json:"window_days"`
	EffectiveFrom     *string    `json:"effective_from"`
}

type expectedWindowResponse struct {
	ID                uuid.UUID `json:"id"`
	ProviderAccountID uuid.UUID `json:"provider_account_id"`
	PaymentMethod     string    `json:"payment_method"`
	Version           int       `json:"version"`
	WindowDays        int       `json:"window_days"`
	EffectiveFrom     string    `json:"effective_from"`
	EffectiveTo       *string   `json:"effective_to"`
	Status            string    `json:"status"`
	CreatedAt         time.Time `json:"created_at"`
}

func handleListExpectedWindows(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}

		var providerAccountID *uuid.UUID
		if raw := strings.TrimSpace(c.Query("provider_account_id")); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
				return
			}
			providerAccountID = &parsed
		}

		windows, err := service.ListExpectedWindows(c.Request.Context(), tenant, providerAccountID, c.Query("payment_method"))
		if err != nil {
			handleConfigurationError(c, logger, "list expected windows failed", err)
			return
		}
		items := make([]expectedWindowResponse, 0, len(windows))
		for _, window := range windows {
			items = append(items, expectedWindowResponseFrom(window))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleCreateExpectedWindow(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := configurationRequestContext(c)
		if !ok {
			return
		}

		var request expectedWindowCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		window, err := service.CreateExpectedWindow(c.Request.Context(), tenant, audit, configuration.CreateExpectedWindowInput{
			ProviderAccountID: request.ProviderAccountID,
			PaymentMethod:     request.PaymentMethod,
			WindowDays:        request.WindowDays,
			EffectiveFrom:     request.EffectiveFrom,
			EffectiveTo:       request.EffectiveTo,
		})
		if err != nil {
			handleConfigurationError(c, logger, "create expected window failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, expectedWindowResponseFrom(window))
	}
}

func handleUpdateExpectedWindow(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := configurationRequestContext(c)
		if !ok {
			return
		}
		windowID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		var request expectedWindowUpdateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		window, err := service.UpdateExpectedWindow(c.Request.Context(), tenant, audit, windowID, configuration.UpdateExpectedWindowInput{
			Status:            request.Status,
			EffectiveTo:       request.EffectiveTo,
			ProviderAccountID: request.ProviderAccountID,
			PaymentMethod:     request.PaymentMethod,
			WindowDays:        request.WindowDays,
			EffectiveFrom:     request.EffectiveFrom,
		})
		if err != nil {
			handleConfigurationError(c, logger, "update expected window failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, expectedWindowResponseFrom(window))
	}
}

func expectedWindowResponseFrom(window domain.ExpectedWindow) expectedWindowResponse {
	var effectiveTo *string
	if window.EffectiveTo != nil {
		value := window.EffectiveTo.Format("2006-01-02")
		effectiveTo = &value
	}
	return expectedWindowResponse{
		ID:                window.ID,
		ProviderAccountID: window.ProviderAccountID,
		PaymentMethod:     window.PaymentMethod,
		Version:           window.Version,
		WindowDays:        window.WindowDays,
		EffectiveFrom:     window.EffectiveFrom.Format("2006-01-02"),
		EffectiveTo:       effectiveTo,
		Status:            string(window.Status),
		CreatedAt:         window.CreatedAt,
	}
}
