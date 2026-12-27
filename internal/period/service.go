package period

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

type Store interface {
	CreatePeriod(ctx context.Context, params repository.CreatePeriodParams, audit repository.AuditInfo) (domain.Period, error)
	GetPeriod(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Period, error)
	ListPeriods(ctx context.Context, params repository.ListPeriodsParams) ([]domain.Period, error)
	RequestPeriodReopen(ctx context.Context, params repository.RequestPeriodReopenParams) (repository.RequestPeriodReopenResult, error)
	ClosePeriod(ctx context.Context, params repository.ClosePeriodParams) (repository.ClosePeriodResult, error)
	ClassifyLateData(ctx context.Context, params repository.ClassifyLateDataParams) (repository.ClassifyLateDataResult, error)
}

type Config struct {
	MaterialityAmountMinor int64
	MaterialityPercentBps  int64
	MaterialityRecordCount int
}

type Service struct {
	store Store
	cfg   Config
}

func NewService(store Store, cfg Config) *Service {
	if cfg.MaterialityAmountMinor <= 0 {
		cfg.MaterialityAmountMinor = 10_000_000
	}
	if cfg.MaterialityPercentBps <= 0 {
		cfg.MaterialityPercentBps = 100
	}
	if cfg.MaterialityRecordCount <= 0 {
		cfg.MaterialityRecordCount = 10
	}
	return &Service{store: store, cfg: cfg}
}

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "period: validation failed"
}

type CreateInput struct {
	StartDate string
	EndDate   string
	Timezone  string
}

type ListInput struct {
	Status string
	Limit  int
}

func (s *Service) Create(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input CreateInput) (domain.Period, error) {
	fields := make([]FieldError, 0, 3)
	startDate, err := parsePeriodDate(input.StartDate)
	if err != nil {
		fields = append(fields, FieldError{Field: "start_date", Message: "must use YYYY-MM-DD"})
	}
	endDate, err := parsePeriodDate(input.EndDate)
	if err != nil {
		fields = append(fields, FieldError{Field: "end_date", Message: "must use YYYY-MM-DD"})
	}
	if !startDate.IsZero() && !endDate.IsZero() && endDate.Before(startDate) {
		fields = append(fields, FieldError{Field: "end_date", Message: "must not be before start_date"})
	}
	timezone := strings.ToUpper(strings.TrimSpace(input.Timezone))
	if timezone == "" {
		timezone = domain.PeriodTimezoneGMTPlus7
	}
	if timezone != domain.PeriodTimezoneGMTPlus7 {
		fields = append(fields, FieldError{Field: "timezone", Message: "must be GMT+7"})
	}
	if len(fields) > 0 {
		return domain.Period{}, &ValidationError{Fields: fields}
	}
	return s.store.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: startDate,
		EndDate:   endDate,
		Timezone:  timezone,
	}, audit)
}

func (s *Service) Get(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Period, error) {
	return s.store.GetPeriod(ctx, tenant, id)
}

func (s *Service) List(ctx context.Context, tenant repository.Tenant, input ListInput) ([]domain.Period, error) {
	limit := input.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	fields := make([]FieldError, 0, 2)
	if limit < 1 || limit > maxLimit {
		fields = append(fields, FieldError{Field: "limit", Message: "must be between 1 and 200"})
	}
	var status *domain.PeriodStatus
	if raw := strings.TrimSpace(input.Status); raw != "" {
		value := domain.PeriodStatus(strings.ToLower(raw))
		if !value.Valid() {
			fields = append(fields, FieldError{Field: "status", Message: "must be a valid period status"})
		} else {
			status = &value
		}
	}
	if len(fields) > 0 {
		return nil, &ValidationError{Fields: fields}
	}
	return s.store.ListPeriods(ctx, repository.ListPeriodsParams{
		Tenant: tenant,
		Status: status,
		Limit:  limit,
	})
}

type CloseInput struct {
	Note string
}

type CloseResult struct {
	Period  domain.Period
	Summary domain.PeriodCloseSummary
}

func (s *Service) Close(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input CloseInput) (CloseResult, error) {
	note := strings.TrimSpace(input.Note)
	if len(note) > 1000 {
		return CloseResult{}, &ValidationError{Fields: []FieldError{{Field: "note", Message: "must be at most 1000 characters"}}}
	}
	result, err := s.store.ClosePeriod(ctx, repository.ClosePeriodParams{
		Tenant: tenant,
		ID:     id,
		Note:   note,
		Audit:  audit,
	})
	if errors.Is(err, repository.ErrPeriodCloseNoteRequired) {
		return CloseResult{}, &ValidationError{Fields: []FieldError{{Field: "note", Message: "is required when open medium/low exceptions exist"}}}
	}
	if err != nil {
		return CloseResult{}, err
	}
	return CloseResult{Period: result.Period, Summary: result.Summary}, nil
}

type LateDataInput struct {
	OriginalFinancialEntryID uuid.UUID
	AmountMinor              int64
	Direction                string
	RecordCount              int
	Reason                   string
	Evidence                 json.RawMessage
}

type LateDataResult struct {
	Classification domain.LateDataClassification
	Materiality    domain.LateDataMateriality
	OriginalPeriod domain.Period
	TargetPeriod   domain.Period
	Adjustment     *domain.PriorPeriodAdjustment
	ReopenPeriod   *domain.Period
	Approval       *domain.Approval
}

func (s *Service) ClassifyLateData(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, originalPeriodID uuid.UUID, input LateDataInput) (LateDataResult, error) {
	fields := make([]FieldError, 0, 5)
	if input.OriginalFinancialEntryID == uuid.Nil {
		fields = append(fields, FieldError{Field: "original_financial_entry_id", Message: "must be a valid UUID"})
	}
	if input.AmountMinor <= 0 {
		fields = append(fields, FieldError{Field: "amount_minor", Message: "must be greater than 0"})
	}
	direction := domain.FinancialDirection(strings.ToLower(strings.TrimSpace(input.Direction)))
	if direction != domain.FinancialDirectionIn && direction != domain.FinancialDirectionOut {
		fields = append(fields, FieldError{Field: "direction", Message: "must be in or out"})
	}
	recordCount := input.RecordCount
	if recordCount == 0 {
		recordCount = 1
	}
	if recordCount < 1 {
		fields = append(fields, FieldError{Field: "record_count", Message: "must be at least 1"})
	}
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		fields = append(fields, FieldError{Field: "reason", Message: "is required"})
	} else if len(reason) > 1000 {
		fields = append(fields, FieldError{Field: "reason", Message: "must be at most 1000 characters"})
	}
	evidence, err := normalizeLateDataEvidence(input.Evidence)
	if err != nil {
		fields = append(fields, FieldError{Field: "evidence", Message: err.Error()})
	}
	if len(fields) > 0 {
		return LateDataResult{}, &ValidationError{Fields: fields}
	}
	result, err := s.store.ClassifyLateData(ctx, repository.ClassifyLateDataParams{
		Tenant:                   tenant,
		OriginalPeriodID:         originalPeriodID,
		OriginalFinancialEntryID: input.OriginalFinancialEntryID,
		AmountMinor:              input.AmountMinor,
		Direction:                direction,
		RecordCount:              recordCount,
		Reason:                   reason,
		Evidence:                 evidence,
		Policy: domain.LateDataMaterialityPolicy{
			AmountMinor: s.cfg.MaterialityAmountMinor,
			PercentBps:  s.cfg.MaterialityPercentBps,
			RecordCount: s.cfg.MaterialityRecordCount,
		},
		Audit: audit,
	})
	if err != nil {
		return LateDataResult{}, err
	}
	output := LateDataResult{
		Classification: result.Classification,
		Materiality:    result.Materiality,
		OriginalPeriod: result.OriginalPeriod,
		TargetPeriod:   result.TargetPeriod,
		Adjustment:     result.Adjustment,
	}
	if result.Reopen != nil {
		period := result.Reopen.Period
		approval := result.Reopen.Approval
		output.ReopenPeriod = &period
		output.Approval = &approval
	}
	return output, nil
}

func normalizeLateDataEvidence(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`), nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil {
		return nil, fmt.Errorf("must be a JSON object")
	}
	return json.RawMessage(trimmed), nil
}

type ReopenInput struct {
	Reason string
}

type ReopenResult struct {
	Period   domain.Period
	Approval domain.Approval
}

func (s *Service) RequestReopen(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input ReopenInput) (ReopenResult, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" || len(reason) > 1000 {
		message := "is required"
		if len(reason) > 1000 {
			message = "must be at most 1000 characters"
		}
		return ReopenResult{}, &ValidationError{Fields: []FieldError{{Field: "reason", Message: message}}}
	}
	result, err := s.store.RequestPeriodReopen(ctx, repository.RequestPeriodReopenParams{
		Tenant: tenant,
		ID:     id,
		Reason: reason,
		Audit:  audit,
	})
	if err != nil {
		return ReopenResult{}, err
	}
	return ReopenResult{Period: result.Period, Approval: result.Approval}, nil
}

func parsePeriodDate(raw string) (time.Time, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}, &time.ParseError{}
	}
	return time.Parse("2006-01-02", value)
}
