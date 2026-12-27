package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

type CandidateService interface {
	List(ctx context.Context, tenant repository.Tenant, params repository.ListCandidatesParams) ([]domain.CandidateMatch, error)
	Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.CandidateMatch, error)
	Accept(ctx context.Context, tenant repository.Tenant, audit matching.AuditInfo, candidateID uuid.UUID) (repository.CreateAllocationResult, error)
	Reject(ctx context.Context, tenant repository.Tenant, audit matching.AuditInfo, candidateID uuid.UUID) (domain.CandidateMatch, error)
}

type candidateResponse struct {
	ID                 uuid.UUID  `json:"id"`
	RunID              uuid.UUID  `json:"run_id"`
	Layer              string     `json:"layer"`
	LeftEntityType     string     `json:"left_entity_type"`
	LeftEntityID       uuid.UUID  `json:"left_entity_id"`
	RightEntityType    string     `json:"right_entity_type"`
	RightEntityID      uuid.UUID  `json:"right_entity_id"`
	Score              float64    `json:"score"`
	Evidence           any        `json:"evidence"`
	RuleID             *uuid.UUID `json:"rule_id,omitempty"`
	RuleVersion        *int       `json:"rule_version,omitempty"`
	ResultMatchGroupID *uuid.UUID `json:"result_match_group_id,omitempty"`
	ResultAllocationID *uuid.UUID `json:"result_allocation_id,omitempty"`
	Status             string     `json:"status"`
	CreatedAt          string     `json:"created_at"`
}

func handleListCandidates(service CandidateService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		var runID *uuid.UUID
		if value := strings.TrimSpace(c.Query("run_id")); value != "" {
			parsed, err := uuid.Parse(value)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "run_id", Message: "must be a valid UUID"}})
				return
			}
			runID = &parsed
		}
		var expectedPaymentID *uuid.UUID
		if value := strings.TrimSpace(c.Query("expected_payment_id")); value != "" {
			parsed, err := uuid.Parse(value)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "expected_payment_id", Message: "must be a valid UUID"}})
				return
			}
			expectedPaymentID = &parsed
		}
		limit := 50
		if value := strings.TrimSpace(c.Query("limit")); value != "" {
			parsed, err := parseLimit(value)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "limit", Message: "must be between 1 and 200"}})
				return
			}
			limit = parsed
		}
		candidates, err := service.List(c.Request.Context(), tenant, repository.ListCandidatesParams{
			Status:            strings.TrimSpace(c.Query("status")),
			RunID:             runID,
			ExpectedPaymentID: expectedPaymentID,
			Limit:             limit,
		})
		if err != nil {
			handleCandidateError(c, logger, "list candidates failed", err)
			return
		}
		items := make([]candidateResponse, 0, len(candidates))
		for _, candidate := range candidates {
			items = append(items, candidateResponseFrom(candidate))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleGetCandidate(service CandidateService, logger *slog.Logger) gin.HandlerFunc {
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
		candidate, err := service.Get(c.Request.Context(), tenant, id)
		if err != nil {
			handleCandidateError(c, logger, "get candidate failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, candidateResponseFrom(candidate))
	}
}

func handleAcceptCandidate(service CandidateService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := runRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		result, err := service.Accept(c.Request.Context(), tenant, audit, id)
		if err != nil {
			handleCandidateError(c, logger, "accept candidate failed", err)
			return
		}
		response := manualMatchResponse{
			AllocationID: result.Allocation.ID,
			Status:       string(result.Allocation.Status),
		}
		if result.Approval != nil {
			response.ApprovalID = &result.Approval.ID
			c.JSON(stdhttp.StatusAccepted, response)
			return
		}
		c.JSON(stdhttp.StatusCreated, response)
	}
}

func handleRejectCandidate(service CandidateService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := runRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		candidate, err := service.Reject(c.Request.Context(), tenant, audit, id)
		if err != nil {
			handleCandidateError(c, logger, "reject candidate failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, candidateResponseFrom(candidate))
	}
}

func handleCandidateError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *matching.ValidationError
	var overpayment *repository.OverpaymentError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrCandidateNotOpen):
		AbortStateConflict(c, "candidate is no longer open")
	case errors.Is(err, matching.ErrCandidateStale):
		AbortStateConflict(c, "candidate has no remaining amount")
	case errors.Is(err, repository.ErrOverAllocation):
		AbortStateConflict(c, "allocation exceeds remaining amount")
	case errors.As(err, &overpayment):
		AbortStateConflict(c, "allocation exceeds expected payment amount")
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func candidateResponseFrom(candidate domain.CandidateMatch) candidateResponse {
	return candidateResponse{
		ID:                 candidate.ID,
		RunID:              candidate.RunID,
		Layer:              string(candidate.Layer),
		LeftEntityType:     string(candidate.LeftEntityType),
		LeftEntityID:       candidate.LeftEntityID,
		RightEntityType:    string(candidate.RightEntityType),
		RightEntityID:      candidate.RightEntityID,
		Score:              candidate.Score,
		Evidence:           jsonPayload(candidate.Evidence),
		RuleID:             candidate.RuleID,
		RuleVersion:        candidate.RuleVersion,
		ResultMatchGroupID: candidate.ResultMatchGroupID,
		ResultAllocationID: candidate.ResultAllocationID,
		Status:             string(candidate.Status),
		CreatedAt:          candidate.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}
