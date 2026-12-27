package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

const (
	apiKeyPrefix = "fsk_"
	apiKeyBytes  = 32
)

type AuditInfo struct {
	ActorType domain.AuditActorType
	ActorID   *uuid.UUID
	RequestID string
}

type CreateAPIKeyInput struct {
	Name string
	Role domain.RoleName
}

type APIKeyFieldError struct {
	Field   string
	Message string
}

type APIKeyValidationError struct {
	Fields []APIKeyFieldError
}

func (e *APIKeyValidationError) Error() string {
	return "auth: api key validation failed"
}

func (s *Service) CreateAPIKey(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateAPIKeyInput) (domain.APIKey, string, error) {
	name := strings.TrimSpace(input.Name)
	role := domain.RoleName(strings.ToLower(strings.TrimSpace(string(input.Role))))

	fields := make([]APIKeyFieldError, 0, 2)
	if name == "" {
		fields = append(fields, APIKeyFieldError{Field: "name", Message: "is required"})
	}
	if !domain.ValidAPIKeyRole(role) {
		fields = append(fields, APIKeyFieldError{Field: "role", Message: "must be analyst, supervisor, or admin"})
	}
	if len(fields) > 0 {
		return domain.APIKey{}, "", &APIKeyValidationError{Fields: fields}
	}

	token, err := newAPIKeyToken()
	if err != nil {
		return domain.APIKey{}, "", fmt.Errorf("generate api key: %w", err)
	}

	apiKey, err := s.store.CreateAPIKey(ctx, repository.CreateAPIKeyParams{
		Tenant:  tenant,
		Name:    name,
		KeyHash: hashToken(token),
		Role:    role,
		Audit:   repositoryAudit(audit),
	})
	if err != nil {
		return domain.APIKey{}, "", err
	}
	return apiKey, token, nil
}

func (s *Service) ListAPIKeys(ctx context.Context, tenant repository.Tenant) ([]domain.APIKey, error) {
	return s.store.ListAPIKeys(ctx, tenant)
}

func (s *Service) RevokeAPIKey(ctx context.Context, tenant repository.Tenant, audit AuditInfo, keyID uuid.UUID) (domain.APIKey, error) {
	return s.store.RevokeAPIKey(ctx, repository.RevokeAPIKeyParams{
		Tenant: tenant,
		ID:     keyID,
		Audit:  repositoryAudit(audit),
	})
}

func (s *Service) AuthenticateAPIKey(ctx context.Context, token string) (Principal, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Principal{}, ErrUnauthorized
	}

	apiKey, err := s.store.GetAPIKeyByHash(ctx, hashToken(token))
	if errors.Is(err, repository.ErrNotFound) {
		return Principal{}, ErrUnauthorized
	}
	if err != nil {
		return Principal{}, fmt.Errorf("get api key: %w", err)
	}
	if apiKey.Status != domain.APIKeyStatusActive {
		return Principal{}, ErrUnauthorized
	}

	organization, err := s.store.GetOrganizationByID(ctx, apiKey.OrganizationID)
	if errors.Is(err, repository.ErrNotFound) {
		return Principal{}, ErrUnauthorized
	}
	if err != nil {
		return Principal{}, fmt.Errorf("get organization: %w", err)
	}
	if organization.Status != domain.OrganizationStatusActive {
		return Principal{}, ErrUnauthorized
	}

	return Principal{
		Organization: organization,
		Roles:        []domain.Role{{Name: apiKey.Role}},
		APIKey:       &apiKey,
	}, nil
}

func newAPIKeyToken() (string, error) {
	buffer := make([]byte, apiKeyBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return apiKeyPrefix + base64.RawURLEncoding.EncodeToString(buffer), nil
}

func repositoryAudit(audit AuditInfo) repository.AuditInfo {
	return repository.AuditInfo{
		ActorType: audit.ActorType,
		ActorID:   audit.ActorID,
		RequestID: audit.RequestID,
	}
}
