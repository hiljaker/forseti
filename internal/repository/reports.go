package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type ReportFilterParams struct {
	Tenant            Tenant
	PeriodID          *uuid.UUID
	ProviderAccountID *uuid.UUID
	Layer             *domain.RuleLayer
	BankAccountID     *uuid.UUID
	FromTime          *time.Time
	ToTime            *time.Time
	FromDate          *time.Time
	ToDate            *time.Time
}

type PaymentReportSummary struct {
	ExpectedMinor int64
	MatchedMinor  int64
	PendingMinor  int64
}

type SettlementReportSummary struct {
	GrossMinor int64
	FeeMinor   int64
	TaxMinor   int64
	NetMinor   int64
	BatchCount int
}

type BankReportSummary struct {
	CreditMinor  int64
	MatchedMinor int64
}

type ExceptionLayerSummary struct {
	Layer           domain.ExceptionLayer
	OpenCount       int
	OpenAmountMinor int64
}

type OpenExceptionReportRow struct {
	ID         uuid.UUID
	Layer      domain.ExceptionLayer
	Severity   domain.ExceptionSeverity
	Status     domain.ExceptionStatus
	OpenedAt   time.Time
	DueAt      *time.Time
	AssigneeID *uuid.UUID
}

type SettlementVarianceRow struct {
	ID                  uuid.UUID
	ProviderAccountID   uuid.UUID
	BatchRef            *string
	PeriodStart         time.Time
	PeriodEnd           time.Time
	Currency            string
	GrossMinor          int64
	FeeMinor            int64
	TaxMinor            int64
	NetMinor            int64
	Status              string
	OccurredAt          time.Time
	DiscrepancyEvidence json.RawMessage
}

type BankAccountStatusRow struct {
	BankAccountID         uuid.UUID
	BankName              string
	Currency              string
	BankCreditMinor       int64
	BankFeeMinor          int64
	BankReturnMinor       int64
	AdjustmentCreditMinor int64
	AdjustmentDebitMinor  int64
	MatchedMinor          int64
}

func reportLayerText(layer *domain.RuleLayer) *string {
	if layer == nil {
		return nil
	}
	value := string(*layer)
	return &value
}

func (r *Repository) ReportPaymentSummary(ctx context.Context, params ReportFilterParams) (PaymentReportSummary, error) {
	row, err := r.queries.ReportPaymentSummary(ctx, sqlcgen.ReportPaymentSummaryParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		FromTime:          nullableTimestamptz(params.FromTime),
		ToTime:            nullableTimestamptz(params.ToTime),
	})
	if err != nil {
		return PaymentReportSummary{}, mapError(err)
	}
	return PaymentReportSummary{
		ExpectedMinor: row.ExpectedMinor,
		MatchedMinor:  row.MatchedMinor,
		PendingMinor:  row.PendingMinor,
	}, nil
}

func (r *Repository) ReportSettlementSummary(ctx context.Context, params ReportFilterParams) (SettlementReportSummary, error) {
	row, err := r.queries.ReportSettlementSummary(ctx, sqlcgen.ReportSettlementSummaryParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		FromTime:          nullableTimestamptz(params.FromTime),
		ToTime:            nullableTimestamptz(params.ToTime),
	})
	if err != nil {
		return SettlementReportSummary{}, mapError(err)
	}
	return SettlementReportSummary{
		GrossMinor: row.GrossMinor,
		FeeMinor:   row.FeeMinor,
		TaxMinor:   row.TaxMinor,
		NetMinor:   row.NetMinor,
		BatchCount: row.BatchCount,
	}, nil
}

func (r *Repository) ReportBankSummary(ctx context.Context, params ReportFilterParams) (BankReportSummary, error) {
	row, err := r.queries.ReportBankSummary(ctx, sqlcgen.ReportBankSummaryParams{
		OrganizationID: params.Tenant.OrganizationID(),
		FromDate:       nullableDate(params.FromDate),
		ToDate:         nullableDate(params.ToDate),
	})
	if err != nil {
		return BankReportSummary{}, mapError(err)
	}
	return BankReportSummary{CreditMinor: row.CreditMinor, MatchedMinor: row.MatchedMinor}, nil
}

func (r *Repository) ReportExceptionSummaryByLayer(ctx context.Context, params ReportFilterParams) ([]ExceptionLayerSummary, error) {
	rows, err := r.queries.ReportExceptionSummaryByLayer(ctx, sqlcgen.ReportExceptionSummaryByLayerParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		Layer:             nullableTextPtr(reportLayerText(params.Layer)),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		PeriodID:          nullableUUID(params.PeriodID),
		FromTime:          nullableTimestamptz(params.FromTime),
		ToTime:            nullableTimestamptz(params.ToTime),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]ExceptionLayerSummary, 0, len(rows))
	for _, row := range rows {
		items = append(items, ExceptionLayerSummary{
			Layer:           domain.ExceptionLayer(row.Layer),
			OpenCount:       row.OpenCount,
			OpenAmountMinor: row.OpenAmountMinor,
		})
	}
	return items, nil
}

func (r *Repository) ListOpenExceptionsForReport(ctx context.Context, params ReportFilterParams) ([]OpenExceptionReportRow, error) {
	rows, err := r.queries.ListOpenExceptionsForReport(ctx, sqlcgen.ListOpenExceptionsForReportParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		Layer:             nullableTextPtr(reportLayerText(params.Layer)),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		PeriodID:          nullableUUID(params.PeriodID),
		FromTime:          nullableTimestamptz(params.FromTime),
		ToTime:            nullableTimestamptz(params.ToTime),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]OpenExceptionReportRow, 0, len(rows))
	for _, row := range rows {
		items = append(items, OpenExceptionReportRow{
			ID:         row.ID,
			Layer:      domain.ExceptionLayer(row.Layer),
			Severity:   domain.ExceptionSeverity(row.Severity),
			Status:     domain.ExceptionStatus(row.Status),
			OpenedAt:   row.OpenedAt.Time.UTC(),
			DueAt:      timePtr(row.DueAt),
			AssigneeID: uuidPtr(row.AssigneeID),
		})
	}
	return items, nil
}

func (r *Repository) ReportLatestRun(ctx context.Context, params ReportFilterParams) (*domain.ReconciliationRun, error) {
	row, err := r.queries.ReportLatestRun(ctx, sqlcgen.ReportLatestRunParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		PeriodID:          nullableUUID(params.PeriodID),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		Layer:             nullableTextPtr(reportLayerText(params.Layer)),
	})
	if err != nil {
		mapped := mapError(err)
		if mapped == ErrNotFound {
			return nil, nil
		}
		return nil, mapped
	}
	run := reconciliationRunFromRow(row)
	return &run, nil
}

func (r *Repository) ListSettlementVarianceRows(ctx context.Context, params ReportFilterParams) ([]SettlementVarianceRow, error) {
	rows, err := r.queries.ListSettlementVarianceRows(ctx, sqlcgen.ListSettlementVarianceRowsParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		FromTime:          nullableTimestamptz(params.FromTime),
		ToTime:            nullableTimestamptz(params.ToTime),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]SettlementVarianceRow, 0, len(rows))
	for _, row := range rows {
		items = append(items, SettlementVarianceRow{
			ID:                  row.ID,
			ProviderAccountID:   row.ProviderAccountID,
			BatchRef:            textPtr(row.BatchRef),
			PeriodStart:         row.PeriodStart.Time.UTC(),
			PeriodEnd:           row.PeriodEnd.Time.UTC(),
			Currency:            row.Currency,
			GrossMinor:          row.GrossMinor,
			FeeMinor:            row.FeeMinor,
			TaxMinor:            row.TaxMinor,
			NetMinor:            row.NetMinor,
			Status:              row.Status,
			OccurredAt:          row.OccurredAt.Time.UTC(),
			DiscrepancyEvidence: json.RawMessage(row.DiscrepancyEvidence),
		})
	}
	return items, nil
}

type ReportExportFilterParams struct {
	ReportFilterParams
	Status     *domain.ExceptionStatus
	Severity   *domain.ExceptionSeverity
	AssigneeID *uuid.UUID
}

func (r *Repository) ListExceptionsForReportExport(ctx context.Context, params ReportExportFilterParams) ([]domain.ExceptionCase, error) {
	var status, severity *string
	if params.Status != nil {
		value := string(*params.Status)
		status = &value
	}
	if params.Severity != nil {
		value := string(*params.Severity)
		severity = &value
	}
	rows, err := r.queries.ListExceptionsForReportExport(ctx, sqlcgen.ListExceptionsForReportExportParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		Layer:             nullableTextPtr(reportLayerText(params.Layer)),
		Status:            nullableTextPtr(status),
		Severity:          nullableTextPtr(severity),
		AssigneeID:        nullableUUID(params.AssigneeID),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		PeriodID:          nullableUUID(params.PeriodID),
		FromTime:          nullableTimestamptz(params.FromTime),
		ToTime:            nullableTimestamptz(params.ToTime),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.ExceptionCase, 0, len(rows))
	for _, row := range rows {
		items = append(items, exceptionCaseFromRow(row))
	}
	return items, nil
}

func (r *Repository) ListBankAccountStatusRows(ctx context.Context, params ReportFilterParams) ([]BankAccountStatusRow, error) {
	rows, err := r.queries.ListBankAccountStatusRows(ctx, sqlcgen.ListBankAccountStatusRowsParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		BankAccountID:     nullableUUID(params.BankAccountID),
		ProviderAccountID: nullableUUID(params.ProviderAccountID),
		FromDate:          nullableDate(params.FromDate),
		ToDate:            nullableDate(params.ToDate),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]BankAccountStatusRow, 0, len(rows))
	for _, row := range rows {
		items = append(items, BankAccountStatusRow{
			BankAccountID:         row.BankAccountID,
			BankName:              row.BankName,
			Currency:              row.Currency,
			BankCreditMinor:       row.BankCreditMinor,
			BankFeeMinor:          row.BankFeeMinor,
			BankReturnMinor:       row.BankReturnMinor,
			AdjustmentCreditMinor: row.AdjustmentCreditMinor,
			AdjustmentDebitMinor:  row.AdjustmentDebitMinor,
			MatchedMinor:          row.MatchedMinor,
		})
	}
	return items, nil
}
