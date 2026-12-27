package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/exception"
	"github.com/hiljaker/forsetti/internal/payout"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ExceptionService interface {
	List(ctx context.Context, tenant repository.Tenant, viewer exception.Viewer, input exception.ListInput) (exception.ListResult, error)
	Get(ctx context.Context, tenant repository.Tenant, viewer exception.Viewer, id uuid.UUID) (exception.Detail, error)
	Assign(ctx context.Context, tenant repository.Tenant, viewer exception.Viewer, audit repository.AuditInfo, id uuid.UUID, input exception.AssignInput) (domain.ExceptionCase, error)
	SubmitAction(ctx context.Context, tenant repository.Tenant, viewer exception.Viewer, audit repository.AuditInfo, id uuid.UUID, input exception.ActionInput) (exception.ActionResult, error)
	RequestApproval(ctx context.Context, tenant repository.Tenant, viewer exception.Viewer, audit repository.AuditInfo, id uuid.UUID, input exception.ActionInput) (exception.ActionResult, error)
	RequestReopen(ctx context.Context, tenant repository.Tenant, viewer exception.Viewer, audit repository.AuditInfo, id uuid.UUID, input exception.ReopenInput) (exception.ReopenResult, error)
}

type assignExceptionRequest struct {
	AssigneeID string `json:"assignee_id"`
	Note       string `json:"note"`
}

type exceptionActionRequest struct {
	ResolutionType string          `json:"resolution_type"`
	ReasonCode     string          `json:"reason_code"`
	Note           string          `json:"note"`
	Evidence       json.RawMessage `json:"evidence"`
}

type exceptionReopenRequest struct {
	Reason   string          `json:"reason"`
	Evidence json.RawMessage `json:"evidence"`
}

type exceptionActionResultResponse struct {
	exceptionSummaryResponse
	ApprovalID *uuid.UUID `json:"approval_id,omitempty"`
}

type exceptionSummaryResponse struct {
	ID                   uuid.UUID       `json:"id"`
	Layer                string          `json:"layer"`
	Type                 string          `json:"type"`
	ReasonCode           string          `json:"reason_code"`
	Severity             string          `json:"severity"`
	Status               string          `json:"status"`
	EntityType           string          `json:"entity_type"`
	EntityID             uuid.UUID       `json:"entity_id"`
	AmountMinor          *int64          `json:"amount_minor,omitempty"`
	Currency             string          `json:"currency"`
	AssigneeID           *uuid.UUID      `json:"assignee_id,omitempty"`
	RunID                *uuid.UUID      `json:"run_id,omitempty"`
	OpenedAt             time.Time       `json:"opened_at"`
	DueAt                *time.Time      `json:"due_at,omitempty"`
	ResolvedAt           *time.Time      `json:"resolved_at,omitempty"`
	ClosedAt             *time.Time      `json:"closed_at,omitempty"`
	ResolutionType       *string         `json:"resolution_type,omitempty"`
	ResolutionNote       *string         `json:"resolution_note,omitempty"`
	ResolutionReasonCode *string         `json:"resolution_reason_code,omitempty"`
	ResolutionEvidence   json.RawMessage `json:"resolution_evidence,omitempty"`
	AgingDays            int             `json:"aging_days"`
	AgingBucket          string          `json:"aging_bucket"`
	IsOverdue            bool            `json:"is_overdue"`
	IsEscalated          bool            `json:"is_escalated"`
}

type exceptionActionResponse struct {
	ID        uuid.UUID       `json:"id"`
	Action    string          `json:"action"`
	ActorType string          `json:"actor_type"`
	ActorID   *uuid.UUID      `json:"actor_id,omitempty"`
	Note      string          `json:"note,omitempty"`
	Before    json.RawMessage `json:"before,omitempty"`
	After     json.RawMessage `json:"after,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
}

type exceptionDetailResponse struct {
	exceptionSummaryResponse
	Evidence json.RawMessage           `json:"evidence"`
	Merchant exceptionMerchantResponse `json:"merchant"`
	Provider exceptionProviderResponse `json:"provider"`
	Bank     exceptionBankResponse     `json:"bank"`
	Actions  []exceptionActionResponse `json:"actions"`
	Audit    []auditEventResponse      `json:"audit"`
}

type exceptionMerchantResponse struct {
	ExpectedPayment *expectedPaymentDetailResponse `json:"expected_payment,omitempty"`
	PaymentAttempts []paymentAttemptResponse       `json:"payment_attempts"`
	FinancialEntry  *financialEntryResponse        `json:"financial_entry,omitempty"`
}

type expectedPaymentDetailResponse struct {
	ID                     uuid.UUID `json:"id"`
	ProviderAccountID      uuid.UUID `json:"provider_account_id"`
	MerchantOrderRef       *string   `json:"merchant_order_ref,omitempty"`
	MerchantInvoiceRef     *string   `json:"merchant_invoice_ref,omitempty"`
	MerchantExpectedRef    *string   `json:"merchant_expected_ref,omitempty"`
	ExpectedAmountMinor    int64     `json:"expected_amount_minor"`
	Currency               string    `json:"currency"`
	Status                 string    `json:"status"`
	ReconciliationStatus   string    `json:"reconciliation_status"`
	AmountAllocatedMinor   int64     `json:"amount_allocated_minor"`
	AmountUnallocatedMinor int64     `json:"amount_unallocated_minor"`
	DueAt                  time.Time `json:"due_at"`
	CreatedAt              time.Time `json:"created_at"`
}

type paymentAttemptResponse struct {
	ID                   uuid.UUID  `json:"id"`
	ExpectedPaymentID    uuid.UUID  `json:"expected_payment_id"`
	AttemptRef           string     `json:"attempt_ref"`
	ProviderIntentRef    *string    `json:"provider_intent_ref,omitempty"`
	PaymentMethod        string     `json:"payment_method"`
	RequestedAmountMinor int64      `json:"requested_amount_minor"`
	Currency             string     `json:"currency"`
	Status               string     `json:"status"`
	CreatedAt            time.Time  `json:"created_at"`
	CompletedAt          *time.Time `json:"completed_at,omitempty"`
}

type financialEntryResponse struct {
	ID                    uuid.UUID  `json:"id"`
	ProviderAccountID     uuid.UUID  `json:"provider_account_id"`
	ProviderTransactionID *uuid.UUID `json:"provider_transaction_id,omitempty"`
	EntryType             string     `json:"entry_type"`
	Direction             string     `json:"direction"`
	AmountMinor           int64      `json:"amount_minor"`
	Currency              string     `json:"currency"`
	OccurredAt            time.Time  `json:"occurred_at"`
	EffectiveDate         string     `json:"effective_date"`
	Status                string     `json:"status"`
	SourceKey             string     `json:"source_key"`
	CreatedAt             time.Time  `json:"created_at"`
}

type exceptionProviderResponse struct {
	ProviderAccount      *providerAccountResponse      `json:"provider_account,omitempty"`
	ProviderTransactions []providerTransactionResponse `json:"provider_transactions"`
	SettlementBatch      *settlementBatchResponse      `json:"settlement_batch,omitempty"`
	Payout               *payout.Response              `json:"payout,omitempty"`
}

type providerTransactionResponse struct {
	ID                    uuid.UUID  `json:"id"`
	ProviderAccountID     uuid.UUID  `json:"provider_account_id"`
	PaymentAttemptID      *uuid.UUID `json:"payment_attempt_id,omitempty"`
	ProviderTransactionID string     `json:"provider_transaction_id"`
	Type                  string     `json:"type"`
	AmountMinor           int64      `json:"amount_minor"`
	Currency              string     `json:"currency"`
	StatusRaw             string     `json:"status_raw"`
	AuthorizationStatus   string     `json:"authorization_status"`
	CaptureStatus         string     `json:"capture_status"`
	SettlementStatus      string     `json:"settlement_status"`
	ReconciliationStatus  string     `json:"reconciliation_status"`
	OccurredAt            time.Time  `json:"occurred_at"`
	SettledAt             *time.Time `json:"settled_at,omitempty"`
}

type settlementBatchResponse struct {
	ID                uuid.UUID                `json:"id"`
	ProviderAccountID uuid.UUID                `json:"provider_account_id"`
	BatchRef          *string                  `json:"batch_ref,omitempty"`
	PeriodStart       string                   `json:"period_start"`
	PeriodEnd         string                   `json:"period_end"`
	Currency          string                   `json:"currency"`
	GrossMinor        int64                    `json:"gross_minor"`
	FeeMinor          int64                    `json:"fee_minor"`
	TaxMinor          int64                    `json:"tax_minor"`
	NetMinor          int64                    `json:"net_minor"`
	CarryForwardMinor int64                    `json:"carry_forward_minor"`
	Status            string                   `json:"status"`
	OccurredAt        time.Time                `json:"occurred_at"`
	CreatedAt         time.Time                `json:"created_at"`
	Lines             []settlementLineResponse `json:"lines"`
}

type settlementLineResponse struct {
	ID               uuid.UUID `json:"id"`
	FinancialEntryID uuid.UUID `json:"financial_entry_id"`
	AmountMinor      int64     `json:"amount_minor"`
	Type             string    `json:"type"`
	Direction        string    `json:"direction"`
	CreatedAt        time.Time `json:"created_at"`
}

type exceptionBankResponse struct {
	BankAccount          *bankAccountResponse         `json:"bank_account,omitempty"`
	BankStatement        *bankStatementResponse       `json:"bank_statement,omitempty"`
	BankStatementEntries []bankStatementEntryResponse `json:"bank_statement_entries"`
	BankEntries          []bankEntryResponse          `json:"bank_entries"`
}

type bankStatementResponse struct {
	ID            uuid.UUID `json:"id"`
	BankAccountID uuid.UUID `json:"bank_account_id"`
	StatementRef  string    `json:"statement_ref"`
	PeriodStart   string    `json:"period_start"`
	PeriodEnd     string    `json:"period_end"`
	Status        string    `json:"status"`
	ImportedAt    time.Time `json:"imported_at"`
}

type bankStatementEntryResponse struct {
	ID              uuid.UUID `json:"id"`
	BankStatementID uuid.UUID `json:"bank_statement_id"`
	RowNumber       int       `json:"row_number"`
	ValueDate       *string   `json:"value_date,omitempty"`
	BookingDate     *string   `json:"booking_date,omitempty"`
	EffectiveDate   string    `json:"effective_date"`
	Direction       string    `json:"direction"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	Reference       string    `json:"reference,omitempty"`
	Description     string    `json:"description,omitempty"`
	BalanceMinor    *int64    `json:"balance_minor,omitempty"`
	Status          string    `json:"status"`
}

func handleListExceptions(service ExceptionService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, viewer, ok := exceptionRequestContext(c)
		if !ok {
			return
		}
		input := exception.ListInput{
			Layer:    strings.TrimSpace(c.Query("layer")),
			Type:     strings.TrimSpace(c.Query("type")),
			Severity: strings.TrimSpace(c.Query("severity")),
			Status:   strings.TrimSpace(c.Query("status")),
			Cursor:   c.Query("cursor"),
		}
		if raw := strings.TrimSpace(c.Query("assignee_id")); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "assignee_id", Message: "must be a valid UUID"}})
				return
			}
			input.AssigneeID = &id
		}
		if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
			limit, err := parseLimit(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "limit", Message: "must be between 1 and 200"}})
				return
			}
			input.Limit = limit
		}
		result, err := service.List(c.Request.Context(), tenant, viewer, input)
		if err != nil {
			handleExceptionError(c, logger, "list exceptions failed", err)
			return
		}
		now := time.Now().UTC()
		items := make([]exceptionSummaryResponse, 0, len(result.Exceptions))
		for _, item := range result.Exceptions {
			items = append(items, exceptionSummaryResponseFrom(item, now))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nullableCursor(result.NextCursor)})
	}
}

func handleGetException(service ExceptionService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, viewer, ok := exceptionRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		detail, err := service.Get(c.Request.Context(), tenant, viewer, id)
		if err != nil {
			handleExceptionError(c, logger, "get exception failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, exceptionDetailResponseFrom(detail, time.Now().UTC()))
	}
}

func handleAssignException(service ExceptionService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, viewer, ok := exceptionRequestContext(c)
		if !ok {
			return
		}
		audit, ok := exceptionAuditInfo(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		var request assignExceptionRequest
		if c.Request.ContentLength != 0 {
			if err := c.ShouldBindJSON(&request); err != nil {
				AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
				return
			}
		}
		var assigneeID *uuid.UUID
		if raw := strings.TrimSpace(request.AssigneeID); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "assignee_id", Message: "must be a valid UUID"}})
				return
			}
			assigneeID = &parsed
		}
		updated, err := service.Assign(c.Request.Context(), tenant, viewer, audit, id, exception.AssignInput{
			AssigneeID: assigneeID,
			Note:       request.Note,
		})
		if err != nil {
			handleExceptionError(c, logger, "assign exception failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, exceptionSummaryResponseFrom(updated, time.Now().UTC()))
	}
}

func handleExceptionAction(service ExceptionService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, viewer, ok := exceptionRequestContext(c)
		if !ok {
			return
		}
		audit, ok := exceptionAuditInfo(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		var request exceptionActionRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		result, err := service.SubmitAction(c.Request.Context(), tenant, viewer, audit, id, exception.ActionInput{
			ResolutionType: request.ResolutionType,
			ReasonCode:     request.ReasonCode,
			Note:           request.Note,
			Evidence:       request.Evidence,
		})
		if err != nil {
			handleExceptionError(c, logger, "submit exception action failed", err)
			return
		}
		response := exceptionActionResultResponse{exceptionSummaryResponse: exceptionSummaryResponseFrom(result.Exception, time.Now().UTC())}
		if result.Approval != nil {
			response.ApprovalID = &result.Approval.ID
			c.JSON(stdhttp.StatusAccepted, response)
			return
		}
		c.JSON(stdhttp.StatusOK, response)
	}
}

func handleExceptionRequestApproval(service ExceptionService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, viewer, ok := exceptionRequestContext(c)
		if !ok {
			return
		}
		audit, ok := exceptionAuditInfo(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		var request exceptionActionRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		result, err := service.RequestApproval(c.Request.Context(), tenant, viewer, audit, id, exception.ActionInput{
			ResolutionType: request.ResolutionType,
			ReasonCode:     request.ReasonCode,
			Note:           request.Note,
			Evidence:       request.Evidence,
		})
		if err != nil {
			handleExceptionError(c, logger, "request exception approval failed", err)
			return
		}
		response := exceptionActionResultResponse{exceptionSummaryResponse: exceptionSummaryResponseFrom(result.Exception, time.Now().UTC())}
		if result.Approval != nil {
			response.ApprovalID = &result.Approval.ID
		}
		c.JSON(stdhttp.StatusAccepted, response)
	}
}

func handleExceptionReopen(service ExceptionService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, viewer, ok := exceptionRequestContext(c)
		if !ok {
			return
		}
		audit, ok := exceptionAuditInfo(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		var request exceptionReopenRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		result, err := service.RequestReopen(c.Request.Context(), tenant, viewer, audit, id, exception.ReopenInput{
			Reason:   request.Reason,
			Evidence: request.Evidence,
		})
		if err != nil {
			handleExceptionError(c, logger, "request exception reopen failed", err)
			return
		}
		response := exceptionActionResultResponse{exceptionSummaryResponse: exceptionSummaryResponseFrom(result.Exception, time.Now().UTC())}
		approvalID := result.Approval.ID
		response.ApprovalID = &approvalID
		c.JSON(stdhttp.StatusAccepted, response)
	}
}

func exceptionAuditInfo(c *gin.Context) (repository.AuditInfo, bool) {
	actorType, actorID, ok := requestAuditActor(c)
	if !ok {
		return repository.AuditInfo{}, false
	}
	return repository.AuditInfo{
		ActorType: actorType,
		ActorID:   actorID,
		RequestID: RequestID(c),
	}, true
}

func exceptionRequestContext(c *gin.Context) (repository.Tenant, exception.Viewer, bool) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return repository.Tenant{}, exception.Viewer{}, false
	}
	tenant, err := repository.NewTenant(principal.Organization.ID)
	if err != nil {
		AbortInternal(c)
		return repository.Tenant{}, exception.Viewer{}, false
	}
	var userID *uuid.UUID
	if principal.User.ID != uuid.Nil {
		id := principal.User.ID
		userID = &id
	}
	return tenant, exception.Viewer{UserID: userID, Roles: principal.Roles}, true
}

func handleExceptionError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *exception.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, exception.ErrForbidden):
		AbortForbidden(c)
	case errors.Is(err, exception.ErrForceMatchForbidden):
		AbortUnprocessable(c, "force match is not allowed; submit a resolution with evidence")
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrExceptionAssignmentNotAllowed):
		AbortStateConflict(c, "exception cannot be assigned in its current status")
	case errors.Is(err, repository.ErrExceptionResolutionNotAllowed):
		AbortStateConflict(c, "exception cannot be resolved in its current status")
	case errors.Is(err, repository.ErrExceptionReopenNotAllowed):
		AbortStateConflict(c, "exception cannot be reopened in its current status")
	case errors.Is(err, repository.ErrConflict):
		AbortStateConflict(c, "exception already has a pending approval")
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func exceptionSummaryResponseFrom(exception domain.ExceptionCase, now time.Time) exceptionSummaryResponse {
	age := domain.ExceptionAge(exception, now)
	var resolutionEvidence json.RawMessage
	if exception.ResolutionType != nil && len(exception.ResolutionEvidence) > 0 && string(exception.ResolutionEvidence) != "{}" {
		resolutionEvidence = exception.ResolutionEvidence
	}
	return exceptionSummaryResponse{
		ID:                   exception.ID,
		Layer:                string(exception.Layer),
		Type:                 exception.Type,
		ReasonCode:           exception.ReasonCode,
		Severity:             string(exception.Severity),
		Status:               string(exception.Status),
		EntityType:           exception.EntityType,
		EntityID:             exception.EntityID,
		AmountMinor:          exception.AmountMinor,
		Currency:             exception.Currency,
		AssigneeID:           exception.AssigneeID,
		RunID:                exception.RunID,
		OpenedAt:             exception.OpenedAt,
		DueAt:                exception.DueAt,
		ResolvedAt:           exception.ResolvedAt,
		ClosedAt:             exception.ClosedAt,
		ResolutionType:       exception.ResolutionType,
		ResolutionNote:       exception.ResolutionNote,
		ResolutionReasonCode: exception.ResolutionReasonCode,
		ResolutionEvidence:   resolutionEvidence,
		AgingDays:            int(age / (24 * time.Hour)),
		AgingBucket:          string(domain.ExceptionAgingBucketFor(age)),
		IsOverdue:            domain.ExceptionIsOverdue(exception, now),
		IsEscalated:          domain.ExceptionIsEscalated(exception, now),
	}
}

func exceptionDetailResponseFrom(detail exception.Detail, now time.Time) exceptionDetailResponse {
	response := exceptionDetailResponse{
		exceptionSummaryResponse: exceptionSummaryResponseFrom(detail.Exception, now),
		Evidence:                 detail.Exception.Evidence,
		Merchant: exceptionMerchantResponse{
			PaymentAttempts: make([]paymentAttemptResponse, 0, len(detail.Merchant.PaymentAttempts)),
		},
		Provider: exceptionProviderResponse{
			ProviderTransactions: make([]providerTransactionResponse, 0, len(detail.Provider.ProviderTransactions)),
		},
		Bank: exceptionBankResponse{
			BankStatementEntries: make([]bankStatementEntryResponse, 0, len(detail.Bank.BankStatementEntries)),
			BankEntries:          make([]bankEntryResponse, 0, len(detail.Bank.BankEntries)),
		},
		Actions: make([]exceptionActionResponse, 0, len(detail.Actions)),
		Audit:   make([]auditEventResponse, 0, len(detail.AuditEvents)),
	}
	if len(response.Evidence) == 0 {
		response.Evidence = json.RawMessage(`{}`)
	}
	if detail.Merchant.ExpectedPayment != nil {
		value := expectedPaymentDetailResponseFrom(*detail.Merchant.ExpectedPayment)
		response.Merchant.ExpectedPayment = &value
	}
	for _, attempt := range detail.Merchant.PaymentAttempts {
		response.Merchant.PaymentAttempts = append(response.Merchant.PaymentAttempts, paymentAttemptResponseFrom(attempt))
	}
	if detail.Merchant.FinancialEntry != nil {
		value := financialEntryResponseFrom(*detail.Merchant.FinancialEntry)
		response.Merchant.FinancialEntry = &value
	}
	if detail.Provider.ProviderAccount != nil {
		value := providerAccountResponseFrom(*detail.Provider.ProviderAccount)
		response.Provider.ProviderAccount = &value
	}
	for _, transaction := range detail.Provider.ProviderTransactions {
		response.Provider.ProviderTransactions = append(response.Provider.ProviderTransactions, providerTransactionResponseFrom(transaction))
	}
	if detail.Provider.SettlementBatch != nil {
		value := settlementBatchResponseFrom(*detail.Provider.SettlementBatch)
		response.Provider.SettlementBatch = &value
	}
	if detail.Provider.Payout != nil {
		value := payout.ResponseFrom(*detail.Provider.Payout)
		response.Provider.Payout = &value
	}
	if detail.Bank.BankAccount != nil {
		value := bankAccountResponseFrom(*detail.Bank.BankAccount)
		response.Bank.BankAccount = &value
	}
	if detail.Bank.BankStatement != nil {
		value := bankStatementResponseFrom(*detail.Bank.BankStatement)
		response.Bank.BankStatement = &value
	}
	for _, entry := range detail.Bank.BankStatementEntries {
		response.Bank.BankStatementEntries = append(response.Bank.BankStatementEntries, bankStatementEntryResponseFrom(entry))
	}
	for _, entry := range detail.Bank.BankEntries {
		response.Bank.BankEntries = append(response.Bank.BankEntries, bankEntryResponseFrom(entry))
	}
	for _, action := range detail.Actions {
		response.Actions = append(response.Actions, exceptionActionResponseFrom(action))
	}
	for _, event := range detail.AuditEvents {
		response.Audit = append(response.Audit, auditEventResponseFrom(event))
	}
	return response
}

func expectedPaymentDetailResponseFrom(payment domain.ExpectedPayment) expectedPaymentDetailResponse {
	return expectedPaymentDetailResponse{
		ID:                     payment.ID,
		ProviderAccountID:      payment.ProviderAccountID,
		MerchantOrderRef:       payment.MerchantOrderRef,
		MerchantInvoiceRef:     payment.MerchantInvoiceRef,
		MerchantExpectedRef:    payment.MerchantExpectedRef,
		ExpectedAmountMinor:    payment.ExpectedAmountMinor,
		Currency:               payment.Currency,
		Status:                 string(payment.Status),
		ReconciliationStatus:   string(payment.ReconciliationStatus),
		AmountAllocatedMinor:   payment.AmountAllocatedMinor,
		AmountUnallocatedMinor: payment.AmountUnallocatedMinor,
		DueAt:                  payment.DueAt,
		CreatedAt:              payment.CreatedAt,
	}
}

func paymentAttemptResponseFrom(attempt domain.PaymentAttempt) paymentAttemptResponse {
	return paymentAttemptResponse{
		ID:                   attempt.ID,
		ExpectedPaymentID:    attempt.ExpectedPaymentID,
		AttemptRef:           attempt.AttemptRef,
		ProviderIntentRef:    attempt.ProviderIntentRef,
		PaymentMethod:        attempt.PaymentMethod,
		RequestedAmountMinor: attempt.RequestedAmountMinor,
		Currency:             attempt.Currency,
		Status:               string(attempt.Status),
		CreatedAt:            attempt.CreatedAt,
		CompletedAt:          attempt.CompletedAt,
	}
}

func financialEntryResponseFrom(entry domain.FinancialEntry) financialEntryResponse {
	return financialEntryResponse{
		ID:                    entry.ID,
		ProviderAccountID:     entry.ProviderAccountID,
		ProviderTransactionID: entry.ProviderTransactionID,
		EntryType:             string(entry.EntryType),
		Direction:             string(entry.Direction),
		AmountMinor:           entry.AmountMinor,
		Currency:              entry.Currency,
		OccurredAt:            entry.OccurredAt,
		EffectiveDate:         entry.EffectiveDate.UTC().Format("2006-01-02"),
		Status:                string(entry.Status),
		SourceKey:             entry.SourceKey,
		CreatedAt:             entry.CreatedAt,
	}
}

func providerTransactionResponseFrom(transaction domain.ProviderTransaction) providerTransactionResponse {
	return providerTransactionResponse{
		ID:                    transaction.ID,
		ProviderAccountID:     transaction.ProviderAccountID,
		PaymentAttemptID:      transaction.PaymentAttemptID,
		ProviderTransactionID: transaction.ProviderTransactionID,
		Type:                  string(transaction.Type),
		AmountMinor:           transaction.AmountMinor,
		Currency:              transaction.Currency,
		StatusRaw:             transaction.StatusRaw,
		AuthorizationStatus:   string(transaction.AuthorizationStatus),
		CaptureStatus:         string(transaction.CaptureStatus),
		SettlementStatus:      string(transaction.SettlementStatus),
		ReconciliationStatus:  string(transaction.ReconciliationStatus),
		OccurredAt:            transaction.OccurredAt,
		SettledAt:             transaction.SettledAt,
	}
}

func settlementBatchResponseFrom(detail domain.SettlementBatchDetail) settlementBatchResponse {
	batch := detail.Batch
	lines := make([]settlementLineResponse, 0, len(detail.Lines))
	for _, line := range detail.Lines {
		lines = append(lines, settlementLineResponse{
			ID:               line.ID,
			FinancialEntryID: line.FinancialEntryID,
			AmountMinor:      line.AmountMinor,
			Type:             string(line.Type),
			Direction:        string(line.Direction),
			CreatedAt:        line.CreatedAt,
		})
	}
	return settlementBatchResponse{
		ID:                batch.ID,
		ProviderAccountID: batch.ProviderAccountID,
		BatchRef:          batch.BatchRef,
		PeriodStart:       batch.PeriodStart.UTC().Format("2006-01-02"),
		PeriodEnd:         batch.PeriodEnd.UTC().Format("2006-01-02"),
		Currency:          batch.Currency,
		GrossMinor:        batch.GrossMinor,
		FeeMinor:          batch.FeeMinor,
		TaxMinor:          batch.TaxMinor,
		NetMinor:          batch.NetMinor,
		CarryForwardMinor: batch.CarryForwardMinor,
		Status:            string(batch.Status),
		OccurredAt:        batch.OccurredAt,
		CreatedAt:         batch.CreatedAt,
		Lines:             lines,
	}
}

func bankStatementResponseFrom(statement domain.BankStatement) bankStatementResponse {
	return bankStatementResponse{
		ID:            statement.ID,
		BankAccountID: statement.BankAccountID,
		StatementRef:  statement.StatementRef,
		PeriodStart:   statement.PeriodStart.UTC().Format("2006-01-02"),
		PeriodEnd:     statement.PeriodEnd.UTC().Format("2006-01-02"),
		Status:        string(statement.Status),
		ImportedAt:    statement.ImportedAt,
	}
}

func bankStatementEntryResponseFrom(entry domain.BankStatementEntry) bankStatementEntryResponse {
	return bankStatementEntryResponse{
		ID:              entry.ID,
		BankStatementID: entry.BankStatementID,
		RowNumber:       entry.RowNumber,
		ValueDate:       formatOptionalDate(entry.ValueDate),
		BookingDate:     formatOptionalDate(entry.BookingDate),
		EffectiveDate:   entry.EffectiveDate.UTC().Format("2006-01-02"),
		Direction:       string(entry.Direction),
		AmountMinor:     entry.AmountMinor,
		Currency:        entry.Currency,
		Reference:       entry.Reference,
		Description:     entry.Description,
		BalanceMinor:    entry.BalanceMinor,
		Status:          entry.Status,
	}
}

func exceptionActionResponseFrom(action domain.ExceptionAction) exceptionActionResponse {
	return exceptionActionResponse{
		ID:        action.ID,
		Action:    action.Action,
		ActorType: string(action.ActorType),
		ActorID:   action.ActorID,
		Note:      action.Note,
		Before:    action.Before,
		After:     action.After,
		CreatedAt: action.CreatedAt,
	}
}

func formatOptionalDate(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format("2006-01-02")
	return &formatted
}
