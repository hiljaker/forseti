package configuration

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type CreateExpectedWindowInput struct {
	ProviderAccountID uuid.UUID
	PaymentMethod     string
	WindowDays        int
	EffectiveFrom     string
	EffectiveTo       string
}

type UpdateExpectedWindowInput struct {
	Status            *string
	EffectiveTo       *string
	ProviderAccountID *uuid.UUID
	PaymentMethod     *string
	WindowDays        *int
	EffectiveFrom     *string
}

func (s *Service) ListExpectedWindows(ctx context.Context, tenant repository.Tenant, providerAccountID *uuid.UUID, paymentMethod string) ([]domain.ExpectedWindow, error) {
	return s.store.ListExpectedWindows(ctx, repository.ListExpectedWindowsParams{
		Tenant:            tenant,
		ProviderAccountID: providerAccountID,
		PaymentMethod:     strings.ToLower(strings.TrimSpace(paymentMethod)),
	})
}

func (s *Service) CreateExpectedWindow(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateExpectedWindowInput) (domain.ExpectedWindow, error) {
	fields := make([]FieldError, 0, 4)
	paymentMethod := strings.ToLower(strings.TrimSpace(input.PaymentMethod))
	if paymentMethod == "" {
		fields = append(fields, FieldError{Field: "payment_method", Message: "is required"})
	}
	if input.WindowDays < 0 || input.WindowDays > math.MaxInt32 {
		fields = append(fields, FieldError{Field: "window_days", Message: "must be between 0 and 2147483647"})
	}

	effectiveFrom, fieldErr := validateEffectiveFrom(input.EffectiveFrom)
	if fieldErr != nil {
		fields = append(fields, *fieldErr)
	} else if !effectiveFrom.Equal(todayGMT7()) {
		fields = append(fields, FieldError{Field: "effective_from", Message: "must be today because only one window can be active"})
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
		return domain.ExpectedWindow{}, &ValidationError{Fields: fields}
	}

	return s.store.CreateExpectedWindow(ctx, repository.CreateExpectedWindowParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		PaymentMethod:     paymentMethod,
		WindowDays:        input.WindowDays,
		EffectiveFrom:     effectiveFrom,
		EffectiveTo:       effectiveTo,
		Audit:             repositoryAudit(audit),
	})
}

func (s *Service) UpdateExpectedWindow(ctx context.Context, tenant repository.Tenant, audit AuditInfo, windowID uuid.UUID, input UpdateExpectedWindowInput) (domain.ExpectedWindow, error) {
	if hasExpectedWindowValueChanges(input) {
		return domain.ExpectedWindow{}, ErrImmutable
	}
	if input.Status == nil && input.EffectiveTo == nil {
		return domain.ExpectedWindow{}, &ValidationError{Fields: []FieldError{{Field: "body", Message: "status or effective_to is required"}}}
	}

	current, err := s.store.GetExpectedWindow(ctx, tenant, windowID)
	if err != nil {
		return domain.ExpectedWindow{}, err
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
		return domain.ExpectedWindow{}, &ValidationError{Fields: fields}
	}

	return s.store.UpdateExpectedWindowMetadata(ctx, repository.UpdateExpectedWindowMetadataParams{
		Tenant:      tenant,
		ID:          windowID,
		Status:      status,
		EffectiveTo: effectiveTo,
		Audit:       repositoryAudit(audit),
	})
}

func hasExpectedWindowValueChanges(input UpdateExpectedWindowInput) bool {
	return input.ProviderAccountID != nil ||
		input.PaymentMethod != nil ||
		input.WindowDays != nil ||
		input.EffectiveFrom != nil
}
