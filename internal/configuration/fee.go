package configuration

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type CreateFeeScheduleInput struct {
	Percentage        string
	FixedFeeMinor     int64
	VATRate           string
	WithholdingRate   string
	WithholdingBasis  string
	FeeTiming         string
	FeeToleranceMinor int64
	EffectiveFrom     string
	EffectiveTo       string
}

type UpdateFeeScheduleInput struct {
	Status           *string
	EffectiveTo      *string
	Percentage       *string
	FixedFeeMinor    *int64
	VATRate          *string
	WithholdingRate  *string
	WithholdingBasis *string
	EffectiveFrom    *string
}

func (s *Service) ListFeeSchedules(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) ([]domain.FeeSchedule, error) {
	return s.store.ListFeeSchedulesByProvider(ctx, tenant, providerAccountID)
}

func (s *Service) GetFeeSchedule(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.FeeSchedule, error) {
	return s.store.GetFeeSchedule(ctx, tenant, id)
}

func (s *Service) CreateFeeSchedule(ctx context.Context, tenant repository.Tenant, audit AuditInfo, providerAccountID uuid.UUID, input CreateFeeScheduleInput) (domain.FeeSchedule, error) {
	fields := make([]FieldError, 0, 6)

	percentage, ok := domain.ParseRate(input.Percentage)
	if !ok {
		fields = append(fields, FieldError{Field: "percentage", Message: "must be a decimal between 0 and 1 with up to 4 decimal places"})
	}
	if input.FixedFeeMinor < 0 {
		fields = append(fields, FieldError{Field: "fixed_fee_minor", Message: "must be greater than or equal to 0"})
	}

	vatRate, ok := parseOptionalRate(input.VATRate)
	if !ok {
		fields = append(fields, FieldError{Field: "vat_rate", Message: "must be a decimal between 0 and 1 with up to 4 decimal places"})
	}
	withholdingRate, ok := parseOptionalRate(input.WithholdingRate)
	if !ok {
		fields = append(fields, FieldError{Field: "withholding_rate", Message: "must be a decimal between 0 and 1 with up to 4 decimal places"})
	}

	basis := domain.WithholdingBasis(strings.ToLower(strings.TrimSpace(input.WithholdingBasis)))
	if basis == "" {
		basis = domain.WithholdingBasisGross
	}
	if basis != domain.WithholdingBasisGross && basis != domain.WithholdingBasisFee {
		fields = append(fields, FieldError{Field: "withholding_basis", Message: "must be gross or fee"})
	}

	feeTiming := domain.FeeTiming(strings.ToLower(strings.TrimSpace(input.FeeTiming)))
	if feeTiming == "" {
		feeTiming = domain.FeeTimingAtSettlement
	}
	if feeTiming != domain.FeeTimingAtSettlement && feeTiming != domain.FeeTimingAtPayout {
		fields = append(fields, FieldError{Field: "fee_timing", Message: "must be at_settlement or at_payout"})
	}
	if input.FeeToleranceMinor < 0 {
		fields = append(fields, FieldError{Field: "fee_tolerance_minor", Message: "must be greater than or equal to 0"})
	}

	effectiveFrom, fieldErr := validateEffectiveFrom(input.EffectiveFrom)
	if fieldErr != nil {
		fields = append(fields, *fieldErr)
	}
	var effectiveTo *time.Time
	if fieldErr == nil {
		var toErr *FieldError
		effectiveTo, toErr = validateEffectiveTo(input.EffectiveTo, effectiveFrom)
		if toErr != nil {
			fields = append(fields, *toErr)
		}
	}

	if len(fields) > 0 {
		return domain.FeeSchedule{}, &ValidationError{Fields: fields}
	}

	return s.store.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenant,
		ProviderAccountID: providerAccountID,
		Percentage:        percentage,
		FixedFeeMinor:     input.FixedFeeMinor,
		VATRate:           vatRate,
		WithholdingRate:   withholdingRate,
		WithholdingBasis:  basis,
		FeeTiming:         feeTiming,
		FeeToleranceMinor: input.FeeToleranceMinor,
		EffectiveFrom:     effectiveFrom,
		EffectiveTo:       effectiveTo,
		Audit:             repositoryAudit(audit),
	})
}

func (s *Service) UpdateFeeSchedule(ctx context.Context, tenant repository.Tenant, audit AuditInfo, feeScheduleID uuid.UUID, input UpdateFeeScheduleInput) (domain.FeeSchedule, error) {
	if hasFeeScheduleValueChanges(input) {
		return domain.FeeSchedule{}, ErrImmutable
	}
	if input.Status == nil && input.EffectiveTo == nil {
		return domain.FeeSchedule{}, &ValidationError{Fields: []FieldError{{Field: "body", Message: "status or effective_to is required"}}}
	}

	current, err := s.store.GetFeeSchedule(ctx, tenant, feeScheduleID)
	if err != nil {
		return domain.FeeSchedule{}, err
	}

	fields := make([]FieldError, 0, 2)
	status := current.Status
	if input.Status != nil {
		status = domain.ConfigStatus(strings.ToLower(strings.TrimSpace(*input.Status)))
		if status != domain.ConfigStatusActive && status != domain.ConfigStatusInactive {
			fields = append(fields, FieldError{Field: "status", Message: "must be active or inactive"})
		}
	}

	effectiveTo := current.EffectiveTo
	if input.EffectiveTo != nil {
		if strings.TrimSpace(*input.EffectiveTo) == "" {
			effectiveTo = nil
		} else {
			parsed, parseErr := parseDate(*input.EffectiveTo)
			if parseErr != nil {
				fields = append(fields, FieldError{Field: "effective_to", Message: "must use YYYY-MM-DD"})
			} else if parsed.Before(current.EffectiveFrom) {
				fields = append(fields, FieldError{Field: "effective_to", Message: "must not be before effective_from"})
			} else {
				effectiveTo = &parsed
			}
		}
	}

	if len(fields) > 0 {
		return domain.FeeSchedule{}, &ValidationError{Fields: fields}
	}

	return s.store.UpdateFeeScheduleMetadata(ctx, repository.UpdateFeeScheduleMetadataParams{
		Tenant:      tenant,
		ID:          feeScheduleID,
		Status:      status,
		EffectiveTo: effectiveTo,
		Audit:       repositoryAudit(audit),
	})
}

func hasFeeScheduleValueChanges(input UpdateFeeScheduleInput) bool {
	return input.Percentage != nil ||
		input.FixedFeeMinor != nil ||
		input.VATRate != nil ||
		input.WithholdingRate != nil ||
		input.WithholdingBasis != nil ||
		input.EffectiveFrom != nil
}

func parseOptionalRate(raw string) (domain.Rate, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		value = "0"
	}
	return domain.ParseRate(value)
}
