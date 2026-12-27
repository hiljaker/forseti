// Package configuration menangani konfigurasi finansial versioned: fee
// schedule dan reserve policy. Perubahan nilai selalu membuat versi baru;
// PATCH hanya untuk metadata retire.
package configuration

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var (
	ErrImmutable = errors.New("configuration: immutable field")
)

const dateLayout = "2006-01-02"

type Store interface {
	CreateFeeSchedule(ctx context.Context, params repository.CreateFeeScheduleParams) (domain.FeeSchedule, error)
	GetFeeSchedule(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.FeeSchedule, error)
	ListFeeSchedulesByProvider(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) ([]domain.FeeSchedule, error)
	UpdateFeeScheduleMetadata(ctx context.Context, params repository.UpdateFeeScheduleMetadataParams) (domain.FeeSchedule, error)

	CreateReservePolicy(ctx context.Context, params repository.CreateReservePolicyParams) (domain.ReservePolicy, error)
	GetReservePolicy(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ReservePolicy, error)
	ListReservePoliciesByProvider(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) ([]domain.ReservePolicy, error)
	UpdateReservePolicyStatus(ctx context.Context, params repository.UpdateReservePolicyStatusParams) (domain.ReservePolicy, error)

	CreateExpectedWindow(ctx context.Context, params repository.CreateExpectedWindowParams) (domain.ExpectedWindow, error)
	GetExpectedWindow(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.ExpectedWindow, error)
	ListExpectedWindows(ctx context.Context, params repository.ListExpectedWindowsParams) ([]domain.ExpectedWindow, error)
	UpdateExpectedWindowMetadata(ctx context.Context, params repository.UpdateExpectedWindowMetadataParams) (domain.ExpectedWindow, error)

	CreateMatchingRule(ctx context.Context, params repository.CreateMatchingRuleParams) (domain.MatchingRule, error)
	GetMatchingRule(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.MatchingRule, error)
	ListMatchingRules(ctx context.Context, params repository.ListMatchingRulesParams) ([]domain.MatchingRule, error)
	UpdateMatchingRuleStatus(ctx context.Context, params repository.UpdateMatchingRuleStatusParams) (domain.MatchingRule, error)
}

type AuditInfo struct {
	ActorType domain.AuditActorType
	ActorID   *uuid.UUID
	RequestID string
}

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "configuration: validation failed"
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func repositoryAudit(audit AuditInfo) repository.AuditInfo {
	return repository.AuditInfo{
		ActorType: audit.ActorType,
		ActorID:   audit.ActorID,
		RequestID: audit.RequestID,
	}
}

func parseDate(raw string) (time.Time, error) {
	return time.Parse(dateLayout, strings.TrimSpace(raw))
}

func todayGMT7() time.Time {
	now := time.Now().UTC().Add(7 * time.Hour)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func validateEffectiveFrom(raw string) (time.Time, *FieldError) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return time.Time{}, &FieldError{Field: "effective_from", Message: "is required"}
	}
	parsed, err := parseDate(value)
	if err != nil {
		return time.Time{}, &FieldError{Field: "effective_from", Message: "must use YYYY-MM-DD"}
	}
	if parsed.Before(todayGMT7()) {
		return time.Time{}, &FieldError{Field: "effective_from", Message: "must not be in the past"}
	}
	return parsed, nil
}

func validateEffectiveTo(raw string, effectiveFrom time.Time) (*time.Time, *FieldError) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, nil
	}
	parsed, err := parseDate(value)
	if err != nil {
		return nil, &FieldError{Field: "effective_to", Message: "must use YYYY-MM-DD"}
	}
	if parsed.Before(effectiveFrom) {
		return nil, &FieldError{Field: "effective_to", Message: "must not be before effective_from"}
	}
	return &parsed, nil
}
