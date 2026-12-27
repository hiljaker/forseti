package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/approval"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ApprovalService interface {
	List(ctx context.Context, tenant repository.Tenant, filter approval.Filter) ([]domain.Approval, error)
	Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Approval, error)
	Decide(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input approval.DecisionInput) (approval.DecisionResult, error)
}

type approvalDecisionAllocationResponse struct {
	ID                    uuid.UUID `json:"id"`
	ExpectedPaymentID     uuid.UUID `json:"expected_payment_id"`
	ProviderTransactionID uuid.UUID `json:"provider_transaction_id"`
	AmountMinor           int64     `json:"amount_minor"`
	Status                string    `json:"status"`
}

type approvalDecisionResultResponse struct {
	Approval   approvalResponse                    `json:"approval"`
	Allocation *approvalDecisionAllocationResponse `json:"allocation,omitempty"`
	Exception  *exceptionSummaryResponse           `json:"exception,omitempty"`
	Period     *periodResponse                     `json:"period,omitempty"`
}

func handleListApprovals(service ApprovalService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		filter := approval.Filter{
			EntityType: strings.TrimSpace(c.Query("entity_type")),
			Status:     strings.TrimSpace(c.Query("status")),
		}
		if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
			limit, err := parseLimit(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "limit", Message: "must be between 1 and 200"}})
				return
			}
			filter.Limit = limit
		}
		items, err := service.List(c.Request.Context(), tenant, filter)
		if err != nil {
			handleApprovalError(c, logger, "list approvals failed", err)
			return
		}
		response := make([]approvalResponse, 0, len(items))
		for _, item := range items {
			response = append(response, approvalResponseFrom(item))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": response, "next_cursor": nil})
	}
}

func handleGetGenericApproval(service ApprovalService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		approvalID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		item, err := service.Get(c.Request.Context(), tenant, approvalID)
		if err != nil {
			handleApprovalError(c, logger, "get approval failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, approvalResponseFrom(item))
	}
}

func handleApproveGeneric(service ApprovalService, logger *slog.Logger) gin.HandlerFunc {
	return handleGenericApprovalDecision(service, logger, true)
}

func handleRejectGeneric(service ApprovalService, logger *slog.Logger) gin.HandlerFunc {
	return handleGenericApprovalDecision(service, logger, false)
}

func handleGenericApprovalDecision(service ApprovalService, logger *slog.Logger, approve bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := periodRequestContext(c)
		if !ok {
			return
		}
		approvalID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		var request approvalDecisionRequest
		if c.Request.ContentLength != 0 {
			if err := c.ShouldBindJSON(&request); err != nil {
				AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
				return
			}
		}
		result, err := service.Decide(c.Request.Context(), tenant, audit, approval.DecisionInput{
			ApprovalID: approvalID,
			Approve:    approve,
			Note:       request.Note,
		})
		if err != nil {
			handleApprovalError(c, logger, "decide approval failed", err)
			return
		}
		response := approvalDecisionResultResponse{Approval: approvalResponseFrom(result.Approval)}
		if result.Allocation != nil {
			response.Allocation = &approvalDecisionAllocationResponse{
				ID:                    result.Allocation.ID,
				ExpectedPaymentID:     result.Allocation.ExpectedPaymentID,
				ProviderTransactionID: result.Allocation.ProviderTransactionID,
				AmountMinor:           result.Allocation.AmountMinor,
				Status:                string(result.Allocation.Status),
			}
		}
		if result.Exception != nil {
			summary := exceptionSummaryResponseFrom(*result.Exception, time.Now().UTC())
			response.Exception = &summary
		}
		if result.Period != nil {
			period := periodResponseFrom(*result.Period)
			response.Period = &period
		}
		c.JSON(stdhttp.StatusOK, response)
	}
}

func handleApprovalError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *approval.ValidationError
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
	case errors.Is(err, repository.ErrApprovalDecided):
		AbortStateConflict(c, "approval already decided")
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
