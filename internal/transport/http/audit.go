package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/audit"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type AuditService interface {
	List(ctx context.Context, tenant repository.Tenant, filter audit.Filter) (audit.Result, error)
}

type auditEventResponse struct {
	ID         uuid.UUID       `json:"id"`
	ActorType  string          `json:"actor_type"`
	ActorID    *uuid.UUID      `json:"actor_id,omitempty"`
	Action     string          `json:"action"`
	EntityType string          `json:"entity_type"`
	EntityID   uuid.UUID       `json:"entity_id"`
	Before     json.RawMessage `json:"before,omitempty"`
	After      json.RawMessage `json:"after,omitempty"`
	Reason     string          `json:"reason,omitempty"`
	RequestID  string          `json:"request_id,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

func handleListAuditEvents(service AuditService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}

		filter, ok := auditFilterFrom(c)
		if !ok {
			return
		}

		result, err := service.List(c.Request.Context(), tenant, filter)
		if err != nil {
			handleAuditError(c, logger, "list audit events failed", err)
			return
		}

		items := make([]auditEventResponse, 0, len(result.Events))
		for _, event := range result.Events {
			items = append(items, auditEventResponseFrom(event))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nullableCursor(result.NextCursor)})
	}
}

func auditFilterFrom(c *gin.Context) (audit.Filter, bool) {
	fields := make([]FieldError, 0)

	entityID, _ := optionalUUIDQuery(c, "entity_id", &fields)
	actorID, _ := optionalUUIDQuery(c, "actor_id", &fields)
	from, _ := optionalTimeQuery(c, "from", false, &fields)
	to, _ := optionalTimeQuery(c, "to", true, &fields)

	limit := 0
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			fields = append(fields, FieldError{Field: "limit", Message: "must be an integer"})
		} else {
			limit = parsed
		}
	}
	if len(fields) > 0 {
		AbortValidation(c, fields)
		return audit.Filter{}, false
	}

	return audit.Filter{
		EntityType: c.Query("entity_type"),
		EntityID:   entityID,
		ActorID:    actorID,
		Action:     c.Query("action"),
		From:       from,
		To:         to,
		Cursor:     c.Query("cursor"),
		Limit:      limit,
	}, true
}

func optionalUUIDQuery(c *gin.Context, name string, fields *[]FieldError) (*uuid.UUID, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return nil, true
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		*fields = append(*fields, FieldError{Field: name, Message: "must be a valid UUID"})
		return nil, false
	}
	return &parsed, true
}

func optionalTimeQuery(c *gin.Context, name string, endOfDay bool, fields *[]FieldError) (*time.Time, bool) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return nil, true
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return &parsed, true
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		*fields = append(*fields, FieldError{Field: name, Message: "must be RFC3339 or YYYY-MM-DD"})
		return nil, false
	}
	if endOfDay {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return &parsed, true
}

func handleAuditError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *audit.ValidationError
	if errors.As(err, &validation) {
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
		return
	}
	if logger != nil {
		logger.Error(action, "error", err, "request_id", RequestID(c))
	}
	AbortInternal(c)
}

func auditEventResponseFrom(event domain.AuditEvent) auditEventResponse {
	return auditEventResponse{
		ID:         event.ID,
		ActorType:  string(event.ActorType),
		ActorID:    event.ActorID,
		Action:     event.Action,
		EntityType: event.EntityType,
		EntityID:   event.EntityID,
		Before:     event.Before,
		After:      event.After,
		Reason:     event.Reason,
		RequestID:  event.RequestID,
		CreatedAt:  event.CreatedAt,
	}
}

func nullableCursor(cursor string) any {
	if cursor == "" {
		return nil
	}
	return cursor
}
