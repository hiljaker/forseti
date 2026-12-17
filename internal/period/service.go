package period

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository"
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
