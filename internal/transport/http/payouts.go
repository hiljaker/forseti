package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/payout"
	"github.com/hiljaker/forsetti/internal/repository"
)

type PayoutService interface {
	CreatePayout(ctx context.Context, tenant repository.Tenant, audit payout.AuditInfo, idempotencyKey string, input payout.CreatePayoutInput) (payout.CreatePayoutResult, error)
	GetPayout(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Payout, error)
	GetPayoutDetail(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Payout, []domain.PayoutAllocation, error)
	ListPayouts(ctx context.Context, tenant repository.Tenant, input payout.ListPayoutsInput) ([]domain.Payout, error)
	UpdateStatus(ctx context.Context, tenant repository.Tenant, audit payout.AuditInfo, id uuid.UUID, input payout.UpdateStatusInput) (domain.Payout, error)
	Allocate(ctx context.Context, tenant repository.Tenant, audit payout.AuditInfo, id uuid.UUID, input payout.AllocateInput) (repository.AllocatePayoutResult, error)
	ReturnPayout(ctx context.Context, tenant repository.Tenant, audit payout.AuditInfo, id uuid.UUID, idempotencyKey string, input payout.ReturnInput) (payout.ReturnResult, error)
}

type payoutCreateRequest struct {
	ProviderAccountID string `json:"provider_account_id"`
	BankAccountID     string `json:"bank_account_id"`
	SettlementBatchID string `json:"settlement_batch_id"`
	PayoutRef         string `json:"payout_ref"`
	AmountMinor       *int64 `json:"amount_minor"`
	Currency          string `json:"currency"`
	OccurredAt        string `json:"occurred_at"`
	Source            string `json:"source"`
}

type payoutStatusRequest struct {
	Status string `json:"status"`
	PaidAt string `json:"paid_at"`
	Reason string `json:"reason"`
}

type payoutAllocateRequest struct {
	TargetType  string `json:"target_type"`
	TargetID    string `json:"target_id"`
	AmountMinor int64  `json:"amount_minor"`
	Reason      string `json:"reason"`
}

type payoutReturnRequest struct {
	AmountMinor   int64  `json:"amount_minor"`
	BankEntryID   string `json:"bank_entry_id"`
	EffectiveDate string `json:"effective_date"`
	Reason        string `json:"reason"`
}

func handleCreatePayout(service PayoutService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := payoutRequestContext(c)
		if !ok {
			return
		}
		var request payoutCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		result, err := service.CreatePayout(c.Request.Context(), tenant, audit, c.GetHeader("Idempotency-Key"), payout.CreatePayoutInput{
			ProviderAccountID: request.ProviderAccountID,
			BankAccountID:     request.BankAccountID,
			SettlementBatchID: request.SettlementBatchID,
			PayoutRef:         request.PayoutRef,
			AmountMinor:       request.AmountMinor,
			Currency:          request.Currency,
			OccurredAt:        request.OccurredAt,
			Source:            request.Source,
		})
		if err != nil {
			handlePayoutError(c, logger, "create payout failed", err)
			return
		}
		c.Data(result.Status, "application/json; charset=utf-8", result.Body)
	}
}

func handleListPayouts(service PayoutService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		input := payout.ListPayoutsInput{Limit: 100}
		if raw := strings.TrimSpace(c.Query("provider_account_id")); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
				return
			}
			input.ProviderAccountID = &id
		}
		if raw := strings.TrimSpace(c.Query("bank_account_id")); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "bank_account_id", Message: "must be a valid UUID"}})
				return
			}
			input.BankAccountID = &id
		}
		if raw := strings.TrimSpace(c.Query("status")); raw != "" {
			input.Status = &raw
		}
		if raw := strings.TrimSpace(c.Query("allocation_status")); raw != "" {
			input.AllocationStatus = &raw
		}
		if raw := strings.TrimSpace(c.Query("from")); raw != "" {
			date, err := time.Parse("2006-01-02", raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "from", Message: "must be a date (YYYY-MM-DD)"}})
				return
			}
			input.From = &date
		}
		if raw := strings.TrimSpace(c.Query("to")); raw != "" {
			date, err := time.Parse("2006-01-02", raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "to", Message: "must be a date (YYYY-MM-DD)"}})
				return
			}
			input.To = &date
		}
		if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
			limit, err := strconv.Atoi(raw)
			if err != nil || limit <= 0 {
				AbortValidation(c, []FieldError{{Field: "limit", Message: "must be a positive integer"}})
				return
			}
			input.Limit = limit
		}
		items, err := service.ListPayouts(c.Request.Context(), tenant, input)
		if err != nil {
			handlePayoutError(c, logger, "list payouts failed", err)
			return
		}
		response := make([]payout.Response, 0, len(items))
		for _, item := range items {
			response = append(response, payout.ResponseFrom(item))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": response, "next_cursor": nil})
	}
}

func handleGetPayout(service PayoutService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortNotFound(c)
			return
		}
		item, allocations, err := service.GetPayoutDetail(c.Request.Context(), tenant, id)
		if err != nil {
			handlePayoutError(c, logger, "get payout failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, payout.DetailFrom(item, allocations))
	}
}

func handleAllocatePayout(service PayoutService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := payoutRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortNotFound(c)
			return
		}
		var request payoutAllocateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		if _, err := service.Allocate(c.Request.Context(), tenant, audit, id, payout.AllocateInput{
			TargetType:  request.TargetType,
			TargetID:    request.TargetID,
			AmountMinor: request.AmountMinor,
			Reason:      request.Reason,
		}); err != nil {
			handlePayoutError(c, logger, "allocate payout failed", err)
			return
		}
		payoutItem, allocations, err := service.GetPayoutDetail(c.Request.Context(), tenant, id)
		if err != nil {
			handlePayoutError(c, logger, "get payout detail failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, payout.DetailFrom(payoutItem, allocations))
	}
}

func handleReturnPayout(service PayoutService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := payoutRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortNotFound(c)
			return
		}
		var request payoutReturnRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		result, err := service.ReturnPayout(c.Request.Context(), tenant, audit, id, c.GetHeader("Idempotency-Key"), payout.ReturnInput{
			AmountMinor:   request.AmountMinor,
			BankEntryID:   request.BankEntryID,
			EffectiveDate: request.EffectiveDate,
			Reason:        request.Reason,
		})
		if err != nil {
			handlePayoutError(c, logger, "return payout failed", err)
			return
		}
		c.Data(result.Status, "application/json; charset=utf-8", result.Body)
	}
}

func handleUpdatePayoutStatus(service PayoutService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := payoutRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortNotFound(c)
			return
		}
		var request payoutStatusRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		item, err := service.UpdateStatus(c.Request.Context(), tenant, audit, id, payout.UpdateStatusInput{
			Status: request.Status,
			PaidAt: request.PaidAt,
			Reason: request.Reason,
		})
		if err != nil {
			handlePayoutError(c, logger, "update payout status failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, payout.ResponseFrom(item))
	}
}

func payoutRequestContext(c *gin.Context) (repository.Tenant, payout.AuditInfo, bool) {
	tenant, audit, ok := importRequestContext(c)
	if !ok {
		return repository.Tenant{}, payout.AuditInfo{}, false
	}
	return tenant, payout.AuditInfo{
		ActorType: audit.ActorType,
		ActorID:   audit.ActorID,
		RequestID: audit.RequestID,
	}, true
}

func handlePayoutError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *payout.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, payout.ErrIdempotencyConflict):
		Abort(c, stdhttp.StatusConflict, CodeIdempotencyConflict, "idempotency key reused with a different payload")
	case errors.Is(err, payout.ErrNegativePayable):
		AbortUnprocessable(c, "payout amount is not positive; record it as carry-forward instead")
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	case errors.Is(err, repository.ErrOverAllocation):
		AbortStateConflict(c, "allocation or return exceeds the remaining amount")
	case errors.Is(err, repository.ErrInvalidReference):
		AbortStateConflict(c, "payout state or reference is invalid")
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}
