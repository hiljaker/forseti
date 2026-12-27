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
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/reserve"
)

type ReserveService interface {
	ListBalances(ctx context.Context, tenant repository.Tenant, input reserve.ListBalancesInput) ([]domain.ReserveBalance, error)
	ListMovements(ctx context.Context, tenant repository.Tenant, input reserve.ListMovementsInput) ([]domain.ReserveMovement, error)
	Reconcile(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input reserve.ReconcileInput) (repository.ReserveReconciliation, error)
}

type reserveBalanceResponse struct {
	ProviderAccountID uuid.UUID `json:"provider_account_id"`
	Currency          string    `json:"currency"`
	AsOf              string    `json:"as_of"`
	HoldsMinor        int64     `json:"holds_minor"`
	ReleasesMinor     int64     `json:"releases_minor"`
	ApplicationsMinor int64     `json:"applications_minor"`
	AdjustmentsMinor  int64     `json:"adjustments_minor"`
	BalanceMinor      int64     `json:"balance_minor"`
	CarryForwardMinor int64     `json:"carry_forward_minor"`
}

type reserveMovementResponse struct {
	ID                     uuid.UUID  `json:"id"`
	ProviderAccountID      uuid.UUID  `json:"provider_account_id"`
	ReservePolicyID        uuid.UUID  `json:"reserve_policy_id"`
	MovementType           string     `json:"movement_type"`
	Direction              string     `json:"direction"`
	AmountMinor            int64      `json:"amount_minor"`
	Currency               string     `json:"currency"`
	EffectiveDate          string     `json:"effective_date"`
	ReleaseEligibleAt      *string    `json:"release_eligible_at,omitempty"`
	Status                 string     `json:"status"`
	PayoutID               *uuid.UUID `json:"payout_id,omitempty"`
	FinancialEntryID       uuid.UUID  `json:"financial_entry_id"`
	SourceFinancialEntryID *uuid.UUID `json:"source_financial_entry_id,omitempty"`
	SourceMovementID       *uuid.UUID `json:"source_movement_id,omitempty"`
	SourceKey              string     `json:"source_key"`
	CreatedAt              time.Time  `json:"created_at"`
}

type reserveReconcileRequest struct {
	ProviderAccountID    string `json:"provider_account_id"`
	Currency             string `json:"currency"`
	ReportedBalanceMinor *int64 `json:"reported_balance_minor"`
	AsOf                 string `json:"as_of"`
}

type reserveReconcileResponse struct {
	ProviderAccountID    uuid.UUID  `json:"provider_account_id"`
	Currency             string     `json:"currency"`
	AsOf                 string     `json:"as_of"`
	InternalBalanceMinor int64      `json:"internal_balance_minor"`
	ReportedBalanceMinor int64      `json:"reported_balance_minor"`
	VarianceMinor        int64      `json:"variance_minor"`
	Matched              bool       `json:"matched"`
	ExceptionID          *uuid.UUID `json:"exception_id,omitempty"`
}

func handleListReserveBalances(service ReserveService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		input := reserve.ListBalancesInput{
			AsOf: time.Now().UTC(),
		}
		if raw := strings.TrimSpace(c.Query("provider_account_id")); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
				return
			}
			input.ProviderAccountID = &id
		}
		if raw := strings.TrimSpace(c.Query("currency")); raw != "" {
			if len(raw) != 3 {
				AbortValidation(c, []FieldError{{Field: "currency", Message: "must be a 3-letter currency"}})
				return
			}
			input.Currency = raw
		}
		if raw := strings.TrimSpace(c.Query("as_of")); raw != "" {
			date, err := time.Parse("2006-01-02", raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "as_of", Message: "must be a date (YYYY-MM-DD)"}})
				return
			}
			input.AsOf = date
		}
		balances, err := service.ListBalances(c.Request.Context(), tenant, input)
		if err != nil {
			handleReserveError(c, logger, "list reserve balances", err)
			return
		}
		items := make([]reserveBalanceResponse, 0, len(balances))
		for _, balance := range balances {
			items = append(items, reserveBalanceResponse{
				ProviderAccountID: balance.ProviderAccountID,
				Currency:          balance.Currency,
				AsOf:              input.AsOf.Format("2006-01-02"),
				HoldsMinor:        balance.HoldsMinor,
				ReleasesMinor:     balance.ReleasesMinor,
				ApplicationsMinor: balance.ApplicationsMinor,
				AdjustmentsMinor:  balance.AdjustmentsMinor,
				BalanceMinor:      balance.BalanceMinor,
				CarryForwardMinor: balance.CarryForwardMinor,
			})
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleListReserveMovements(service ReserveService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		input := reserve.ListMovementsInput{Limit: 50}
		if raw := strings.TrimSpace(c.Query("provider_account_id")); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
				return
			}
			input.ProviderAccountID = &id
		}
		if raw := strings.TrimSpace(c.Query("movement_type")); raw != "" {
			movementType := domain.ReserveMovementType(raw)
			switch movementType {
			case domain.ReserveMovementHold, domain.ReserveMovementRelease, domain.ReserveMovementApplication, domain.ReserveMovementAdjustment:
			default:
				AbortValidation(c, []FieldError{{Field: "movement_type", Message: "must be hold, release, application, or adjustment"}})
				return
			}
			input.MovementType = &movementType
		}
		if raw := strings.TrimSpace(c.Query("status")); raw != "" {
			status := domain.ReserveMovementStatus(raw)
			switch status {
			case domain.ReserveMovementStatusPending, domain.ReserveMovementStatusSettled, domain.ReserveMovementStatusReversed:
			default:
				AbortValidation(c, []FieldError{{Field: "status", Message: "must be pending, settled, or reversed"}})
				return
			}
			input.Status = &status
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
			if err != nil || limit < 1 || limit > 200 {
				AbortValidation(c, []FieldError{{Field: "limit", Message: "must be between 1 and 200"}})
				return
			}
			input.Limit = limit
		}
		movements, err := service.ListMovements(c.Request.Context(), tenant, input)
		if err != nil {
			handleReserveError(c, logger, "list reserve movements", err)
			return
		}
		items := make([]reserveMovementResponse, 0, len(movements))
		for _, movement := range movements {
			items = append(items, reserveMovementResponseFrom(movement))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleReconcileReserve(service ReserveService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		actorType, actorID, ok := requestAuditActor(c)
		if !ok {
			return
		}
		var request reserveReconcileRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		providerAccountID, err := uuid.Parse(strings.TrimSpace(request.ProviderAccountID))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
			return
		}
		currency := strings.ToUpper(strings.TrimSpace(request.Currency))
		if len(currency) != 3 {
			AbortValidation(c, []FieldError{{Field: "currency", Message: "must be a 3-letter currency"}})
			return
		}
		if request.ReportedBalanceMinor == nil {
			AbortValidation(c, []FieldError{{Field: "reported_balance_minor", Message: "is required"}})
			return
		}
		asOf, err := time.Parse("2006-01-02", strings.TrimSpace(request.AsOf))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "as_of", Message: "must be a date (YYYY-MM-DD)"}})
			return
		}
		result, err := service.Reconcile(c.Request.Context(), tenant, repository.AuditInfo{
			ActorType: actorType,
			ActorID:   actorID,
			RequestID: RequestID(c),
		}, reserve.ReconcileInput{
			ProviderAccountID:    providerAccountID,
			Currency:             currency,
			ReportedBalanceMinor: *request.ReportedBalanceMinor,
			AsOf:                 asOf,
		})
		if err != nil {
			handleReserveError(c, logger, "reconcile reserve balance", err)
			return
		}
		response := reserveReconcileResponse{
			ProviderAccountID:    result.Balance.ProviderAccountID,
			Currency:             result.Balance.Currency,
			AsOf:                 asOf.Format("2006-01-02"),
			InternalBalanceMinor: result.Balance.BalanceMinor,
			ReportedBalanceMinor: result.ReportedBalanceMinor,
			VarianceMinor:        result.VarianceMinor,
			Matched:              result.Matched,
		}
		if result.Exception != nil {
			id := result.Exception.ID
			response.ExceptionID = &id
		}
		c.JSON(stdhttp.StatusOK, response)
	}
}

func reserveMovementResponseFrom(movement domain.ReserveMovement) reserveMovementResponse {
	response := reserveMovementResponse{
		ID:                     movement.ID,
		ProviderAccountID:      movement.ProviderAccountID,
		ReservePolicyID:        movement.ReservePolicyID,
		MovementType:           string(movement.MovementType),
		Direction:              string(movement.Direction),
		AmountMinor:            movement.AmountMinor,
		Currency:               movement.Currency,
		EffectiveDate:          movement.EffectiveDate.Format("2006-01-02"),
		Status:                 string(movement.Status),
		PayoutID:               movement.PayoutID,
		FinancialEntryID:       movement.FinancialEntryID,
		SourceFinancialEntryID: movement.SourceFinancialEntryID,
		SourceMovementID:       movement.SourceMovementID,
		SourceKey:              movement.SourceKey,
		CreatedAt:              movement.CreatedAt,
	}
	if movement.ReleaseEligibleAt != nil {
		value := movement.ReleaseEligibleAt.Format("2006-01-02")
		response.ReleaseEligibleAt = &value
	}
	return response
}

func handleReserveError(c *gin.Context, logger *slog.Logger, action string, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}
