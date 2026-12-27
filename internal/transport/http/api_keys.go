package httpserver

import (
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type apiKeyCreateRequest struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

type apiKeyResponse struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Role      string     `json:"role"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type apiKeyCreateResponse struct {
	apiKeyResponse
	Key string `json:"key"`
}

func handleListAPIKeys(service APIKeyService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}

		keys, err := service.ListAPIKeys(c.Request.Context(), tenant)
		if err != nil {
			handleAPIKeyError(c, logger, "list api keys failed", err)
			return
		}

		items := make([]apiKeyResponse, 0, len(keys))
		for _, key := range keys {
			items = append(items, apiKeyResponseFrom(key))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleCreateAPIKey(service APIKeyService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := apiKeyRequestContext(c)
		if !ok {
			return
		}

		var request apiKeyCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		key, token, err := service.CreateAPIKey(c.Request.Context(), tenant, audit, auth.CreateAPIKeyInput{
			Name: request.Name,
			Role: domain.RoleName(request.Role),
		})
		if err != nil {
			handleAPIKeyError(c, logger, "create api key failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, apiKeyCreateResponse{
			apiKeyResponse: apiKeyResponseFrom(key),
			Key:            token,
		})
	}
}

func handleRevokeAPIKey(service APIKeyService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := apiKeyRequestContext(c)
		if !ok {
			return
		}
		keyID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}

		key, err := service.RevokeAPIKey(c.Request.Context(), tenant, audit, keyID)
		if err != nil {
			handleAPIKeyError(c, logger, "revoke api key failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, apiKeyResponseFrom(key))
	}
}

func apiKeyRequestContext(c *gin.Context) (repository.Tenant, auth.AuditInfo, bool) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return repository.Tenant{}, auth.AuditInfo{}, false
	}
	tenant, err := repository.NewTenant(principal.Organization.ID)
	if err != nil {
		AbortInternal(c)
		return repository.Tenant{}, auth.AuditInfo{}, false
	}
	actorType, actorID, ok := requestAuditActor(c)
	if !ok {
		return repository.Tenant{}, auth.AuditInfo{}, false
	}
	return tenant, auth.AuditInfo{
		ActorType: actorType,
		ActorID:   actorID,
		RequestID: RequestID(c),
	}, true
}

func handleAPIKeyError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *auth.APIKeyValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func apiKeyResponseFrom(key domain.APIKey) apiKeyResponse {
	return apiKeyResponse{
		ID:        key.ID,
		Name:      key.Name,
		Role:      string(key.Role),
		Status:    string(key.Status),
		CreatedAt: key.CreatedAt,
		RevokedAt: key.RevokedAt,
	}
}
