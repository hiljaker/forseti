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

	"github.com/hiljaker/forsetti/internal/bank"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type BankService interface {
	List(ctx context.Context, tenant repository.Tenant, input bank.ListInput) ([]domain.BankEntry, error)
	Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.BankEntry, error)
	NetBankCredit(ctx context.Context, tenant repository.Tenant, bankAccountID uuid.UUID, from, to time.Time) (bank.NetBankCredit, error)
	Classify(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input bank.ClassifyInput) (domain.BankEntry, error)
}

type bankEntryClassifyRequest struct {
	EntryType string `json:"entry_type"`
	PayoutID  string `json:"payout_id"`
	Reason    string `json:"reason"`
}

type bankEntryResponse struct {
	ID               uuid.UUID  `json:"id"`
	BankAccountID    uuid.UUID  `json:"bank_account_id"`
	StatementEntryID *uuid.UUID `json:"statement_entry_id,omitempty"`
	EntryType        string     `json:"entry_type"`
	Direction        string     `json:"direction"`
	AmountMinor      int64      `json:"amount_minor"`
	Currency         string     `json:"currency"`
	EffectiveDate    string     `json:"effective_date"`
	Reference        string     `json:"reference"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
}

type bankSummaryResponse struct {
	BankAccountID         uuid.UUID `json:"bank_account_id"`
	Currency              string    `json:"currency"`
	From                  string    `json:"from"`
	To                    string    `json:"to"`
	BankCreditMinor       int64     `json:"bank_credit_minor"`
	BankFeeMinor          int64     `json:"bank_fee_minor"`
	BankReturnMinor       int64     `json:"bank_return_minor"`
	AdjustmentCreditMinor int64     `json:"adjustment_credit_minor"`
	AdjustmentDebitMinor  int64     `json:"adjustment_debit_minor"`
	NetBankCreditMinor    int64     `json:"net_bank_credit_minor"`
}

func handleListBankEntries(service BankService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		input := bank.ListInput{Limit: 100}
		if raw := strings.TrimSpace(c.Query("bank_account_id")); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "bank_account_id", Message: "must be a valid UUID"}})
				return
			}
			input.BankAccountID = &id
		}
		if raw := strings.TrimSpace(c.Query("entry_type")); raw != "" {
			input.EntryType = &raw
		}
		if raw := strings.TrimSpace(c.Query("status")); raw != "" {
			input.Status = &raw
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
		items, err := service.List(c.Request.Context(), tenant, input)
		if err != nil {
			handleBankError(c, logger, "list bank entries failed", err)
			return
		}
		response := make([]bankEntryResponse, 0, len(items))
		for _, item := range items {
			response = append(response, bankEntryResponseFrom(item))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": response, "next_cursor": nil})
	}
}

func handleGetBankEntry(service BankService, logger *slog.Logger) gin.HandlerFunc {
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
		item, err := service.Get(c.Request.Context(), tenant, id)
		if err != nil {
			handleBankError(c, logger, "get bank entry failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, bankEntryResponseFrom(item))
	}
}

func handleClassifyBankEntry(service BankService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := importRequestContext(c)
		if !ok {
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortNotFound(c)
			return
		}
		var request bankEntryClassifyRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		item, err := service.Classify(c.Request.Context(), tenant, repository.AuditInfo{
			ActorType: audit.ActorType,
			ActorID:   audit.ActorID,
			RequestID: audit.RequestID,
		}, id, bank.ClassifyInput{
			EntryType: request.EntryType,
			PayoutID:  request.PayoutID,
			Reason:    request.Reason,
		})
		if err != nil {
			handleBankError(c, logger, "classify bank entry failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, bankEntryResponseFrom(item))
	}
}

func handleBankNetCredit(service BankService, logger *slog.Logger) gin.HandlerFunc {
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
		from, ok := parseDateQuery(c, "from")
		if !ok {
			return
		}
		to, ok := parseDateQuery(c, "to")
		if !ok {
			return
		}
		summary, err := service.NetBankCredit(c.Request.Context(), tenant, id, from, to)
		if err != nil {
			handleBankError(c, logger, "bank net credit failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, bankSummaryResponse{
			BankAccountID:         summary.BankAccountID,
			Currency:              summary.Currency,
			From:                  summary.From.Format("2006-01-02"),
			To:                    summary.To.Format("2006-01-02"),
			BankCreditMinor:       summary.BankCreditMinor,
			BankFeeMinor:          summary.BankFeeMinor,
			BankReturnMinor:       summary.BankReturnMinor,
			AdjustmentCreditMinor: summary.AdjustmentCreditMinor,
			AdjustmentDebitMinor:  summary.AdjustmentDebitMinor,
			NetBankCreditMinor:    summary.NetBankCreditMinor,
		})
	}
}

func bankEntryResponseFrom(entry domain.BankEntry) bankEntryResponse {
	return bankEntryResponse{
		ID:               entry.ID,
		BankAccountID:    entry.BankAccountID,
		StatementEntryID: entry.StatementEntryID,
		EntryType:        string(entry.EntryType),
		Direction:        string(entry.Direction),
		AmountMinor:      entry.AmountMinor,
		Currency:         entry.Currency,
		EffectiveDate:    entry.EffectiveDate.Format("2006-01-02"),
		Reference:        entry.Reference,
		Status:           entry.Status,
		CreatedAt:        entry.CreatedAt,
	}
}

func handleBankError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *bank.ValidationError
	switch {
	case errors.As(err, &validation):
		AbortValidation(c, []FieldError{{Field: validation.Field, Message: validation.Message}})
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrInvalidReference), errors.Is(err, repository.ErrOverAllocation):
		AbortStateConflict(c, "bank entry classification is invalid for the current state")
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func parseDateQuery(c *gin.Context, name string) (time.Time, bool) {
	raw := strings.TrimSpace(c.Query(name))
	date, err := time.Parse("2006-01-02", raw)
	if err != nil {
		AbortValidation(c, []FieldError{{Field: name, Message: "must be a date (YYYY-MM-DD)"}})
		return time.Time{}, false
	}
	return date, true
}
