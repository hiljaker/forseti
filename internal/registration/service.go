// Package registration menangani pendaftaran mandiri: membuat workspace baru
// dengan owner Admin atau mengajukan permintaan bergabung ke organisasi yang
// sudah ada.
package registration

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/password"
	"github.com/hiljaker/forsetti/internal/repository"
)

const (
	maxOrganizationNameLength = 120
	maxNameLength             = 200
	maxEmailLength            = 254
	maxSlugLength             = 64
	minPasswordLength         = 8
	maxPasswordBytes          = 72
	defaultJoinRequestLimit   = 50
)

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)
	emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "registration: validation failed"
}

type AuditInfo struct {
	ActorType domain.AuditActorType
	ActorID   *uuid.UUID
	RequestID string
}

type Store interface {
	GetOrganizationBySlug(ctx context.Context, slug string) (domain.Organization, error)
	GetUserByEmail(ctx context.Context, tenant repository.Tenant, email string) (domain.User, error)
	CreateOrganizationWithOwner(ctx context.Context, params repository.CreateOrganizationWithOwnerParams, audit repository.AuditInfo) (domain.Organization, domain.User, error)
	CreateJoinRequest(ctx context.Context, params repository.CreateJoinRequestParams) (domain.JoinRequest, error)
	ListPendingJoinRequests(ctx context.Context, tenant repository.Tenant, limit int) ([]domain.JoinRequest, error)
	ApproveJoinRequest(ctx context.Context, params repository.ApproveJoinRequestParams) (repository.ApproveJoinRequestResult, error)
	RejectJoinRequest(ctx context.Context, params repository.RejectJoinRequestParams) (domain.JoinRequest, error)
}

type DemoSeeder func(ctx context.Context, organization domain.Organization, requestID string) error

type Service struct {
	store    Store
	seedDemo DemoSeeder
	hashFunc func(string) (string, error)
}

func NewService(store Store, seedDemo DemoSeeder) *Service {
	return &Service{
		store:    store,
		seedDemo: seedDemo,
		hashFunc: password.Hash,
	}
}

type RegisterWorkspaceInput struct {
	OrganizationName string
	OrganizationSlug string
	Name             string
	Email            string
	Password         string
	SeedDemoData     bool
}

type WorkspaceResult struct {
	Organization domain.Organization
	User         domain.User
	DemoSeeded   bool
	DemoSeedErr  error
}

func (s *Service) RegisterWorkspace(ctx context.Context, input RegisterWorkspaceInput, audit AuditInfo) (WorkspaceResult, error) {
	organizationName := strings.TrimSpace(input.OrganizationName)
	organizationSlug := strings.ToLower(strings.TrimSpace(input.OrganizationSlug))
	name := strings.TrimSpace(input.Name)
	email := strings.TrimSpace(input.Email)

	fields := make([]FieldError, 0, 5)
	if organizationName == "" {
		fields = append(fields, FieldError{Field: "organization_name", Message: "is required"})
	} else if len([]rune(organizationName)) > maxOrganizationNameLength {
		fields = append(fields, FieldError{Field: "organization_name", Message: fmt.Sprintf("must be at most %d characters", maxOrganizationNameLength)})
	}
	if !slugPattern.MatchString(organizationSlug) || len(organizationSlug) > maxSlugLength {
		fields = append(fields, FieldError{Field: "organization_slug", Message: "must contain only lowercase letters, digits, and hyphens"})
	}
	fields = append(fields, validateProfileFields(name, email, input.Password)...)
	if len(fields) > 0 {
		return WorkspaceResult{}, &ValidationError{Fields: fields}
	}

	passwordHash, err := s.hashFunc(input.Password)
	if err != nil {
		return WorkspaceResult{}, fmt.Errorf("hash password: %w", err)
	}

	organization, user, err := s.store.CreateOrganizationWithOwner(ctx, repository.CreateOrganizationWithOwnerParams{
		OrganizationName:  organizationName,
		OrganizationSlug:  organizationSlug,
		OwnerEmail:        email,
		OwnerName:         name,
		OwnerPasswordHash: passwordHash,
	}, repositoryAudit(audit))
	if err != nil {
		return WorkspaceResult{}, err
	}

	result := WorkspaceResult{Organization: organization, User: user}
	if input.SeedDemoData && s.seedDemo != nil {
		if err := s.seedDemo(ctx, organization, audit.RequestID); err != nil {
			result.DemoSeedErr = err
		} else {
			result.DemoSeeded = true
		}
	}
	return result, nil
}

type JoinInput struct {
	OrganizationSlug string
	Name             string
	Email            string
	Password         string
}

func (s *Service) RequestJoin(ctx context.Context, input JoinInput, audit AuditInfo) (domain.JoinRequest, error) {
	organizationSlug := strings.ToLower(strings.TrimSpace(input.OrganizationSlug))
	name := strings.TrimSpace(input.Name)
	email := strings.TrimSpace(input.Email)

	fields := make([]FieldError, 0, 4)
	if organizationSlug == "" || len(organizationSlug) > maxSlugLength {
		fields = append(fields, FieldError{Field: "organization_slug", Message: "is required"})
	}
	fields = append(fields, validateProfileFields(name, email, input.Password)...)
	if len(fields) > 0 {
		return domain.JoinRequest{}, &ValidationError{Fields: fields}
	}

	organization, err := s.store.GetOrganizationBySlug(ctx, organizationSlug)
	if errors.Is(err, repository.ErrNotFound) {
		return domain.JoinRequest{}, repository.ErrNotFound
	}
	if err != nil {
		return domain.JoinRequest{}, fmt.Errorf("get organization: %w", err)
	}
	if organization.Status != domain.OrganizationStatusActive {
		return domain.JoinRequest{}, repository.ErrNotFound
	}

	tenant, err := repository.NewTenant(organization.ID)
	if err != nil {
		return domain.JoinRequest{}, fmt.Errorf("create tenant: %w", err)
	}

	if _, err := s.store.GetUserByEmail(ctx, tenant, email); err == nil {
		return domain.JoinRequest{}, fmt.Errorf("%w: email is already a member", repository.ErrConflict)
	} else if !errors.Is(err, repository.ErrNotFound) {
		return domain.JoinRequest{}, fmt.Errorf("get user by email: %w", err)
	}

	passwordHash, err := s.hashFunc(input.Password)
	if err != nil {
		return domain.JoinRequest{}, fmt.Errorf("hash password: %w", err)
	}

	request, err := s.store.CreateJoinRequest(ctx, repository.CreateJoinRequestParams{
		Tenant:       tenant,
		Email:        email,
		Name:         name,
		PasswordHash: passwordHash,
		Audit:        repositoryAudit(audit),
	})
	if err != nil {
		return domain.JoinRequest{}, err
	}
	return request, nil
}

func (s *Service) ListPendingJoinRequests(ctx context.Context, tenant repository.Tenant) ([]domain.JoinRequest, error) {
	requests, err := s.store.ListPendingJoinRequests(ctx, tenant, defaultJoinRequestLimit)
	if err != nil {
		return nil, err
	}
	return requests, nil
}

func (s *Service) ApproveJoinRequest(ctx context.Context, tenant repository.Tenant, audit AuditInfo, requestID uuid.UUID, role domain.RoleName) (repository.ApproveJoinRequestResult, error) {
	if !validRole(role) {
		return repository.ApproveJoinRequestResult{}, &ValidationError{Fields: []FieldError{{
			Field:   "role",
			Message: "must be one of analyst, supervisor, admin",
		}}}
	}

	result, err := s.store.ApproveJoinRequest(ctx, repository.ApproveJoinRequestParams{
		Tenant:    tenant,
		RequestID: requestID,
		Role:      role,
		Audit:     repositoryAudit(audit),
	})
	if err != nil {
		return repository.ApproveJoinRequestResult{}, err
	}
	return result, nil
}

func (s *Service) RejectJoinRequest(ctx context.Context, tenant repository.Tenant, audit AuditInfo, requestID uuid.UUID) (domain.JoinRequest, error) {
	request, err := s.store.RejectJoinRequest(ctx, repository.RejectJoinRequestParams{
		Tenant:    tenant,
		RequestID: requestID,
		Audit:     repositoryAudit(audit),
	})
	if err != nil {
		return domain.JoinRequest{}, err
	}
	return request, nil
}

func validateProfileFields(name, email, plainPassword string) []FieldError {
	fields := make([]FieldError, 0, 3)
	if name == "" {
		fields = append(fields, FieldError{Field: "name", Message: "is required"})
	} else if len([]rune(name)) > maxNameLength {
		fields = append(fields, FieldError{Field: "name", Message: fmt.Sprintf("must be at most %d characters", maxNameLength)})
	}
	if email == "" {
		fields = append(fields, FieldError{Field: "email", Message: "is required"})
	} else if len(email) > maxEmailLength || !emailPattern.MatchString(email) {
		fields = append(fields, FieldError{Field: "email", Message: "must be a valid email address"})
	}
	if len(plainPassword) < minPasswordLength {
		fields = append(fields, FieldError{Field: "password", Message: fmt.Sprintf("must be at least %d characters", minPasswordLength)})
	} else if len(plainPassword) > maxPasswordBytes {
		fields = append(fields, FieldError{Field: "password", Message: fmt.Sprintf("must be at most %d bytes", maxPasswordBytes)})
	}
	return fields
}

func validRole(role domain.RoleName) bool {
	switch role {
	case domain.RoleAnalyst, domain.RoleSupervisor, domain.RoleAdmin:
		return true
	default:
		return false
	}
}

func repositoryAudit(audit AuditInfo) repository.AuditInfo {
	return repository.AuditInfo{
		ActorType: audit.ActorType,
		ActorID:   audit.ActorID,
		RequestID: audit.RequestID,
	}
}
