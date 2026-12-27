package organization

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

type Store interface {
	GetOrganizationByID(ctx context.Context, id uuid.UUID) (domain.Organization, error)
	ListOrganizationsByUser(ctx context.Context, userID uuid.UUID) ([]domain.Organization, error)
	CreateOrganizationWithAudit(ctx context.Context, tenant repository.Tenant, params repository.CreateOrganizationParams, audit repository.AuditInfo) (domain.Organization, error)
	UpdateOrganization(ctx context.Context, tenant repository.Tenant, params repository.UpdateOrganizationParams, audit repository.AuditInfo) (domain.Organization, error)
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
	return "organization: validation failed"
}

type CreateInput struct {
	Name string
	Slug string
}

type UpdateInput struct {
	Name *string
	Slug *string
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Get(ctx context.Context, tenant repository.Tenant) (domain.Organization, error) {
	return s.store.GetOrganizationByID(ctx, tenant.OrganizationID())
}

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID) ([]domain.Organization, error) {
	return s.store.ListOrganizationsByUser(ctx, userID)
}

func (s *Service) Create(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateInput) (domain.Organization, error) {
	name := strings.TrimSpace(input.Name)
	slug := strings.ToLower(strings.TrimSpace(input.Slug))

	fields := make([]FieldError, 0, 2)
	if name == "" {
		fields = append(fields, FieldError{Field: "name", Message: "is required"})
	}
	if !slugPattern.MatchString(slug) {
		fields = append(fields, FieldError{Field: "slug", Message: "must contain only lowercase letters, digits, and hyphens"})
	}
	if len(fields) > 0 {
		return domain.Organization{}, &ValidationError{Fields: fields}
	}

	return s.store.CreateOrganizationWithAudit(ctx, tenant, repository.CreateOrganizationParams{
		Name: name,
		Slug: slug,
	}, repositoryAudit(audit))
}

func (s *Service) Update(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input UpdateInput) (domain.Organization, error) {
	current, err := s.store.GetOrganizationByID(ctx, tenant.OrganizationID())
	if err != nil {
		return domain.Organization{}, err
	}

	name := current.Name
	slug := current.Slug
	changed := false

	fields := make([]FieldError, 0, 2)
	if input.Name != nil {
		changed = true
		name = strings.TrimSpace(*input.Name)
		if name == "" {
			fields = append(fields, FieldError{Field: "name", Message: "is required"})
		}
	}
	if input.Slug != nil {
		changed = true
		slug = strings.ToLower(strings.TrimSpace(*input.Slug))
		if !slugPattern.MatchString(slug) {
			fields = append(fields, FieldError{Field: "slug", Message: "must contain only lowercase letters, digits, and hyphens"})
		}
	}
	if !changed {
		fields = append(fields, FieldError{Field: "body", Message: "at least one field is required"})
	}
	if len(fields) > 0 {
		return domain.Organization{}, &ValidationError{Fields: fields}
	}

	return s.store.UpdateOrganization(ctx, tenant, repository.UpdateOrganizationParams{
		ID:   current.ID,
		Name: name,
		Slug: slug,
	}, repositoryAudit(audit))
}

func repositoryAudit(audit AuditInfo) repository.AuditInfo {
	return repository.AuditInfo{
		ActorType: audit.ActorType,
		ActorID:   audit.ActorID,
		RequestID: audit.RequestID,
	}
}
