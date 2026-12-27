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
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

type RunService interface {
	CreateRun(ctx context.Context, tenant repository.Tenant, audit matching.AuditInfo, input matching.CreateRunInput) (domain.ReconciliationRun, error)
	Rerun(ctx context.Context, tenant repository.Tenant, audit matching.AuditInfo, sourceRunID uuid.UUID) (domain.ReconciliationRun, error)
	List(ctx context.Context, tenant repository.Tenant, providerAccountID *uuid.UUID, status string, limit int) ([]domain.ReconciliationRun, error)
	Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ReconciliationRun, error)
	Summary(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.RunSummary, error)
}

type reconciliationRunCreateRequest struct {
	ProviderAccountID string `json:"provider_account_id"`
	BankAccountID     string `json:"bank_account_id"`
	PeriodID          string `json:"period_id"`
	Layer             string `json:"layer"`
	From              string `json:"from"`
	To                string `json:"to"`
}

type reconciliationRunResponse struct {
	ID                 uuid.UUID  `json:"id"`
	ProviderAccountID  uuid.UUID  `json:"provider_account_id"`
	BankAccountID      *uuid.UUID `json:"bank_account_id,omitempty"`
	PeriodID           *uuid.UUID `json:"period_id,omitempty"`
	RunNumber          int        `json:"run_number"`
	Layer              string     `json:"layer"`
	RangeFrom          string     `json:"range_from"`
	RangeTo            string     `json:"range_to"`
	Status             string     `json:"status"`
	RuleSetHash        string     `json:"rule_set_hash"`
	InputSnapshotHash  string     `json:"input_snapshot_hash"`
	ExpectedTotalMinor int64      `json:"expected_total_minor"`
	ExceptionCount     int        `json:"exception_count"`
	ErrorMessage       *string    `json:"error_message,omitempty"`
	StartedAt          *time.Time `json:"started_at,omitempty"`
	FinishedAt         *time.Time `json:"finished_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
}

type reconciliationRerunResponse struct {
	RunID         uuid.UUID `json:"run_id"`
	Status        string    `json:"status"`
	RunNumber     int       `json:"run_number"`
	PreviousRunID uuid.UUID `json:"previous_run_id"`
}

type runSummaryResponse struct {
	RunID                uuid.UUID `json:"run_id"`
	ExpectedTotalMinor   int64     `json:"expected_total_minor"`
	AllocatedMinor       int64     `json:"allocated_minor"`
	AllocationCount      int       `json:"allocation_count"`
	MatchedExpectedCount int       `json:"matched_expected_count"`
	MatchedGroupCount    int       `json:"matched_group_count"`
	CandidateCount       int       `json:"candidate_count"`
	BankMatchCount       int       `json:"bank_match_count"`
	ExceptionCount       int       `json:"exception_count"`
	MatchRate            float64   `json:"match_rate"`
}

func handleCreateRun(service RunService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := runRequestContext(c)
		if !ok {
			return
		}
		var request reconciliationRunCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		providerAccountID, err := uuid.Parse(strings.TrimSpace(request.ProviderAccountID))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
			return
		}
		var bankAccountID *uuid.UUID
		if value := strings.TrimSpace(request.BankAccountID); value != "" {
			parsed, err := uuid.Parse(value)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "bank_account_id", Message: "must be a valid UUID"}})
				return
			}
			bankAccountID = &parsed
		}
		var periodID *uuid.UUID
		if value := strings.TrimSpace(request.PeriodID); value != "" {
			parsed, err := uuid.Parse(value)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "period_id", Message: "must be a valid UUID"}})
				return
			}
			periodID = &parsed
		}
		from, err := time.Parse("2006-01-02", strings.TrimSpace(request.From))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "from", Message: "must use YYYY-MM-DD"}})
			return
		}
		to, err := time.Parse("2006-01-02", strings.TrimSpace(request.To))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "to", Message: "must use YYYY-MM-DD"}})
			return
		}

		run, err := service.CreateRun(c.Request.Context(), tenant, audit, matching.CreateRunInput{
			ProviderAccountID: providerAccountID,
			BankAccountID:     bankAccountID,
			PeriodID:          periodID,
			Layer:             domain.RuleLayer(strings.ToLower(strings.TrimSpace(request.Layer))),
			From:              from,
			To:                to,
		})
		if err != nil {
			handleRunError(c, logger, "create reconciliation run failed", err)
			return
		}
		c.JSON(stdhttp.StatusAccepted, gin.H{"run_id": run.ID, "status": run.Status, "run_number": run.RunNumber})
	}
}

func handleRerun(service RunService, logger *slog.Logger) gin.HandlerFunc {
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
		run, err := service.Rerun(c.Request.Context(), tenant, audit, id)
		if err != nil {
			handleRunError(c, logger, "rerun reconciliation run failed", err)
			return
		}
		c.JSON(stdhttp.StatusAccepted, reconciliationRerunResponse{
			RunID:         run.ID,
			Status:        string(run.Status),
			RunNumber:     run.RunNumber,
			PreviousRunID: id,
		})
	}
}

func handleListRuns(service RunService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		var providerAccountID *uuid.UUID
		if value := strings.TrimSpace(c.Query("provider_account_id")); value != "" {
			parsed, err := uuid.Parse(value)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "provider_account_id", Message: "must be a valid UUID"}})
				return
			}
			providerAccountID = &parsed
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
		runs, err := service.List(c.Request.Context(), tenant, providerAccountID, strings.TrimSpace(c.Query("status")), limit)
		if err != nil {
			handleRunError(c, logger, "list reconciliation runs failed", err)
			return
		}
		items := make([]reconciliationRunResponse, 0, len(runs))
		for _, run := range runs {
			items = append(items, runResponseFrom(run))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleGetRun(service RunService, logger *slog.Logger) gin.HandlerFunc {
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
		run, err := service.Get(c.Request.Context(), tenant, id)
		if err != nil {
			handleRunError(c, logger, "get reconciliation run failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, runResponseFrom(run))
	}
}

func handleRunSummary(service RunService, logger *slog.Logger) gin.HandlerFunc {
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
		summary, err := service.Summary(c.Request.Context(), tenant, id)
		if err != nil {
			handleRunError(c, logger, "get reconciliation run summary failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, runSummaryResponse{
			RunID:                summary.RunID,
			ExpectedTotalMinor:   summary.ExpectedTotalMinor,
			AllocatedMinor:       summary.AllocatedMinor,
			AllocationCount:      summary.AllocationCount,
			MatchedExpectedCount: summary.MatchedExpectedCount,
			MatchedGroupCount:    summary.MatchedGroupCount,
			CandidateCount:       summary.CandidateCount,
			BankMatchCount:       summary.BankMatchCount,
			ExceptionCount:       summary.ExceptionCount,
			MatchRate:            summary.MatchRate,
		})
	}
}

func runRequestContext(c *gin.Context) (repository.Tenant, matching.AuditInfo, bool) {
	tenant, ok := requestTenant(c)
	if !ok {
		return repository.Tenant{}, matching.AuditInfo{}, false
	}
	actorType, actorID, ok := requestAuditActor(c)
	if !ok {
		return repository.Tenant{}, matching.AuditInfo{}, false
	}
	return tenant, matching.AuditInfo{
		ActorType: actorType,
		ActorID:   actorID,
		RequestID: RequestID(c),
	}, true
}

func handleRunError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *matching.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, matching.ErrNoActiveRules):
		AbortUnprocessable(c, "no active payment matching rules")
	case errors.Is(err, matching.ErrRunInputTooLarge):
		AbortUnprocessable(c, "run input exceeds 5000 records per side")
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func parseLimit(value string) (int, error) {
	limit, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || limit < 1 || limit > 200 {
		return 0, errors.New("invalid limit")
	}
	return limit, nil
}

func runResponseFrom(run domain.ReconciliationRun) reconciliationRunResponse {
	response := reconciliationRunResponse{
		ID:                 run.ID,
		ProviderAccountID:  run.ProviderAccountID,
		BankAccountID:      run.BankAccountID,
		PeriodID:           run.PeriodID,
		RunNumber:          run.RunNumber,
		Layer:              string(run.Layer),
		RangeFrom:          run.RangeFrom.Format("2006-01-02"),
		RangeTo:            run.RangeTo.Format("2006-01-02"),
		Status:             string(run.Status),
		RuleSetHash:        run.RuleSetHash,
		InputSnapshotHash:  run.InputSnapshotHash,
		ExpectedTotalMinor: run.ExpectedTotalMinor,
		ExceptionCount:     run.ExceptionCount,
		ErrorMessage:       run.ErrorMessage,
		StartedAt:          run.StartedAt,
		FinishedAt:         run.FinishedAt,
		CreatedAt:          run.CreatedAt,
	}
	return response
}
