package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/period"
	"github.com/hiljaker/forseti/internal/repository"
)

type PeriodService interface {
	Create(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input period.CreateInput) (domain.Period, error)
	Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Period, error)
	List(ctx context.Context, tenant repository.Tenant, input period.ListInput) ([]domain.Period, error)
	RequestReopen(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input period.ReopenInput) (period.ReopenResult, error)
	Close(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input period.CloseInput) (period.CloseResult, error)
}

type periodCreateRequest struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Timezone  string `json:"timezone"`
}

type periodReopenRequest struct {
	Reason string `json:"reason"`
}

type periodCloseRequest struct {
	Note string `json:"note"`
}

type periodCloseResponse struct {
	periodResponse
	Summary domain.PeriodCloseSummary `json:"summary"`
	Note    string                    `json:"note,omitempty"`
}

type periodReopenResponse struct {
	periodResponse
	ApprovalID *uuid.UUID `json:"approval_id,omitempty"`
}

type periodResponse struct {
	ID         uuid.UUID  `json:"id"`
	StartDate  string     `json:"start_date"`
	EndDate    string     `json:"end_date"`
	Timezone   string     `json:"timezone"`
	Status     string     `json:"status"`
	ClosedAt   *time.Time `json:"closed_at,omitempty"`
	ClosedBy   *uuid.UUID `json:"closed_by,omitempty"`
	ReopenedAt *time.Time `json:"reopened_at,omitempty"`
	ReopenedBy *uuid.UUID `json:"reopened_by,omitempty"`
	Version    int        `json:"version"`
	CreatedAt  time.Time  `json:"created_at"`
}

func handleListPeriods(service PeriodService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		input := period.ListInput{Status: strings.TrimSpace(c.Query("status"))}
		if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
			limit, err := parseLimit(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "limit", Message: "must be between 1 and 200"}})
				return
			}
			input.Limit = limit
		}
		items, err := service.List(c.Request.Context(), tenant, input)
		if err != nil {
			handlePeriodError(c, logger, "list periods failed", err)
			return
		}
		response := make([]periodResponse, 0, len(items))
		for _, item := range items {
			response = append(response, periodResponseFrom(item))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": response, "next_cursor": nil})
	}
}

func handleGetPeriod(service PeriodService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		item, err := service.Get(c.Request.Context(), tenant, id)
		if err != nil {
			handlePeriodError(c, logger, "get period failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, periodResponseFrom(item))
	}
}

func handleCreatePeriod(service PeriodService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := periodRequestContext(c)
		if !ok {
			return
		}
		var request periodCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		item, err := service.Create(c.Request.Context(), tenant, audit, period.CreateInput{
			StartDate: request.StartDate,
			EndDate:   request.EndDate,
			Timezone:  request.Timezone,
		})
		if err != nil {
			handlePeriodError(c, logger, "create period failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, periodResponseFrom(item))
	}
}

func handlePeriodRequestReopen(service PeriodService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := periodRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		var request periodReopenRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		result, err := service.RequestReopen(c.Request.Context(), tenant, audit, id, period.ReopenInput{Reason: request.Reason})
		if err != nil {
			handlePeriodError(c, logger, "request period reopen failed", err)
			return
		}
		response := periodReopenResponse{periodResponse: periodResponseFrom(result.Period)}
		approvalID := result.Approval.ID
		response.ApprovalID = &approvalID
		c.JSON(stdhttp.StatusAccepted, response)
	}
}

func handleClosePeriod(service PeriodService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := periodRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		var request periodCloseRequest
		if c.Request.ContentLength != 0 {
			if err := c.ShouldBindJSON(&request); err != nil {
				AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
				return
			}
		}
		result, err := service.Close(c.Request.Context(), tenant, audit, id, period.CloseInput{Note: request.Note})
		if err != nil {
			handlePeriodError(c, logger, "close period failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, periodCloseResponse{
			periodResponse: periodResponseFrom(result.Period),
			Summary:        result.Summary,
			Note:           strings.TrimSpace(request.Note),
		})
	}
}

func periodRequestContext(c *gin.Context) (repository.Tenant, repository.AuditInfo, bool) {
	tenant, ok := requestTenant(c)
	if !ok {
		return repository.Tenant{}, repository.AuditInfo{}, false
	}
	actorType, actorID, ok := requestAuditActor(c)
	if !ok {
		return repository.Tenant{}, repository.AuditInfo{}, false
	}
	return tenant, repository.AuditInfo{
		ActorType: actorType,
		ActorID:   actorID,
		RequestID: RequestID(c),
	}, true
}

func handlePeriodError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *period.ValidationError
	var blocked *repository.PeriodCloseBlockedError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.As(err, &blocked):
		AbortStateConflict(c, fmt.Sprintf("period has %d open critical and %d open high exceptions", blocked.Summary.OpenCritical, blocked.Summary.OpenHigh))
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrPeriodCloseNotAllowed):
		AbortStateConflict(c, "period cannot be closed in its current status")
	case errors.Is(err, repository.ErrPeriodReopenNotAllowed):
		AbortStateConflict(c, "period cannot request reopen in its current status")
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func periodResponseFrom(item domain.Period) periodResponse {
	return periodResponse{
		ID:         item.ID,
		StartDate:  item.StartDate.UTC().Format("2006-01-02"),
		EndDate:    item.EndDate.UTC().Format("2006-01-02"),
		Timezone:   item.Timezone,
		Status:     string(item.Status),
		ClosedAt:   item.ClosedAt,
		ClosedBy:   item.ClosedBy,
		ReopenedAt: item.ReopenedAt,
		ReopenedBy: item.ReopenedBy,
		Version:    item.Version,
		CreatedAt:  item.CreatedAt,
	}
}
