package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"

	"github.com/gin-gonic/gin"

	"github.com/hiljaker/forsetti/internal/ingestion"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ExpectedPaymentService interface {
	CreateExpectedPayment(ctx context.Context, tenant repository.Tenant, audit ingestion.AuditInfo, idempotencyKey string, input ingestion.CreateExpectedPaymentInput) (ingestion.ExpectedPaymentResult, error)
}

type expectedPaymentCreateRequest struct {
	ProviderAccountID   string `json:"provider_account_id"`
	MerchantOrderRef    string `json:"merchant_order_ref"`
	MerchantInvoiceRef  string `json:"merchant_invoice_ref"`
	MerchantExpectedRef string `json:"merchant_expected_ref"`
	ExpectedAmountMinor int64  `json:"expected_amount_minor"`
	Currency            string `json:"currency"`
	DueAt               string `json:"due_at"`
}

func handleCreateExpectedPayment(service ExpectedPaymentService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := importRequestContext(c)
		if !ok {
			return
		}

		var request expectedPaymentCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		result, err := service.CreateExpectedPayment(c.Request.Context(), tenant, audit, c.GetHeader("Idempotency-Key"), ingestion.CreateExpectedPaymentInput{
			ProviderAccountID:   request.ProviderAccountID,
			MerchantOrderRef:    request.MerchantOrderRef,
			MerchantInvoiceRef:  request.MerchantInvoiceRef,
			MerchantExpectedRef: request.MerchantExpectedRef,
			ExpectedAmountMinor: request.ExpectedAmountMinor,
			Currency:            request.Currency,
			DueAt:               request.DueAt,
		})
		if err != nil {
			handleExpectedPaymentError(c, logger, "create expected payment failed", err)
			return
		}
		c.Data(result.Status, "application/json; charset=utf-8", result.Body)
	}
}

func handleExpectedPaymentError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *ingestion.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, ingestion.ErrIdempotencyConflict):
		Abort(c, stdhttp.StatusConflict, CodeIdempotencyConflict, "idempotency key reused with a different payload")
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}
