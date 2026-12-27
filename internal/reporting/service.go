package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type Store interface {
	GetPeriod(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Period, error)
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	ReportPaymentSummary(ctx context.Context, params repository.ReportFilterParams) (repository.PaymentReportSummary, error)
	ReportSettlementSummary(ctx context.Context, params repository.ReportFilterParams) (repository.SettlementReportSummary, error)
	ReportBankSummary(ctx context.Context, params repository.ReportFilterParams) (repository.BankReportSummary, error)
	ReportExceptionSummaryByLayer(ctx context.Context, params repository.ReportFilterParams) ([]repository.ExceptionLayerSummary, error)
	ListOpenExceptionsForReport(ctx context.Context, params repository.ReportFilterParams) ([]repository.OpenExceptionReportRow, error)
	ReportLatestRun(ctx context.Context, params repository.ReportFilterParams) (*domain.ReconciliationRun, error)
	ListSettlementVarianceRows(ctx context.Context, params repository.ReportFilterParams) ([]repository.SettlementVarianceRow, error)
	ListBankAccountStatusRows(ctx context.Context, params repository.ReportFilterParams) ([]repository.BankAccountStatusRow, error)
	ListExceptionsForReportExport(ctx context.Context, params repository.ReportExportFilterParams) ([]domain.ExceptionCase, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "reporting: validation failed"
}

type Filter struct {
	PeriodID          *uuid.UUID
	ProviderAccountID *uuid.UUID
	Layer             string
	BankAccountID     *uuid.UUID
}

type FilterEcho struct {
	PeriodID          *uuid.UUID `json:"period_id,omitempty"`
	ProviderAccountID *uuid.UUID `json:"provider_account_id,omitempty"`
	Layer             string     `json:"layer,omitempty"`
	BankAccountID     *uuid.UUID `json:"bank_account_id,omitempty"`
}

type summaryLastRun struct {
	ID                uuid.UUID  `json:"id"`
	Layer             string     `json:"layer"`
	Status            string     `json:"status"`
	RunNumber         int        `json:"run_number"`
	RuleSetHash       string     `json:"rule_set_hash"`
	InputSnapshotHash string     `json:"input_snapshot_hash"`
	RangeFrom         string     `json:"range_from"`
	RangeTo           string     `json:"range_to"`
	CreatedAt         time.Time  `json:"created_at"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
}

type LayerSummary struct {
	Layer              string `json:"layer"`
	ExpectedMinor      int64  `json:"expected_minor"`
	MatchedMinor       int64  `json:"matched_minor"`
	PendingMinor       int64  `json:"pending_minor"`
	GrossMinor         int64  `json:"gross_minor"`
	FeeMinor           int64  `json:"fee_minor"`
	TaxMinor           int64  `json:"tax_minor"`
	NetMinor           int64  `json:"net_minor"`
	BatchCount         int    `json:"batch_count"`
	BankCreditMinor    int64  `json:"bank_credit_minor"`
	BankAwaitingMinor  int64  `json:"bank_awaiting_minor"`
	OpenExceptionCount int    `json:"open_exception_count"`
}

type SummaryReport struct {
	Filters           FilterEcho      `json:"filters"`
	LastRun           *summaryLastRun `json:"last_run,omitempty"`
	ExpectedMinor     int64           `json:"expected_minor"`
	MatchedMinor      int64           `json:"matched_minor"`
	PendingMinor      int64           `json:"pending_minor"`
	ExceptionCount    int             `json:"exception_count"`
	ExceptionMinor    int64           `json:"exception_minor"`
	BankAwaitingMinor int64           `json:"bank_awaiting_minor"`
	MatchRate         float64         `json:"match_rate"`
	Layers            []LayerSummary  `json:"layers"`
}

type AgingBucketCount struct {
	Bucket string `json:"bucket"`
	Count  int    `json:"count"`
}

type SeverityCount struct {
	Severity string `json:"severity"`
	Count    int    `json:"count"`
}

type LayerCount struct {
	Layer string `json:"layer"`
	Count int    `json:"count"`
}

type ExceptionAgingReport struct {
	AsOf       time.Time          `json:"as_of"`
	Filters    FilterEcho         `json:"filters"`
	Total      int                `json:"total"`
	Buckets    []AgingBucketCount `json:"buckets"`
	BySeverity []SeverityCount    `json:"by_severity"`
	ByLayer    []LayerCount       `json:"by_layer"`
}

type SettlementVarianceRowResponse struct {
	BatchID           uuid.UUID `json:"batch_id"`
	ProviderAccountID uuid.UUID `json:"provider_account_id"`
	BatchRef          *string   `json:"batch_ref,omitempty"`
	PeriodStart       string    `json:"period_start"`
	PeriodEnd         string    `json:"period_end"`
	Currency          string    `json:"currency"`
	GrossMinor        int64     `json:"gross_minor"`
	FeeMinor          int64     `json:"fee_minor"`
	TaxMinor          int64     `json:"tax_minor"`
	NetMinor          int64     `json:"net_minor"`
	Status            string    `json:"status"`
	OccurredAt        time.Time `json:"occurred_at"`
	ExpectedFeeMinor  *int64    `json:"expected_fee_minor,omitempty"`
	ActualFeeMinor    *int64    `json:"actual_fee_minor,omitempty"`
	VarianceMinor     int64     `json:"variance_minor"`
}

type SettlementVarianceReport struct {
	Filters            FilterEcho                      `json:"filters"`
	TotalBatches       int                             `json:"total_batches"`
	TotalVarianceMinor int64                           `json:"total_variance_minor"`
	Batches            []SettlementVarianceRowResponse `json:"batches"`
}

type BankAccountStatusResponse struct {
	BankAccountID         uuid.UUID `json:"bank_account_id"`
	BankName              string    `json:"bank_name"`
	Currency              string    `json:"currency"`
	BankCreditMinor       int64     `json:"bank_credit_minor"`
	BankFeeMinor          int64     `json:"bank_fee_minor"`
	BankReturnMinor       int64     `json:"bank_return_minor"`
	AdjustmentCreditMinor int64     `json:"adjustment_credit_minor"`
	AdjustmentDebitMinor  int64     `json:"adjustment_debit_minor"`
	NetBankCreditMinor    int64     `json:"net_bank_credit_minor"`
	MatchedMinor          int64     `json:"matched_minor"`
	AwaitingMinor         int64     `json:"awaiting_minor"`
}

type BankStatusTotals struct {
	BankCreditMinor       int64 `json:"bank_credit_minor"`
	BankFeeMinor          int64 `json:"bank_fee_minor"`
	BankReturnMinor       int64 `json:"bank_return_minor"`
	AdjustmentCreditMinor int64 `json:"adjustment_credit_minor"`
	AdjustmentDebitMinor  int64 `json:"adjustment_debit_minor"`
	NetBankCreditMinor    int64 `json:"net_bank_credit_minor"`
	MatchedMinor          int64 `json:"matched_minor"`
	AwaitingMinor         int64 `json:"awaiting_minor"`
}

type BankStatusReport struct {
	Filters      FilterEcho                  `json:"filters"`
	Totals       BankStatusTotals            `json:"totals"`
	BankAccounts []BankAccountStatusResponse `json:"bank_accounts"`
}

type resolvedScope struct {
	params repository.ReportFilterParams
	layer  *domain.RuleLayer
	echo   FilterEcho
}

func (s *Service) resolveScope(ctx context.Context, tenant repository.Tenant, filter Filter) (resolvedScope, error) {
	fields := make([]FieldError, 0, 4)
	params := repository.ReportFilterParams{Tenant: tenant}
	echo := FilterEcho{
		PeriodID:          filter.PeriodID,
		ProviderAccountID: filter.ProviderAccountID,
		BankAccountID:     filter.BankAccountID,
	}
	var layer *domain.RuleLayer
	if raw := strings.ToLower(strings.TrimSpace(filter.Layer)); raw != "" {
		value := domain.RuleLayer(raw)
		switch value {
		case domain.RuleLayerPayment, domain.RuleLayerSettlement, domain.RuleLayerBank:
			layer = &value
			echo.Layer = raw
		default:
			fields = append(fields, FieldError{Field: "layer", Message: "must be payment, settlement, or bank"})
		}
	}
	if filter.PeriodID != nil {
		period, err := s.store.GetPeriod(ctx, tenant, *filter.PeriodID)
		switch {
		case errors.Is(err, repository.ErrNotFound):
			fields = append(fields, FieldError{Field: "period_id", Message: "does not exist in this organization"})
		case err != nil:
			return resolvedScope{}, err
		default:
			from, to := domain.PeriodRangeUTC(period)
			params.PeriodID = &period.ID
			params.FromTime = &from
			params.ToTime = &to
			startDate := period.StartDate.UTC()
			endDate := period.EndDate.UTC()
			params.FromDate = &startDate
			params.ToDate = &endDate
		}
	}
	if filter.ProviderAccountID != nil {
		if _, err := s.store.GetProviderAccount(ctx, tenant, *filter.ProviderAccountID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				fields = append(fields, FieldError{Field: "provider_account_id", Message: "does not exist in this organization"})
			} else {
				return resolvedScope{}, err
			}
		} else {
			params.ProviderAccountID = filter.ProviderAccountID
		}
	}
	if filter.BankAccountID != nil {
		if _, err := s.store.GetBankAccount(ctx, tenant, *filter.BankAccountID); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				fields = append(fields, FieldError{Field: "bank_account_id", Message: "does not exist in this organization"})
			} else {
				return resolvedScope{}, err
			}
		} else {
			params.BankAccountID = filter.BankAccountID
		}
	}
	if len(fields) > 0 {
		return resolvedScope{}, &ValidationError{Fields: fields}
	}
	params.Layer = layer
	return resolvedScope{params: params, layer: layer, echo: echo}, nil
}

func (s *Service) Summary(ctx context.Context, tenant repository.Tenant, filter Filter) (SummaryReport, error) {
	scope, err := s.resolveScope(ctx, tenant, filter)
	if err != nil {
		return SummaryReport{}, err
	}
	includePayment := scope.layer == nil || *scope.layer == domain.RuleLayerPayment
	includeSettlement := scope.layer == nil || *scope.layer == domain.RuleLayerSettlement
	includeBank := scope.layer == nil || *scope.layer == domain.RuleLayerBank

	var payment repository.PaymentReportSummary
	if includePayment {
		payment, err = s.store.ReportPaymentSummary(ctx, scope.params)
		if err != nil {
			return SummaryReport{}, err
		}
	}
	var settlement repository.SettlementReportSummary
	if includeSettlement {
		settlement, err = s.store.ReportSettlementSummary(ctx, scope.params)
		if err != nil {
			return SummaryReport{}, err
		}
	}
	var bank repository.BankReportSummary
	if includeBank {
		bank, err = s.store.ReportBankSummary(ctx, scope.params)
		if err != nil {
			return SummaryReport{}, err
		}
	}
	exceptionRows, err := s.store.ReportExceptionSummaryByLayer(ctx, scope.params)
	if err != nil {
		return SummaryReport{}, err
	}
	exceptionsByLayer := make(map[domain.ExceptionLayer]repository.ExceptionLayerSummary, len(exceptionRows))
	totalExceptionCount := 0
	var totalExceptionMinor int64
	for _, row := range exceptionRows {
		exceptionsByLayer[row.Layer] = row
		totalExceptionCount += row.OpenCount
		totalExceptionMinor += row.OpenAmountMinor
	}
	bankAwaiting := bank.CreditMinor - bank.MatchedMinor
	if bankAwaiting < 0 {
		bankAwaiting = 0
	}
	matchRate := 0.0
	if payment.ExpectedMinor > 0 {
		matchRate = math.Round(float64(payment.MatchedMinor)/float64(payment.ExpectedMinor)*10000) / 100
	}
	report := SummaryReport{
		Filters:           scope.echo,
		ExpectedMinor:     payment.ExpectedMinor,
		MatchedMinor:      payment.MatchedMinor,
		PendingMinor:      payment.PendingMinor,
		ExceptionCount:    totalExceptionCount,
		ExceptionMinor:    totalExceptionMinor,
		BankAwaitingMinor: bankAwaiting,
		MatchRate:         matchRate,
		Layers:            make([]LayerSummary, 0, 3),
	}
	if includePayment {
		report.Layers = append(report.Layers, LayerSummary{
			Layer:              string(domain.RuleLayerPayment),
			ExpectedMinor:      payment.ExpectedMinor,
			MatchedMinor:       payment.MatchedMinor,
			PendingMinor:       payment.PendingMinor,
			OpenExceptionCount: exceptionsByLayer[domain.ExceptionLayerPayment].OpenCount,
		})
	}
	if includeSettlement {
		report.Layers = append(report.Layers, LayerSummary{
			Layer:              string(domain.RuleLayerSettlement),
			GrossMinor:         settlement.GrossMinor,
			FeeMinor:           settlement.FeeMinor,
			TaxMinor:           settlement.TaxMinor,
			NetMinor:           settlement.NetMinor,
			BatchCount:         settlement.BatchCount,
			OpenExceptionCount: exceptionsByLayer[domain.ExceptionLayerSettlement].OpenCount,
		})
	}
	if includeBank {
		report.Layers = append(report.Layers, LayerSummary{
			Layer:              string(domain.RuleLayerBank),
			BankCreditMinor:    bank.CreditMinor,
			BankAwaitingMinor:  bankAwaiting,
			MatchedMinor:       bank.MatchedMinor,
			OpenExceptionCount: exceptionsByLayer[domain.ExceptionLayerBank].OpenCount,
		})
	}
	latest, err := s.store.ReportLatestRun(ctx, scope.params)
	if err != nil {
		return SummaryReport{}, err
	}
	if latest != nil {
		report.LastRun = &summaryLastRun{
			ID:                latest.ID,
			Layer:             string(latest.Layer),
			Status:            string(latest.Status),
			RunNumber:         latest.RunNumber,
			RuleSetHash:       latest.RuleSetHash,
			InputSnapshotHash: latest.InputSnapshotHash,
			RangeFrom:         latest.RangeFrom.Format("2006-01-02"),
			RangeTo:           latest.RangeTo.Format("2006-01-02"),
			CreatedAt:         latest.CreatedAt,
			FinishedAt:        latest.FinishedAt,
		}
	}
	return report, nil
}

func (s *Service) ExceptionAging(ctx context.Context, tenant repository.Tenant, filter Filter) (ExceptionAgingReport, error) {
	scope, err := s.resolveScope(ctx, tenant, filter)
	if err != nil {
		return ExceptionAgingReport{}, err
	}
	rows, err := s.store.ListOpenExceptionsForReport(ctx, scope.params)
	if err != nil {
		return ExceptionAgingReport{}, err
	}
	now := time.Now().UTC()
	bucketOrder := []domain.ExceptionAgingBucket{
		domain.ExceptionAgingBucket0To1,
		domain.ExceptionAgingBucket1To3,
		domain.ExceptionAgingBucket3To7,
		domain.ExceptionAgingBucketOver7,
	}
	bucketCounts := make(map[domain.ExceptionAgingBucket]int, len(bucketOrder))
	severityOrder := []domain.ExceptionSeverity{
		domain.ExceptionSeverityCritical,
		domain.ExceptionSeverityHigh,
		domain.ExceptionSeverityMedium,
		domain.ExceptionSeverityLow,
	}
	severityCounts := make(map[domain.ExceptionSeverity]int, len(severityOrder))
	layerOrder := []domain.ExceptionLayer{
		domain.ExceptionLayerPayment,
		domain.ExceptionLayerSettlement,
		domain.ExceptionLayerBank,
	}
	layerCounts := make(map[domain.ExceptionLayer]int, len(layerOrder))
	for _, row := range rows {
		age := now.Sub(row.OpenedAt)
		if age < 0 {
			age = 0
		}
		bucketCounts[domain.ExceptionAgingBucketFor(age)]++
		severityCounts[row.Severity]++
		layerCounts[row.Layer]++
	}
	report := ExceptionAgingReport{
		AsOf:       now,
		Filters:    scope.echo,
		Total:      len(rows),
		Buckets:    make([]AgingBucketCount, 0, len(bucketOrder)),
		BySeverity: make([]SeverityCount, 0, len(severityOrder)),
		ByLayer:    make([]LayerCount, 0, len(layerOrder)),
	}
	for _, bucket := range bucketOrder {
		report.Buckets = append(report.Buckets, AgingBucketCount{Bucket: string(bucket), Count: bucketCounts[bucket]})
	}
	for _, severity := range severityOrder {
		report.BySeverity = append(report.BySeverity, SeverityCount{Severity: string(severity), Count: severityCounts[severity]})
	}
	for _, layer := range layerOrder {
		report.ByLayer = append(report.ByLayer, LayerCount{Layer: string(layer), Count: layerCounts[layer]})
	}
	return report, nil
}

type feeDiscrepancyEvidence struct {
	ExpectedFeeMinor *int64 `json:"expected_fee_minor"`
	ActualFeeMinor   *int64 `json:"actual_fee_minor"`
}

func (s *Service) SettlementVariance(ctx context.Context, tenant repository.Tenant, filter Filter) (SettlementVarianceReport, error) {
	scope, err := s.resolveScope(ctx, tenant, filter)
	if err != nil {
		return SettlementVarianceReport{}, err
	}
	report := SettlementVarianceReport{
		Filters: scope.echo,
		Batches: make([]SettlementVarianceRowResponse, 0),
	}
	if scope.layer != nil && *scope.layer != domain.RuleLayerSettlement {
		return report, nil
	}
	rows, err := s.store.ListSettlementVarianceRows(ctx, scope.params)
	if err != nil {
		return SettlementVarianceReport{}, err
	}
	for _, row := range rows {
		response := SettlementVarianceRowResponse{
			BatchID:           row.ID,
			ProviderAccountID: row.ProviderAccountID,
			BatchRef:          row.BatchRef,
			PeriodStart:       row.PeriodStart.Format("2006-01-02"),
			PeriodEnd:         row.PeriodEnd.Format("2006-01-02"),
			Currency:          row.Currency,
			GrossMinor:        row.GrossMinor,
			FeeMinor:          row.FeeMinor,
			TaxMinor:          row.TaxMinor,
			NetMinor:          row.NetMinor,
			Status:            row.Status,
			OccurredAt:        row.OccurredAt,
		}
		if len(row.DiscrepancyEvidence) > 0 && string(row.DiscrepancyEvidence) != "{}" {
			var evidence feeDiscrepancyEvidence
			if err := json.Unmarshal(row.DiscrepancyEvidence, &evidence); err == nil && evidence.ExpectedFeeMinor != nil && evidence.ActualFeeMinor != nil {
				response.ExpectedFeeMinor = evidence.ExpectedFeeMinor
				response.ActualFeeMinor = evidence.ActualFeeMinor
				response.VarianceMinor = *evidence.ActualFeeMinor - *evidence.ExpectedFeeMinor
				report.TotalVarianceMinor += response.VarianceMinor
			}
		}
		report.Batches = append(report.Batches, response)
	}
	report.TotalBatches = len(report.Batches)
	return report, nil
}

type ExportInput struct {
	Type              string
	Format            string
	PeriodID          *uuid.UUID
	ProviderAccountID *uuid.UUID
	BankAccountID     *uuid.UUID
	Layer             string
	Status            string
	Severity          string
	AssigneeID        *uuid.UUID
}

type ExportResult struct {
	Filename    string
	ContentType string
	Body        []byte
}

func (s *Service) Export(ctx context.Context, tenant repository.Tenant, input ExportInput) (ExportResult, error) {
	fields := make([]FieldError, 0, 3)
	reportType := strings.ToLower(strings.TrimSpace(input.Type))
	switch reportType {
	case "exceptions", "exception-aging", "settlement-variance", "bank-status":
	default:
		fields = append(fields, FieldError{Field: "type", Message: "must be exceptions, exception-aging, settlement-variance, or bank-status"})
	}
	format := strings.ToLower(strings.TrimSpace(input.Format))
	if format == "" {
		format = "csv"
	}
	if format != "csv" {
		fields = append(fields, FieldError{Field: "format", Message: "must be csv"})
	}
	var status *domain.ExceptionStatus
	if raw := strings.ToLower(strings.TrimSpace(input.Status)); raw != "" {
		value := domain.ExceptionStatus(raw)
		if !value.Valid() {
			fields = append(fields, FieldError{Field: "status", Message: "must be a valid exception status"})
		} else {
			status = &value
		}
	}
	var severity *domain.ExceptionSeverity
	if raw := strings.ToLower(strings.TrimSpace(input.Severity)); raw != "" {
		value := domain.ExceptionSeverity(raw)
		if !value.Valid() {
			fields = append(fields, FieldError{Field: "severity", Message: "must be critical, high, medium, or low"})
		} else {
			severity = &value
		}
	}
	filter := Filter{
		PeriodID:          input.PeriodID,
		ProviderAccountID: input.ProviderAccountID,
		Layer:             input.Layer,
		BankAccountID:     input.BankAccountID,
	}
	if len(fields) > 0 {
		return ExportResult{}, &ValidationError{Fields: fields}
	}
	scope, err := s.resolveScope(ctx, tenant, filter)
	if err != nil {
		return ExportResult{}, err
	}
	var headers []string
	rows := make([][]string, 0)
	switch reportType {
	case "exceptions":
		items, err := s.store.ListExceptionsForReportExport(ctx, repository.ReportExportFilterParams{
			ReportFilterParams: scope.params,
			Status:             status,
			Severity:           severity,
			AssigneeID:         input.AssigneeID,
		})
		if err != nil {
			return ExportResult{}, err
		}
		headers = []string{
			"id", "layer", "type", "reason_code", "severity", "status",
			"entity_type", "entity_id", "amount_minor", "currency",
			"assignee_id", "run_id", "opened_at", "due_at", "resolved_at", "closed_at",
			"resolution_type", "resolution_reason_code", "aging_days", "aging_bucket",
			"is_overdue", "is_escalated",
		}
		now := time.Now().UTC()
		for _, item := range items {
			age := domain.ExceptionAge(item, now)
			rows = append(rows, []string{
				item.ID.String(),
				string(item.Layer),
				item.Type,
				item.ReasonCode,
				string(item.Severity),
				string(item.Status),
				item.EntityType,
				item.EntityID.String(),
				formatInt64Ptr(item.AmountMinor),
				item.Currency,
				formatUUIDPtr(item.AssigneeID),
				formatUUIDPtr(item.RunID),
				item.OpenedAt.UTC().Format(time.RFC3339Nano),
				formatTimePtr(item.DueAt),
				formatTimePtr(item.ResolvedAt),
				formatTimePtr(item.ClosedAt),
				formatStringPtr(item.ResolutionType),
				formatStringPtr(item.ResolutionReasonCode),
				strconv.Itoa(int(age / (24 * time.Hour))),
				string(domain.ExceptionAgingBucketFor(age)),
				strconv.FormatBool(domain.ExceptionIsOverdue(item, now)),
				strconv.FormatBool(domain.ExceptionIsEscalated(item, now)),
			})
		}
	case "exception-aging":
		report, err := s.ExceptionAging(ctx, tenant, filter)
		if err != nil {
			return ExportResult{}, err
		}
		headers = []string{"group", "name", "count"}
		for _, bucket := range report.Buckets {
			rows = append(rows, []string{"bucket", bucket.Bucket, strconv.Itoa(bucket.Count)})
		}
		for _, severity := range report.BySeverity {
			rows = append(rows, []string{"severity", severity.Severity, strconv.Itoa(severity.Count)})
		}
		for _, layer := range report.ByLayer {
			rows = append(rows, []string{"layer", layer.Layer, strconv.Itoa(layer.Count)})
		}
	case "settlement-variance":
		report, err := s.SettlementVariance(ctx, tenant, filter)
		if err != nil {
			return ExportResult{}, err
		}
		headers = []string{
			"batch_id", "provider_account_id", "batch_ref", "period_start", "period_end",
			"currency", "gross_minor", "fee_minor", "tax_minor", "net_minor", "status",
			"occurred_at", "expected_fee_minor", "actual_fee_minor", "variance_minor",
		}
		for _, batch := range report.Batches {
			rows = append(rows, []string{
				batch.BatchID.String(),
				batch.ProviderAccountID.String(),
				formatStringPtr(batch.BatchRef),
				batch.PeriodStart,
				batch.PeriodEnd,
				batch.Currency,
				strconv.FormatInt(batch.GrossMinor, 10),
				strconv.FormatInt(batch.FeeMinor, 10),
				strconv.FormatInt(batch.TaxMinor, 10),
				strconv.FormatInt(batch.NetMinor, 10),
				batch.Status,
				batch.OccurredAt.UTC().Format(time.RFC3339Nano),
				formatInt64Ptr(batch.ExpectedFeeMinor),
				formatInt64Ptr(batch.ActualFeeMinor),
				strconv.FormatInt(batch.VarianceMinor, 10),
			})
		}
	case "bank-status":
		report, err := s.BankStatus(ctx, tenant, filter)
		if err != nil {
			return ExportResult{}, err
		}
		headers = []string{
			"bank_account_id", "bank_name", "currency", "bank_credit_minor", "bank_fee_minor",
			"bank_return_minor", "adjustment_credit_minor", "adjustment_debit_minor",
			"net_bank_credit_minor", "matched_minor", "awaiting_minor",
		}
		for _, account := range report.BankAccounts {
			rows = append(rows, []string{
				account.BankAccountID.String(),
				account.BankName,
				account.Currency,
				strconv.FormatInt(account.BankCreditMinor, 10),
				strconv.FormatInt(account.BankFeeMinor, 10),
				strconv.FormatInt(account.BankReturnMinor, 10),
				strconv.FormatInt(account.AdjustmentCreditMinor, 10),
				strconv.FormatInt(account.AdjustmentDebitMinor, 10),
				strconv.FormatInt(account.NetBankCreditMinor, 10),
				strconv.FormatInt(account.MatchedMinor, 10),
				strconv.FormatInt(account.AwaitingMinor, 10),
			})
		}
	}
	body, err := encodeCSV(headers, rows)
	if err != nil {
		return ExportResult{}, err
	}
	filename := fmt.Sprintf("%s-%s.csv", reportType, time.Now().UTC().Format("20060102"))
	return ExportResult{Filename: filename, ContentType: "text/csv; charset=utf-8", Body: body}, nil
}

func encodeCSV(headers []string, rows [][]string) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	if err := writer.Write(headers); err != nil {
		return nil, err
	}
	if err := writer.WriteAll(rows); err != nil {
		return nil, err
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func formatInt64Ptr(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

func formatUUIDPtr(value *uuid.UUID) string {
	if value == nil {
		return ""
	}
	return value.String()
}

func formatStringPtr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func formatTimePtr(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func (s *Service) BankStatus(ctx context.Context, tenant repository.Tenant, filter Filter) (BankStatusReport, error) {
	scope, err := s.resolveScope(ctx, tenant, filter)
	if err != nil {
		return BankStatusReport{}, err
	}
	report := BankStatusReport{
		Filters:      scope.echo,
		BankAccounts: make([]BankAccountStatusResponse, 0),
	}
	if scope.layer != nil && *scope.layer != domain.RuleLayerBank {
		return report, nil
	}
	rows, err := s.store.ListBankAccountStatusRows(ctx, scope.params)
	if err != nil {
		return BankStatusReport{}, err
	}
	for _, row := range rows {
		awaiting := row.BankCreditMinor - row.MatchedMinor
		if awaiting < 0 {
			awaiting = 0
		}
		net := row.BankCreditMinor - row.BankFeeMinor - row.BankReturnMinor + row.AdjustmentCreditMinor - row.AdjustmentDebitMinor
		item := BankAccountStatusResponse{
			BankAccountID:         row.BankAccountID,
			BankName:              row.BankName,
			Currency:              row.Currency,
			BankCreditMinor:       row.BankCreditMinor,
			BankFeeMinor:          row.BankFeeMinor,
			BankReturnMinor:       row.BankReturnMinor,
			AdjustmentCreditMinor: row.AdjustmentCreditMinor,
			AdjustmentDebitMinor:  row.AdjustmentDebitMinor,
			NetBankCreditMinor:    net,
			MatchedMinor:          row.MatchedMinor,
			AwaitingMinor:         awaiting,
		}
		report.BankAccounts = append(report.BankAccounts, item)
		report.Totals.BankCreditMinor += item.BankCreditMinor
		report.Totals.BankFeeMinor += item.BankFeeMinor
		report.Totals.BankReturnMinor += item.BankReturnMinor
		report.Totals.AdjustmentCreditMinor += item.AdjustmentCreditMinor
		report.Totals.AdjustmentDebitMinor += item.AdjustmentDebitMinor
		report.Totals.NetBankCreditMinor += item.NetBankCreditMinor
		report.Totals.MatchedMinor += item.MatchedMinor
		report.Totals.AwaitingMinor += item.AwaitingMinor
	}
	return report, nil
}
