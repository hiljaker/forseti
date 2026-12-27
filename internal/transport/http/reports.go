package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/reporting"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ReportService interface {
	Summary(ctx context.Context, tenant repository.Tenant, filter reporting.Filter) (reporting.SummaryReport, error)
	ExceptionAging(ctx context.Context, tenant repository.Tenant, filter reporting.Filter) (reporting.ExceptionAgingReport, error)
	SettlementVariance(ctx context.Context, tenant repository.Tenant, filter reporting.Filter) (reporting.SettlementVarianceReport, error)
	BankStatus(ctx context.Context, tenant repository.Tenant, filter reporting.Filter) (reporting.BankStatusReport, error)
	Export(ctx context.Context, tenant repository.Tenant, input reporting.ExportInput) (reporting.ExportResult, error)
}

func handleReportSummary(service ReportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		filter, ok := reportFilterFrom(c)
		if !ok {
			return
		}
		report, err := service.Summary(c.Request.Context(), tenant, filter)
		if err != nil {
			handleReportError(c, logger, "report summary failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, report)
	}
}

func handleExceptionAgingReport(service ReportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		filter, ok := reportFilterFrom(c)
		if !ok {
			return
		}
		report, err := service.ExceptionAging(c.Request.Context(), tenant, filter)
		if err != nil {
			handleReportError(c, logger, "exception aging report failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, report)
	}
}

func handleSettlementVarianceReport(service ReportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		filter, ok := reportFilterFrom(c)
		if !ok {
			return
		}
		report, err := service.SettlementVariance(c.Request.Context(), tenant, filter)
		if err != nil {
			handleReportError(c, logger, "settlement variance report failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, report)
	}
}

func handleBankStatusReport(service ReportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		filter, ok := reportFilterFrom(c)
		if !ok {
			return
		}
		report, err := service.BankStatus(c.Request.Context(), tenant, filter)
		if err != nil {
			handleReportError(c, logger, "bank status report failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, report)
	}
}

func handleReportExport(service ReportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		filter, ok := reportFilterFrom(c)
		if !ok {
			return
		}
		var assigneeID *uuid.UUID
		if raw := strings.TrimSpace(c.Query("assignee_id")); raw != "" {
			parsed, err := uuid.Parse(raw)
			if err != nil {
				AbortValidation(c, []FieldError{{Field: "assignee_id", Message: "must be a valid UUID"}})
				return
			}
			assigneeID = &parsed
		}
		result, err := service.Export(c.Request.Context(), tenant, reporting.ExportInput{
			Type:              c.Query("type"),
			Format:            c.Query("format"),
			PeriodID:          filter.PeriodID,
			ProviderAccountID: filter.ProviderAccountID,
			BankAccountID:     filter.BankAccountID,
			Layer:             filter.Layer,
			Status:            c.Query("status"),
			Severity:          c.Query("severity"),
			AssigneeID:        assigneeID,
		})
		if err != nil {
			handleReportError(c, logger, "export report failed", err)
			return
		}
		c.Header("Content-Disposition", `attachment; filename="`+result.Filename+`"`)
		c.Data(stdhttp.StatusOK, result.ContentType, result.Body)
	}
}

func reportFilterFrom(c *gin.Context) (reporting.Filter, bool) {
	fields := make([]FieldError, 0, 3)
	parseOptional := func(name string) *uuid.UUID {
		raw := strings.TrimSpace(c.Query(name))
		if raw == "" {
			return nil
		}
		parsed, err := uuid.Parse(raw)
		if err != nil {
			fields = append(fields, FieldError{Field: name, Message: "must be a valid UUID"})
			return nil
		}
		return &parsed
	}
	filter := reporting.Filter{
		PeriodID:          parseOptional("period_id"),
		ProviderAccountID: parseOptional("provider_account_id"),
		BankAccountID:     parseOptional("bank_account_id"),
		Layer:             strings.TrimSpace(c.Query("layer")),
	}
	if len(fields) > 0 {
		AbortValidation(c, fields)
		return reporting.Filter{}, false
	}
	return filter, true
}

func handleReportError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *reporting.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}
