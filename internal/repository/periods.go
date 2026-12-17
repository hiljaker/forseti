package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

type CreatePeriodParams struct {
	Tenant    Tenant
	StartDate time.Time
	EndDate   time.Time
	Timezone  string
}

func (r *Repository) CreatePeriod(ctx context.Context, params CreatePeriodParams, audit AuditInfo) (domain.Period, error) {
	if !params.Tenant.Valid() {
		return domain.Period{}, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	startDate := dateFromTime(params.StartDate)
	endDate := dateFromTime(params.EndDate)
	if !startDate.Valid || !endDate.Valid {
		return domain.Period{}, fmt.Errorf("%w: period dates are required", ErrInvalidReference)
	}
	if endDate.Time.Before(startDate.Time) {
		return domain.Period{}, fmt.Errorf("%w: period end_date must not be before start_date", ErrInvalidReference)
	}
	timezone := strings.TrimSpace(params.Timezone)
	if timezone == "" {
		timezone = domain.PeriodTimezoneGMTPlus7
	}
	id, err := newID()
	if err != nil {
		return domain.Period{}, err
	}
	var period domain.Period
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CreatePeriod(ctx, sqlcgen.CreatePeriodParams{
			ID:             id,
			OrganizationID: params.Tenant.OrganizationID(),
			StartDate:      startDate,
			EndDate:        endDate,
			Timezone:       timezone,
			Status:         string(domain.PeriodStatusOpen),
			Version:        1,
		})
		if err != nil {
			return mapError(err)
		}
		period = periodFromRow(row)
		after, err := json.Marshal(periodAuditPayload(period))
		if err != nil {
			return fmt.Errorf("marshal period audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      audit,
			Action:     auditActionPeriodCreate,
			EntityType: auditEntityPeriod,
			EntityID:   period.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.Period{}, err
	}
	return period, nil
}

func (r *Repository) GetPeriod(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.Period, error) {
	row, err := r.queries.GetPeriod(ctx, sqlcgen.GetPeriodParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.Period{}, mapError(err)
	}
	return periodFromRow(row), nil
}

type ListPeriodsParams struct {
	Tenant Tenant
	Status *domain.PeriodStatus
	Limit  int
}

func (r *Repository) ListPeriods(ctx context.Context, params ListPeriodsParams) ([]domain.Period, error) {
	limit := params.Limit
	if limit < 1 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var status *string
	if params.Status != nil {
		value := string(*params.Status)
		status = &value
	}
	rows, err := r.queries.ListPeriods(ctx, sqlcgen.ListPeriodsParams{
		OrganizationID: params.Tenant.OrganizationID(),
		Limit:          int32FromInt(limit),
		Status:         nullableTextPtr(status),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.Period, 0, len(rows))
	for _, row := range rows {
		items = append(items, periodFromRow(row))
	}
	return items, nil
}

type periodAudit struct {
	ID        uuid.UUID `json:"id"`
	StartDate string    `json:"start_date"`
	EndDate   string    `json:"end_date"`
	Timezone  string    `json:"timezone"`
	Status    string    `json:"status"`
	Version   int       `json:"version"`
}

func periodAuditPayload(period domain.Period) periodAudit {
	return periodAudit{
		ID:        period.ID,
		StartDate: period.StartDate.UTC().Format("2006-01-02"),
		EndDate:   period.EndDate.UTC().Format("2006-01-02"),
		Timezone:  period.Timezone,
		Status:    string(period.Status),
		Version:   period.Version,
	}
}

func periodFromRow(row sqlcgen.Period) domain.Period {
	return domain.Period{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		StartDate:      row.StartDate.Time.UTC(),
		EndDate:        row.EndDate.Time.UTC(),
		Timezone:       row.Timezone,
		Status:         domain.PeriodStatus(row.Status),
		ClosedAt:       timePtr(row.ClosedAt),
		ClosedBy:       uuidPtr(row.ClosedBy),
		ReopenedAt:     timePtr(row.ReopenedAt),
		ReopenedBy:     uuidPtr(row.ReopenedBy),
		Version:        row.Version,
		CreatedAt:      row.CreatedAt.Time.UTC(),
	}
}
