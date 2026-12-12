package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

type CreateFeeScheduleParams struct {
	Tenant            Tenant
	ProviderAccountID uuid.UUID
	Percentage        domain.Rate
	FixedFeeMinor     int64
	VATRate           domain.Rate
	WithholdingRate   domain.Rate
	WithholdingBasis  domain.WithholdingBasis
	EffectiveFrom     time.Time
	EffectiveTo       *time.Time
	Audit             AuditInfo
}

type UpdateFeeScheduleMetadataParams struct {
	Tenant      Tenant
	ID          uuid.UUID
	Status      domain.ConfigStatus
	EffectiveTo *time.Time
	Audit       AuditInfo
}

func (r *Repository) CreateFeeSchedule(ctx context.Context, params CreateFeeScheduleParams) (domain.FeeSchedule, error) {
	id, err := newID()
	if err != nil {
		return domain.FeeSchedule{}, err
	}
	percentage, err := numericFromRate(params.Percentage)
	if err != nil {
		return domain.FeeSchedule{}, err
	}
	vatRate, err := numericFromRate(params.VATRate)
	if err != nil {
		return domain.FeeSchedule{}, err
	}
	withholdingRate, err := numericFromRate(params.WithholdingRate)
	if err != nil {
		return domain.FeeSchedule{}, err
	}

	var schedule domain.FeeSchedule
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		if _, err := queries.LockProviderAccount(ctx, sqlcgen.LockProviderAccountParams{
			OrganizationID: params.Tenant.OrganizationID(),
			ID:             params.ProviderAccountID,
		}); err != nil {
			return mapError(err)
		}

		version, err := queries.NextFeeScheduleVersion(ctx, sqlcgen.NextFeeScheduleVersionParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
		})
		if err != nil {
			return mapError(err)
		}

		if err := queries.CloseOpenFeeSchedules(ctx, sqlcgen.CloseOpenFeeSchedulesParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
			EffectiveFrom:     dateFromTime(params.EffectiveFrom),
		}); err != nil {
			return mapError(err)
		}

		row, err := queries.CreateFeeSchedule(ctx, sqlcgen.CreateFeeScheduleParams{
			ID:                id,
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
			Version:           version,
			Percentage:        percentage,
			FixedFeeMinor:     params.FixedFeeMinor,
			VatRate:           vatRate,
			WithholdingRate:   withholdingRate,
			WithholdingBasis:  string(params.WithholdingBasis),
			EffectiveFrom:     dateFromTime(params.EffectiveFrom),
			EffectiveTo:       nullableDate(params.EffectiveTo),
			Status:            string(domain.ConfigStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		schedule, err = feeScheduleFromRow(row)
		if err != nil {
			return err
		}

		after, err := json.Marshal(feeScheduleAuditPayload(schedule))
		if err != nil {
			return fmt.Errorf("marshal fee schedule audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionFeeScheduleCreate,
			EntityType: auditEntityFeeSchedule,
			EntityID:   schedule.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.FeeSchedule{}, err
	}
	return schedule, nil
}

func (r *Repository) GetFeeSchedule(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.FeeSchedule, error) {
	row, err := r.queries.GetFeeSchedule(ctx, sqlcgen.GetFeeScheduleParams{ID: id, OrganizationID: tenant.OrganizationID()})
	if err != nil {
		return domain.FeeSchedule{}, mapError(err)
	}
	return feeScheduleFromRow(row)
}

func (r *Repository) ListFeeSchedulesByProvider(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID) ([]domain.FeeSchedule, error) {
	rows, err := r.queries.ListFeeSchedulesByProvider(ctx, sqlcgen.ListFeeSchedulesByProviderParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
	})
	if err != nil {
		return nil, mapError(err)
	}

	schedules := make([]domain.FeeSchedule, 0, len(rows))
	for _, row := range rows {
		schedule, err := feeScheduleFromRow(row)
		if err != nil {
			return nil, err
		}
		schedules = append(schedules, schedule)
	}
	return schedules, nil
}

func (r *Repository) UpdateFeeScheduleMetadata(ctx context.Context, params UpdateFeeScheduleMetadataParams) (domain.FeeSchedule, error) {
	var schedule domain.FeeSchedule
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		oldRow, err := queries.GetFeeSchedule(ctx, sqlcgen.GetFeeScheduleParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current, err := feeScheduleFromRow(oldRow)
		if err != nil {
			return err
		}
		before, err := json.Marshal(feeScheduleAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal fee schedule audit before: %w", err)
		}

		row, err := queries.UpdateFeeScheduleMetadata(ctx, sqlcgen.UpdateFeeScheduleMetadataParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			Status:         string(params.Status),
			EffectiveTo:    nullableDate(params.EffectiveTo),
		})
		if err != nil {
			return mapError(err)
		}
		schedule, err = feeScheduleFromRow(row)
		if err != nil {
			return err
		}

		after, err := json.Marshal(feeScheduleAuditPayload(schedule))
		if err != nil {
			return fmt.Errorf("marshal fee schedule audit after: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionFeeScheduleUpdate,
			EntityType: auditEntityFeeSchedule,
			EntityID:   schedule.ID,
			Before:     before,
			After:      after,
		})
	})
	if err != nil {
		return domain.FeeSchedule{}, err
	}
	return schedule, nil
}

type CreateReservePolicyParams struct {
	Tenant               Tenant
	ProviderAccountID    uuid.UUID
	Basis                domain.ReserveBasis
	Rate                 domain.Rate
	ReleaseDelayDays     int
	ReleaseFrequency     domain.ReleaseFrequency
	MinimumBalanceMinor  int64
	AllowedNegativeMinor int64
	EarlyReleaseOnRefund bool
	EffectiveFrom        time.Time
	Audit                AuditInfo
}

type UpdateReservePolicyStatusParams struct {
	Tenant Tenant
	ID     uuid.UUID
	Status domain.ConfigStatus
	Audit  AuditInfo
}

func (r *Repository) CreateReservePolicy(ctx context.Context, params CreateReservePolicyParams) (domain.ReservePolicy, error) {
	id, err := newID()
	if err != nil {
		return domain.ReservePolicy{}, err
	}
	rate, err := numericFromRate(params.Rate)
	if err != nil {
		return domain.ReservePolicy{}, err
	}

	var policy domain.ReservePolicy
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		if _, err := queries.LockProviderAccount(ctx, sqlcgen.LockProviderAccountParams{
			OrganizationID: params.Tenant.OrganizationID(),
			ID:             params.ProviderAccountID,
		}); err != nil {
			return mapError(err)
		}

		version, err := queries.NextReservePolicyVersion(ctx, sqlcgen.NextReservePolicyVersionParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
		})
		if err != nil {
			return mapError(err)
		}

		if err := queries.DeactivateActiveReservePolicies(ctx, sqlcgen.DeactivateActiveReservePoliciesParams{
			OrganizationID:    params.Tenant.OrganizationID(),
			ProviderAccountID: params.ProviderAccountID,
		}); err != nil {
			return mapError(err)
		}

		row, err := queries.CreateReservePolicy(ctx, sqlcgen.CreateReservePolicyParams{
			ID:                   id,
			OrganizationID:       params.Tenant.OrganizationID(),
			ProviderAccountID:    params.ProviderAccountID,
			Version:              version,
			Basis:                string(params.Basis),
			Rate:                 rate,
			ReleaseDelayDays:     int32(params.ReleaseDelayDays),
			ReleaseFrequency:     string(params.ReleaseFrequency),
			MinimumBalanceMinor:  params.MinimumBalanceMinor,
			AllowedNegativeMinor: params.AllowedNegativeMinor,
			EarlyReleaseOnRefund: params.EarlyReleaseOnRefund,
			EffectiveFrom:        dateFromTime(params.EffectiveFrom),
			Status:               string(domain.ConfigStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		policy, err = reservePolicyFromRow(row)
		if err != nil {
			return err
		}

		after, err := json.Marshal(reservePolicyAuditPayload(policy))
		if err != nil {
			return fmt.Errorf("marshal reserve policy audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionReservePolicyCreate,
			EntityType: auditEntityReservePolicy,
			EntityID:   policy.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.ReservePolicy{}, err
	}
	return policy, nil
}

func (r *Repository) GetReservePolicy(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.ReservePolicy, error) {
	row, err := r.queries.GetReservePolicy(ctx, sqlcgen.GetReservePolicyParams{ID: id, OrganizationID: tenant.OrganizationID()})
	if err != nil {
		return domain.ReservePolicy{}, mapError(err)
	}
	return reservePolicyFromRow(row)
}

func (r *Repository) ListReservePoliciesByProvider(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID) ([]domain.ReservePolicy, error) {
	rows, err := r.queries.ListReservePoliciesByProvider(ctx, sqlcgen.ListReservePoliciesByProviderParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
	})
	if err != nil {
		return nil, mapError(err)
	}

	policies := make([]domain.ReservePolicy, 0, len(rows))
	for _, row := range rows {
		policy, err := reservePolicyFromRow(row)
		if err != nil {
			return nil, err
		}
		policies = append(policies, policy)
	}
	return policies, nil
}

func (r *Repository) UpdateReservePolicyStatus(ctx context.Context, params UpdateReservePolicyStatusParams) (domain.ReservePolicy, error) {
	var policy domain.ReservePolicy
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		oldRow, err := queries.GetReservePolicy(ctx, sqlcgen.GetReservePolicyParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current, err := reservePolicyFromRow(oldRow)
		if err != nil {
			return err
		}
		before, err := json.Marshal(reservePolicyAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal reserve policy audit before: %w", err)
		}

		row, err := queries.UpdateReservePolicyStatus(ctx, sqlcgen.UpdateReservePolicyStatusParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			Status:         string(params.Status),
		})
		if err != nil {
			return mapError(err)
		}
		policy, err = reservePolicyFromRow(row)
		if err != nil {
			return err
		}

		after, err := json.Marshal(reservePolicyAuditPayload(policy))
		if err != nil {
			return fmt.Errorf("marshal reserve policy audit after: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionReservePolicyUpdate,
			EntityType: auditEntityReservePolicy,
			EntityID:   policy.ID,
			Before:     before,
			After:      after,
		})
	})
	if err != nil {
		return domain.ReservePolicy{}, err
	}
	return policy, nil
}

func feeScheduleFromRow(row sqlcgen.FeeSchedule) (domain.FeeSchedule, error) {
	percentage, err := rateFromNumeric(row.Percentage)
	if err != nil {
		return domain.FeeSchedule{}, err
	}
	vatRate, err := rateFromNumeric(row.VatRate)
	if err != nil {
		return domain.FeeSchedule{}, err
	}
	withholdingRate, err := rateFromNumeric(row.WithholdingRate)
	if err != nil {
		return domain.FeeSchedule{}, err
	}

	schedule := domain.FeeSchedule{
		ID:                row.ID,
		OrganizationID:    row.OrganizationID,
		ProviderAccountID: row.ProviderAccountID,
		Version:           int(row.Version),
		Percentage:        percentage,
		FixedFeeMinor:     row.FixedFeeMinor,
		VATRate:           vatRate,
		WithholdingRate:   withholdingRate,
		WithholdingBasis:  domain.WithholdingBasis(row.WithholdingBasis),
		EffectiveFrom:     row.EffectiveFrom.Time.UTC(),
		Status:            domain.ConfigStatus(row.Status),
		CreatedAt:         row.CreatedAt.Time.UTC(),
	}
	if row.EffectiveTo.Valid {
		effectiveTo := row.EffectiveTo.Time.UTC()
		schedule.EffectiveTo = &effectiveTo
	}
	return schedule, nil
}

func reservePolicyFromRow(row sqlcgen.ReservePolicy) (domain.ReservePolicy, error) {
	rate, err := rateFromNumeric(row.Rate)
	if err != nil {
		return domain.ReservePolicy{}, err
	}
	return domain.ReservePolicy{
		ID:                   row.ID,
		OrganizationID:       row.OrganizationID,
		ProviderAccountID:    row.ProviderAccountID,
		Version:              int(row.Version),
		Basis:                domain.ReserveBasis(row.Basis),
		Rate:                 rate,
		ReleaseDelayDays:     int(row.ReleaseDelayDays),
		ReleaseFrequency:     domain.ReleaseFrequency(row.ReleaseFrequency),
		MinimumBalanceMinor:  row.MinimumBalanceMinor,
		AllowedNegativeMinor: row.AllowedNegativeMinor,
		EarlyReleaseOnRefund: row.EarlyReleaseOnRefund,
		EffectiveFrom:        row.EffectiveFrom.Time.UTC(),
		Status:               domain.ConfigStatus(row.Status),
		CreatedAt:            row.CreatedAt.Time.UTC(),
	}, nil
}

func numericFromRate(rate domain.Rate) (pgtype.Numeric, error) {
	var numeric pgtype.Numeric
	if !rate.Valid() {
		return numeric, fmt.Errorf("invalid rate %q", rate)
	}
	if err := numeric.Scan(rate.String()); err != nil {
		return numeric, fmt.Errorf("encode rate: %w", err)
	}
	return numeric, nil
}

func rateFromNumeric(numeric pgtype.Numeric) (domain.Rate, error) {
	value, err := numeric.Value()
	if err != nil {
		return "", fmt.Errorf("decode rate: %w", err)
	}
	text, ok := value.(string)
	if !ok {
		return "", fmt.Errorf("decode rate: unexpected type %T", value)
	}
	rate, ok := domain.ParseRate(text)
	if !ok {
		return "", fmt.Errorf("decode rate: invalid value %q", text)
	}
	return rate, nil
}

func dateFromTime(value time.Time) pgtype.Date {
	return pgtype.Date{Time: value.UTC(), Valid: true}
}

func nullableDate(value *time.Time) pgtype.Date {
	if value == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: value.UTC(), Valid: true}
}

type feeScheduleAudit struct {
	ID                uuid.UUID `json:"id"`
	ProviderAccountID uuid.UUID `json:"provider_account_id"`
	Version           int       `json:"version"`
	Percentage        string    `json:"percentage"`
	FixedFeeMinor     int64     `json:"fixed_fee_minor"`
	VATRate           string    `json:"vat_rate"`
	WithholdingRate   string    `json:"withholding_rate"`
	WithholdingBasis  string    `json:"withholding_basis"`
	EffectiveFrom     string    `json:"effective_from"`
	EffectiveTo       *string   `json:"effective_to,omitempty"`
	Status            string    `json:"status"`
}

func feeScheduleAuditPayload(schedule domain.FeeSchedule) feeScheduleAudit {
	payload := feeScheduleAudit{
		ID:                schedule.ID,
		ProviderAccountID: schedule.ProviderAccountID,
		Version:           schedule.Version,
		Percentage:        schedule.Percentage.String(),
		FixedFeeMinor:     schedule.FixedFeeMinor,
		VATRate:           schedule.VATRate.String(),
		WithholdingRate:   schedule.WithholdingRate.String(),
		WithholdingBasis:  string(schedule.WithholdingBasis),
		EffectiveFrom:     schedule.EffectiveFrom.Format("2006-01-02"),
		Status:            string(schedule.Status),
	}
	if schedule.EffectiveTo != nil {
		effectiveTo := schedule.EffectiveTo.Format("2006-01-02")
		payload.EffectiveTo = &effectiveTo
	}
	return payload
}

type reservePolicyAudit struct {
	ID                   uuid.UUID `json:"id"`
	ProviderAccountID    uuid.UUID `json:"provider_account_id"`
	Version              int       `json:"version"`
	Basis                string    `json:"basis"`
	Rate                 string    `json:"rate"`
	ReleaseDelayDays     int       `json:"release_delay_days"`
	ReleaseFrequency     string    `json:"release_frequency"`
	MinimumBalanceMinor  int64     `json:"minimum_balance_minor"`
	AllowedNegativeMinor int64     `json:"allowed_negative_minor"`
	EarlyReleaseOnRefund bool      `json:"early_release_on_refund"`
	EffectiveFrom        string    `json:"effective_from"`
	Status               string    `json:"status"`
}

func reservePolicyAuditPayload(policy domain.ReservePolicy) reservePolicyAudit {
	return reservePolicyAudit{
		ID:                   policy.ID,
		ProviderAccountID:    policy.ProviderAccountID,
		Version:              policy.Version,
		Basis:                string(policy.Basis),
		Rate:                 policy.Rate.String(),
		ReleaseDelayDays:     policy.ReleaseDelayDays,
		ReleaseFrequency:     string(policy.ReleaseFrequency),
		MinimumBalanceMinor:  policy.MinimumBalanceMinor,
		AllowedNegativeMinor: policy.AllowedNegativeMinor,
		EarlyReleaseOnRefund: policy.EarlyReleaseOnRefund,
		EffectiveFrom:        policy.EffectiveFrom.Format("2006-01-02"),
		Status:               string(policy.Status),
	}
}
