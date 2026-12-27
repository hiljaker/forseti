package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/password"
	"github.com/hiljaker/forsetti/internal/repository"
)

var (
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrUnauthorized       = errors.New("auth: unauthorized")
	ErrPendingApproval    = errors.New("auth: join request pending approval")
)

type Store interface {
	GetOrganizationBySlug(ctx context.Context, slug string) (domain.Organization, error)
	GetOrganizationByID(ctx context.Context, id uuid.UUID) (domain.Organization, error)
	GetUserByEmail(ctx context.Context, tenant repository.Tenant, email string) (domain.User, error)
	GetUserByID(ctx context.Context, tenant repository.Tenant, userID uuid.UUID) (domain.User, error)
	GetPendingJoinRequestByEmail(ctx context.Context, tenant repository.Tenant, email string) (domain.JoinRequest, error)
	CompleteUserOnboarding(ctx context.Context, tenant repository.Tenant, userID uuid.UUID, version int) (domain.User, error)
	ListRolesByUser(ctx context.Context, tenant repository.Tenant, userID uuid.UUID) ([]domain.Role, error)
	CreateSession(ctx context.Context, params repository.CreateSessionParams) (domain.Session, error)
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (domain.Session, error)
	RevokeSession(ctx context.Context, tokenHash string) error

	CreateAPIKey(ctx context.Context, params repository.CreateAPIKeyParams) (domain.APIKey, error)
	ListAPIKeys(ctx context.Context, tenant repository.Tenant) ([]domain.APIKey, error)
	GetAPIKeyByHash(ctx context.Context, keyHash string) (domain.APIKey, error)
	RevokeAPIKey(ctx context.Context, params repository.RevokeAPIKeyParams) (domain.APIKey, error)
}

type Service struct {
	store      Store
	sessionTTL time.Duration
}

func NewService(store Store, sessionTTL time.Duration) *Service {
	return &Service{store: store, sessionTTL: sessionTTL}
}

type LoginInput struct {
	OrganizationSlug string
	Email            string
	Password         string
}

type LoginResult struct {
	User         domain.User
	Organization domain.Organization
	Roles        []domain.Role
	Token        string
	ExpiresAt    time.Time
}

type Principal struct {
	User         domain.User
	Organization domain.Organization
	Roles        []domain.Role
	APIKey       *domain.APIKey
}

// Actor mengembalikan identitas audit untuk principal. Session memakai user,
// API key memakai system actor dengan id key.
func (p Principal) Actor() (domain.AuditActorType, *uuid.UUID) {
	if p.APIKey != nil {
		keyID := p.APIKey.ID
		return domain.AuditActorSystem, &keyID
	}
	if p.User.ID != uuid.Nil {
		userID := p.User.ID
		return domain.AuditActorUser, &userID
	}
	return domain.AuditActorSystem, nil
}

func (s *Service) Login(ctx context.Context, input LoginInput) (LoginResult, error) {
	slug := strings.TrimSpace(input.OrganizationSlug)
	email := strings.TrimSpace(input.Email)
	if slug == "" || email == "" || input.Password == "" {
		return LoginResult{}, ErrInvalidCredentials
	}

	organization, err := s.store.GetOrganizationBySlug(ctx, slug)
	if errors.Is(err, repository.ErrNotFound) {
		return LoginResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("get organization: %w", err)
	}
	if organization.Status != domain.OrganizationStatusActive {
		return LoginResult{}, ErrInvalidCredentials
	}

	tenant, err := repository.NewTenant(organization.ID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("create tenant: %w", err)
	}

	user, err := s.store.GetUserByEmail(ctx, tenant, email)
	if errors.Is(err, repository.ErrNotFound) {
		pending, pendingErr := s.store.GetPendingJoinRequestByEmail(ctx, tenant, email)
		switch {
		case pendingErr == nil && password.Verify(pending.PasswordHash, input.Password):
			return LoginResult{}, ErrPendingApproval
		case pendingErr == nil || errors.Is(pendingErr, repository.ErrNotFound):
			return LoginResult{}, ErrInvalidCredentials
		default:
			return LoginResult{}, fmt.Errorf("get pending join request: %w", pendingErr)
		}
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("get user: %w", err)
	}
	if user.Status != domain.UserStatusActive || !password.Verify(user.PasswordHash, input.Password) {
		return LoginResult{}, ErrInvalidCredentials
	}

	roles, err := s.store.ListRolesByUser(ctx, tenant, user.ID)
	if err != nil {
		return LoginResult{}, fmt.Errorf("list roles: %w", err)
	}

	token, err := newToken()
	if err != nil {
		return LoginResult{}, fmt.Errorf("generate session token: %w", err)
	}
	expiresAt := time.Now().UTC().Add(s.sessionTTL)

	if _, err := s.store.CreateSession(ctx, repository.CreateSessionParams{
		Tenant:    tenant,
		UserID:    user.ID,
		TokenHash: hashToken(token),
		ExpiresAt: expiresAt,
	}); err != nil {
		return LoginResult{}, fmt.Errorf("create session: %w", err)
	}

	return LoginResult{
		User:         user,
		Organization: organization,
		Roles:        roles,
		Token:        token,
		ExpiresAt:    expiresAt,
	}, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if token == "" {
		return Principal{}, ErrUnauthorized
	}

	session, err := s.store.GetSessionByTokenHash(ctx, hashToken(token))
	if errors.Is(err, repository.ErrNotFound) {
		return Principal{}, ErrUnauthorized
	}
	if err != nil {
		return Principal{}, fmt.Errorf("get session: %w", err)
	}

	organization, err := s.store.GetOrganizationByID(ctx, session.OrganizationID)
	if errors.Is(err, repository.ErrNotFound) {
		return Principal{}, ErrUnauthorized
	}
	if err != nil {
		return Principal{}, fmt.Errorf("get organization: %w", err)
	}
	if organization.Status != domain.OrganizationStatusActive {
		return Principal{}, ErrUnauthorized
	}

	tenant, err := repository.NewTenant(session.OrganizationID)
	if err != nil {
		return Principal{}, fmt.Errorf("create tenant: %w", err)
	}

	user, err := s.store.GetUserByID(ctx, tenant, session.UserID)
	if errors.Is(err, repository.ErrNotFound) {
		return Principal{}, ErrUnauthorized
	}
	if err != nil {
		return Principal{}, fmt.Errorf("get user: %w", err)
	}
	if user.Status != domain.UserStatusActive {
		return Principal{}, ErrUnauthorized
	}

	roles, err := s.store.ListRolesByUser(ctx, tenant, user.ID)
	if err != nil {
		return Principal{}, fmt.Errorf("list roles: %w", err)
	}

	return Principal{
		User:         user,
		Organization: organization,
		Roles:        roles,
	}, nil
}

func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	if err := s.store.RevokeSession(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (s *Service) CompleteOnboarding(ctx context.Context, tenant repository.Tenant, userID uuid.UUID) (domain.User, error) {
	user, err := s.store.CompleteUserOnboarding(ctx, tenant, userID, domain.CurrentOnboardingVersion)
	if err != nil {
		return domain.User{}, fmt.Errorf("complete onboarding: %w", err)
	}
	return user, nil
}
