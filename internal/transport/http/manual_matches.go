package httpserver

import (
	"context"
	"encoding/json"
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

type ManualMatchService interface {
	CreateManualMatch(ctx context.Context, tenant repository.Tenant, audit matching.AuditInfo, input matching.CreateManualMatchInput) (repository.CreateAllocationResult, error)
	DecideApproval(ctx context.Context, tenant repository.Tenant, audit matching.AuditInfo, input matching.DecideApprovalInput) (repository.DecideManualMatchApprovalResult, error)
	GetApproval(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Approval, error)
}

type manualMatchRequest struct {
	ExpectedPaymentID     string `json:"expected_payment_id"`
	ProviderTransactionID string `json:"provider_transaction_id"`
	AmountMinor           int64  `json:"amount_minor"`
	Reason                string `json:"reason"`
}

type approvalDecisionRequest struct {
	Note string `json:"note"`
}

type manualMatchResponse struct {
	AllocationID uuid.UUID  `json:"allocation_id"`
	Status       string     `json:"status"`
	ApprovalID   *uuid.UUID `json:"approval_id,omitempty"`
}

type approvalResponse struct {
	ID              uuid.UUID  `json:"id"`
	EntityType      string     `json:"entity_type"`
	EntityID        uuid.UUID  `json:"entity_id"`
	Status          string     `json:"status"`
	RequestedByType string     `json:"requested_by_type"`
	RequestedBy     *uuid.UUID `json:"requested_by,omitempty"`
	ApprovedByType  *string    `json:"approved_by_type,omitempty"`
	ApprovedBy      *uuid.UUID `json:"approved_by,omitempty"`
	Payload         any        `json:"payload"`
	Note            string     `json:"note,omitempty"`
	DecidedAt       *string    `json:"decided_at,omitempty"`
}

type approvalDecisionResponse struct {
	Approval   approvalResponse `json:"approval"`
	Allocation struct {
		ID                    uuid.UUID `json:"id"`
		ExpectedPaymentID     uuid.UUID `json:"expected_payment_id"`
		ProviderTransactionID uuid.UUID `json:"provider_transaction_id"`
		AmountMinor           int64     `json:"amount_minor"`
		Status                string    `json:"status"`
	} `json:"allocation"`
}

func handleCreateManualMatch(service ManualMatchService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := runRequestContext(c)
		if !ok {
			return
		}
		var request manualMatchRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		expectedPaymentID, err := uuid.Parse(strings.TrimSpace(request.ExpectedPaymentID))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "expected_payment_id", Message: "must be a valid UUID"}})
			return
		}
		providerTransactionID, err := uuid.Parse(strings.TrimSpace(request.ProviderTransactionID))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "provider_transaction_id", Message: "must be a valid UUID"}})
			return
		}

		result, err := service.CreateManualMatch(c.Request.Context(), tenant, audit, matching.CreateManualMatchInput{
			ExpectedPaymentID:     expectedPaymentID,
			ProviderTransactionID: providerTransactionID,
			AmountMinor:           request.AmountMinor,
			Reason:                request.Reason,
		})
		if err != nil {
			handleManualMatchError(c, logger, "create manual match failed", err)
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

func handleApproveManualMatch(service ManualMatchService, logger *slog.Logger) gin.HandlerFunc {
	return handleApprovalDecision(service, logger, true)
}

func handleRejectManualMatch(service ManualMatchService, logger *slog.Logger) gin.HandlerFunc {
	return handleApprovalDecision(service, logger, false)
}

func handleApprovalDecision(service ManualMatchService, logger *slog.Logger, approve bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := runRequestContext(c)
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
		result, err := service.DecideApproval(c.Request.Context(), tenant, audit, matching.DecideApprovalInput{
			ApprovalID: approvalID,
			Approve:    approve,
			Note:       request.Note,
		})
		if err != nil {
			handleManualMatchError(c, logger, "decide manual match approval failed", err)
			return
		}
		response := approvalDecisionResponse{Approval: approvalResponseFrom(result.Approval)}
		response.Allocation.ID = result.Allocation.ID
		response.Allocation.ExpectedPaymentID = result.Allocation.ExpectedPaymentID
		response.Allocation.ProviderTransactionID = result.Allocation.ProviderTransactionID
		response.Allocation.AmountMinor = result.Allocation.AmountMinor
		response.Allocation.Status = string(result.Allocation.Status)
		c.JSON(stdhttp.StatusOK, response)
	}
}

func handleGetApproval(service ManualMatchService, logger *slog.Logger) gin.HandlerFunc {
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
		approval, err := service.GetApproval(c.Request.Context(), tenant, approvalID)
		if err != nil {
			handleManualMatchError(c, logger, "get approval failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, approvalResponseFrom(approval))
	}
}

func handleManualMatchError(c *gin.Context, logger *slog.Logger, action string, err error) {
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
	case errors.Is(err, repository.ErrOverAllocation):
		AbortStateConflict(c, "allocation exceeds remaining amount")
	case errors.As(err, &overpayment):
		AbortStateConflict(c, "allocation exceeds expected payment amount")
	case errors.Is(err, repository.ErrApprovalDecided):
		AbortStateConflict(c, "approval already decided")
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func approvalResponseFrom(approval domain.Approval) approvalResponse {
	response := approvalResponse{
		ID:              approval.ID,
		EntityType:      string(approval.EntityType),
		EntityID:        approval.EntityID,
		Status:          string(approval.Status),
		RequestedByType: string(approval.RequestedByType),
		RequestedBy:     approval.RequestedBy,
		Payload:         jsonPayload(approval.Payload),
		Note:            approval.Note,
	}
	if approval.ApprovedByType != nil {
		value := string(*approval.ApprovedByType)
		response.ApprovedByType = &value
	}
	response.ApprovedBy = approval.ApprovedBy
	if approval.DecidedAt != nil {
		value := approval.DecidedAt.UTC().Format("2006-01-02T15:04:05Z07:00")
		response.DecidedAt = &value
	}
	return response
}

func jsonPayload(raw []byte) any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return map[string]any{}
	}
	return value
}
