package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/configuration"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ConfigurationService interface {
	ListFeeSchedules(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) ([]domain.FeeSchedule, error)
	GetFeeSchedule(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.FeeSchedule, error)
	CreateFeeSchedule(ctx context.Context, tenant repository.Tenant, audit configuration.AuditInfo, providerAccountID uuid.UUID, input configuration.CreateFeeScheduleInput) (domain.FeeSchedule, error)
	UpdateFeeSchedule(ctx context.Context, tenant repository.Tenant, audit configuration.AuditInfo, feeScheduleID uuid.UUID, input configuration.UpdateFeeScheduleInput) (domain.FeeSchedule, error)

	ListReservePolicies(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) ([]domain.ReservePolicy, error)
	GetReservePolicy(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ReservePolicy, error)
	CreateReservePolicy(ctx context.Context, tenant repository.Tenant, audit configuration.AuditInfo, providerAccountID uuid.UUID, input configuration.CreateReservePolicyInput) (domain.ReservePolicy, error)
	UpdateReservePolicy(ctx context.Context, tenant repository.Tenant, audit configuration.AuditInfo, reservePolicyID uuid.UUID, input configuration.UpdateReservePolicyInput) (domain.ReservePolicy, error)

	ListExpectedWindows(ctx context.Context, tenant repository.Tenant, providerAccountID *uuid.UUID, paymentMethod string) ([]domain.ExpectedWindow, error)
	CreateExpectedWindow(ctx context.Context, tenant repository.Tenant, audit configuration.AuditInfo, input configuration.CreateExpectedWindowInput) (domain.ExpectedWindow, error)
	UpdateExpectedWindow(ctx context.Context, tenant repository.Tenant, audit configuration.AuditInfo, windowID uuid.UUID, input configuration.UpdateExpectedWindowInput) (domain.ExpectedWindow, error)

	ListMatchingRules(ctx context.Context, tenant repository.Tenant, layer string) ([]domain.MatchingRule, error)
	CreateMatchingRule(ctx context.Context, tenant repository.Tenant, audit configuration.AuditInfo, input configuration.CreateMatchingRuleInput) (domain.MatchingRule, error)
	UpdateMatchingRule(ctx context.Context, tenant repository.Tenant, audit configuration.AuditInfo, ruleID uuid.UUID, input configuration.UpdateMatchingRuleInput) (domain.MatchingRule, error)
}

type feeScheduleCreateRequest struct {
	Percentage        json.Number `json:"percentage"`
	FixedFeeMinor     int64       `json:"fixed_fee_minor"`
	VATRate           json.Number `json:"vat_rate"`
	WithholdingRate   json.Number `json:"withholding_rate"`
	WithholdingBasis  string      `json:"withholding_basis"`
	FeeTiming         string      `json:"fee_timing"`
	FeeToleranceMinor int64       `json:"fee_tolerance_minor"`
	EffectiveFrom     string      `json:"effective_from"`
	EffectiveTo       string      `json:"effective_to"`
}

type feeScheduleUpdateRequest struct {
	Status           *string      `json:"status"`
	EffectiveTo      *string      `json:"effective_to"`
	Percentage       *json.Number `json:"percentage"`
	FixedFeeMinor    *int64       `json:"fixed_fee_minor"`
	VATRate          *json.Number `json:"vat_rate"`
	WithholdingRate  *json.Number `json:"withholding_rate"`
	WithholdingBasis *string      `json:"withholding_basis"`
	EffectiveFrom    *string      `json:"effective_from"`
}

type feeScheduleResponse struct {
	ID                uuid.UUID   `json:"id"`
	ProviderAccountID uuid.UUID   `json:"provider_account_id"`
	Version           int         `json:"version"`
	Percentage        json.Number `json:"percentage"`
	FixedFeeMinor     int64       `json:"fixed_fee_minor"`
	VATRate           json.Number `json:"vat_rate"`
	WithholdingRate   json.Number `json:"withholding_rate"`
	WithholdingBasis  string      `json:"withholding_basis"`
	FeeTiming         string      `json:"fee_timing"`
	FeeToleranceMinor int64       `json:"fee_tolerance_minor"`
	EffectiveFrom     string      `json:"effective_from"`
	EffectiveTo       *string     `json:"effective_to"`
	Status            string      `json:"status"`
	CreatedAt         time.Time   `json:"created_at"`
}

type reservePolicyCreateRequest struct {
	Basis                string      `json:"basis"`
	Rate                 json.Number `json:"rate"`
	ReleaseDelayDays     int         `json:"release_delay_days"`
	ReleaseFrequency     string      `json:"release_frequency"`
	MinimumBalanceMinor  int64       `json:"minimum_balance_minor"`
	AllowedNegativeMinor int64       `json:"allowed_negative_minor"`
	EarlyReleaseOnRefund bool        `json:"early_release_on_refund"`
	EffectiveFrom        string      `json:"effective_from"`
}

type reservePolicyUpdateRequest struct {
	Status               *string      `json:"status"`
	Basis                *string      `json:"basis"`
	Rate                 *json.Number `json:"rate"`
	ReleaseDelayDays     *int         `json:"release_delay_days"`
	ReleaseFrequency     *string      `json:"release_frequency"`
	MinimumBalanceMinor  *int64       `json:"minimum_balance_minor"`
	AllowedNegativeMinor *int64       `json:"allowed_negative_minor"`
	EarlyReleaseOnRefund *bool        `json:"early_release_on_refund"`
	EffectiveFrom        *string      `json:"effective_from"`
}

type reservePolicyResponse struct {
	ID                   uuid.UUID   `json:"id"`
	ProviderAccountID    uuid.UUID   `json:"provider_account_id"`
	Version              int         `json:"version"`
	Basis                string      `json:"basis"`
	Rate                 json.Number `json:"rate"`
	ReleaseDelayDays     int         `json:"release_delay_days"`
	ReleaseFrequency     string      `json:"release_frequency"`
	MinimumBalanceMinor  int64       `json:"minimum_balance_minor"`
	AllowedNegativeMinor int64       `json:"allowed_negative_minor"`
	EarlyReleaseOnRefund bool        `json:"early_release_on_refund"`
	EffectiveFrom        string      `json:"effective_from"`
	Status               string      `json:"status"`
	CreatedAt            time.Time   `json:"created_at"`
}

func handleListFeeSchedules(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		providerAccountID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		schedules, err := service.ListFeeSchedules(c.Request.Context(), tenant, providerAccountID)
		if err != nil {
			handleConfigurationError(c, logger, "list fee schedules failed", err)
			return
		}
		items := make([]feeScheduleResponse, 0, len(schedules))
		for _, schedule := range schedules {
			items = append(items, feeScheduleResponseFrom(schedule))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleCreateFeeSchedule(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := configurationRequestContext(c)
		if !ok {
			return
		}
		providerAccountID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		var request feeScheduleCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		schedule, err := service.CreateFeeSchedule(c.Request.Context(), tenant, audit, providerAccountID, configuration.CreateFeeScheduleInput{
			Percentage:        string(request.Percentage),
			FixedFeeMinor:     request.FixedFeeMinor,
			VATRate:           string(request.VATRate),
			WithholdingRate:   string(request.WithholdingRate),
			WithholdingBasis:  request.WithholdingBasis,
			FeeTiming:         request.FeeTiming,
			FeeToleranceMinor: request.FeeToleranceMinor,
			EffectiveFrom:     request.EffectiveFrom,
			EffectiveTo:       request.EffectiveTo,
		})
		if err != nil {
			handleConfigurationError(c, logger, "create fee schedule failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, feeScheduleResponseFrom(schedule))
	}
}

func handleUpdateFeeSchedule(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := configurationRequestContext(c)
		if !ok {
			return
		}
		feeScheduleID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		var request feeScheduleUpdateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		schedule, err := service.UpdateFeeSchedule(c.Request.Context(), tenant, audit, feeScheduleID, configuration.UpdateFeeScheduleInput{
			Status:           request.Status,
			EffectiveTo:      request.EffectiveTo,
			Percentage:       jsonNumberPtr(request.Percentage),
			FixedFeeMinor:    request.FixedFeeMinor,
			VATRate:          jsonNumberPtr(request.VATRate),
			WithholdingRate:  jsonNumberPtr(request.WithholdingRate),
			WithholdingBasis: request.WithholdingBasis,
			EffectiveFrom:    request.EffectiveFrom,
		})
		if err != nil {
			handleConfigurationError(c, logger, "update fee schedule failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, feeScheduleResponseFrom(schedule))
	}
}

func handleListReservePolicies(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		providerAccountID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		policies, err := service.ListReservePolicies(c.Request.Context(), tenant, providerAccountID)
		if err != nil {
			handleConfigurationError(c, logger, "list reserve policies failed", err)
			return
		}
		items := make([]reservePolicyResponse, 0, len(policies))
		for _, policy := range policies {
			items = append(items, reservePolicyResponseFrom(policy))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleCreateReservePolicy(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := configurationRequestContext(c)
		if !ok {
			return
		}
		providerAccountID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		var request reservePolicyCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		policy, err := service.CreateReservePolicy(c.Request.Context(), tenant, audit, providerAccountID, configuration.CreateReservePolicyInput{
			Basis:                request.Basis,
			Rate:                 string(request.Rate),
			ReleaseDelayDays:     request.ReleaseDelayDays,
			ReleaseFrequency:     request.ReleaseFrequency,
			MinimumBalanceMinor:  request.MinimumBalanceMinor,
			AllowedNegativeMinor: request.AllowedNegativeMinor,
			EarlyReleaseOnRefund: request.EarlyReleaseOnRefund,
			EffectiveFrom:        request.EffectiveFrom,
		})
		if err != nil {
			handleConfigurationError(c, logger, "create reserve policy failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, reservePolicyResponseFrom(policy))
	}
}

func handleUpdateReservePolicy(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := configurationRequestContext(c)
		if !ok {
			return
		}
		reservePolicyID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		var request reservePolicyUpdateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		policy, err := service.UpdateReservePolicy(c.Request.Context(), tenant, audit, reservePolicyID, configuration.UpdateReservePolicyInput{
			Status:               request.Status,
			Basis:                request.Basis,
			Rate:                 jsonNumberPtr(request.Rate),
			ReleaseDelayDays:     request.ReleaseDelayDays,
			ReleaseFrequency:     request.ReleaseFrequency,
			MinimumBalanceMinor:  request.MinimumBalanceMinor,
			AllowedNegativeMinor: request.AllowedNegativeMinor,
			EarlyReleaseOnRefund: request.EarlyReleaseOnRefund,
			EffectiveFrom:        request.EffectiveFrom,
		})
		if err != nil {
			handleConfigurationError(c, logger, "update reserve policy failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, reservePolicyResponseFrom(policy))
	}
}

func configurationRequestContext(c *gin.Context) (repository.Tenant, configuration.AuditInfo, bool) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return repository.Tenant{}, configuration.AuditInfo{}, false
	}
	tenant, err := repository.NewTenant(principal.Organization.ID)
	if err != nil {
		AbortInternal(c)
		return repository.Tenant{}, configuration.AuditInfo{}, false
	}
	actorType, actorID, ok := requestAuditActor(c)
	if !ok {
		return repository.Tenant{}, configuration.AuditInfo{}, false
	}
	return tenant, configuration.AuditInfo{
		ActorType: actorType,
		ActorID:   actorID,
		RequestID: RequestID(c),
	}, true
}

func uuidParam(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		AbortValidation(c, []FieldError{{Field: name, Message: "must be a valid UUID"}})
		return uuid.Nil, false
	}
	return id, true
}

func handleConfigurationError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *configuration.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, configuration.ErrImmutable):
		AbortStateConflict(c, "immutable configuration field; create a new version")
	case errors.Is(err, repository.ErrNotFound), errors.Is(err, repository.ErrInvalidReference):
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

func feeScheduleResponseFrom(schedule domain.FeeSchedule) feeScheduleResponse {
	var effectiveTo *string
	if schedule.EffectiveTo != nil {
		value := schedule.EffectiveTo.Format("2006-01-02")
		effectiveTo = &value
	}
	return feeScheduleResponse{
		ID:                schedule.ID,
		ProviderAccountID: schedule.ProviderAccountID,
		Version:           schedule.Version,
		Percentage:        json.Number(schedule.Percentage.String()),
		FixedFeeMinor:     schedule.FixedFeeMinor,
		VATRate:           json.Number(schedule.VATRate.String()),
		WithholdingRate:   json.Number(schedule.WithholdingRate.String()),
		WithholdingBasis:  string(schedule.WithholdingBasis),
		FeeTiming:         string(schedule.FeeTiming),
		FeeToleranceMinor: schedule.FeeToleranceMinor,
		EffectiveFrom:     schedule.EffectiveFrom.Format("2006-01-02"),
		EffectiveTo:       effectiveTo,
		Status:            string(schedule.Status),
		CreatedAt:         schedule.CreatedAt,
	}
}

func reservePolicyResponseFrom(policy domain.ReservePolicy) reservePolicyResponse {
	return reservePolicyResponse{
		ID:                   policy.ID,
		ProviderAccountID:    policy.ProviderAccountID,
		Version:              policy.Version,
		Basis:                string(policy.Basis),
		Rate:                 json.Number(policy.Rate.String()),
		ReleaseDelayDays:     policy.ReleaseDelayDays,
		ReleaseFrequency:     string(policy.ReleaseFrequency),
		MinimumBalanceMinor:  policy.MinimumBalanceMinor,
		AllowedNegativeMinor: policy.AllowedNegativeMinor,
		EarlyReleaseOnRefund: policy.EarlyReleaseOnRefund,
		EffectiveFrom:        policy.EffectiveFrom.Format("2006-01-02"),
		Status:               string(policy.Status),
		CreatedAt:            policy.CreatedAt,
	}
}

func jsonNumberPtr(value *json.Number) *string {
	if value == nil {
		return nil
	}
	text := string(*value)
	return &text
}
