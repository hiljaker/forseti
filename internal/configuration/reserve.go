package configuration

import (
	"context"
	"math"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type CreateReservePolicyInput struct {
	Basis                string
	Rate                 string
	ReleaseDelayDays     int
	ReleaseFrequency     string
	MinimumBalanceMinor  int64
	AllowedNegativeMinor int64
	EarlyReleaseOnRefund bool
	EffectiveFrom        string
}

type UpdateReservePolicyInput struct {
	Status               *string
	Basis                *string
	Rate                 *string
	ReleaseDelayDays     *int
	ReleaseFrequency     *string
	MinimumBalanceMinor  *int64
	AllowedNegativeMinor *int64
	EarlyReleaseOnRefund *bool
	EffectiveFrom        *string
}

func (s *Service) ListReservePolicies(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) ([]domain.ReservePolicy, error) {
	return s.store.ListReservePoliciesByProvider(ctx, tenant, providerAccountID)
}

func (s *Service) GetReservePolicy(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ReservePolicy, error) {
	return s.store.GetReservePolicy(ctx, tenant, id)
}

func (s *Service) CreateReservePolicy(ctx context.Context, tenant repository.Tenant, audit AuditInfo, providerAccountID uuid.UUID, input CreateReservePolicyInput) (domain.ReservePolicy, error) {
	fields := make([]FieldError, 0, 7)

	basis := domain.ReserveBasis(strings.ToLower(strings.TrimSpace(input.Basis)))
	if basis == "" {
		basis = domain.ReserveBasisGross
	}
	if basis != domain.ReserveBasisGross && basis != domain.ReserveBasisNet {
		fields = append(fields, FieldError{Field: "basis", Message: "must be gross or net"})
	}

	rate, ok := domain.ParseRate(input.Rate)
	if !ok {
		fields = append(fields, FieldError{Field: "rate", Message: "must be a decimal between 0 and 1 with up to 4 decimal places"})
	}
	if input.ReleaseDelayDays < 0 || input.ReleaseDelayDays > math.MaxInt32 {
		fields = append(fields, FieldError{Field: "release_delay_days", Message: "must be between 0 and 2147483647"})
	}

	frequency := domain.ReleaseFrequency(strings.ToLower(strings.TrimSpace(input.ReleaseFrequency)))
	if frequency == "" {
		frequency = domain.ReleaseFrequencyDaily
	}
	switch frequency {
	case domain.ReleaseFrequencyDaily, domain.ReleaseFrequencyWeekly, domain.ReleaseFrequencyMonthly:
	default:
		fields = append(fields, FieldError{Field: "release_frequency", Message: "must be daily, weekly, or monthly"})
	}

	if input.MinimumBalanceMinor < 0 {
		fields = append(fields, FieldError{Field: "minimum_balance_minor", Message: "must be greater than or equal to 0"})
	}
	if input.AllowedNegativeMinor < 0 {
		fields = append(fields, FieldError{Field: "allowed_negative_minor", Message: "must be greater than or equal to 0"})
	}

	effectiveFrom, fieldErr := validateEffectiveFrom(input.EffectiveFrom)
	if fieldErr != nil {
		fields = append(fields, *fieldErr)
	} else if !effectiveFrom.Equal(todayGMT7()) {
		fields = append(fields, FieldError{Field: "effective_from", Message: "must be today because only one reserve policy can be active"})
	}

	if len(fields) > 0 {
		return domain.ReservePolicy{}, &ValidationError{Fields: fields}
	}

	return s.store.CreateReservePolicy(ctx, repository.CreateReservePolicyParams{
		Tenant:               tenant,
		ProviderAccountID:    providerAccountID,
		Basis:                basis,
		Rate:                 rate,
		ReleaseDelayDays:     input.ReleaseDelayDays,
		ReleaseFrequency:     frequency,
		MinimumBalanceMinor:  input.MinimumBalanceMinor,
		AllowedNegativeMinor: input.AllowedNegativeMinor,
		EarlyReleaseOnRefund: input.EarlyReleaseOnRefund,
		EffectiveFrom:        effectiveFrom,
		Audit:                repositoryAudit(audit),
	})
}

func (s *Service) UpdateReservePolicy(ctx context.Context, tenant repository.Tenant, audit AuditInfo, reservePolicyID uuid.UUID, input UpdateReservePolicyInput) (domain.ReservePolicy, error) {
	if hasReservePolicyValueChanges(input) {
		return domain.ReservePolicy{}, ErrImmutable
	}
	if input.Status == nil {
		return domain.ReservePolicy{}, &ValidationError{Fields: []FieldError{{Field: "body", Message: "status is required"}}}
	}

	status := domain.ConfigStatus(strings.ToLower(strings.TrimSpace(*input.Status)))
	if status != domain.ConfigStatusActive && status != domain.ConfigStatusInactive {
		return domain.ReservePolicy{}, &ValidationError{Fields: []FieldError{{Field: "status", Message: "must be active or inactive"}}}
	}

	return s.store.UpdateReservePolicyStatus(ctx, repository.UpdateReservePolicyStatusParams{
		Tenant: tenant,
		ID:     reservePolicyID,
		Status: status,
		Audit:  repositoryAudit(audit),
	})
}

func hasReservePolicyValueChanges(input UpdateReservePolicyInput) bool {
	return input.Basis != nil ||
		input.Rate != nil ||
		input.ReleaseDelayDays != nil ||
		input.ReleaseFrequency != nil ||
		input.MinimumBalanceMinor != nil ||
		input.AllowedNegativeMinor != nil ||
		input.EarlyReleaseOnRefund != nil ||
		input.EffectiveFrom != nil
}
