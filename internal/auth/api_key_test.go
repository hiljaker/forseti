package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func (s *fakeStore) CreateAPIKey(_ context.Context, params repository.CreateAPIKeyParams) (domain.APIKey, error) {
	key := domain.APIKey{
		ID:             uuid.New(),
		OrganizationID: params.Tenant.OrganizationID(),
		Name:           params.Name,
		KeyHash:        params.KeyHash,
		Role:           params.Role,
		Status:         domain.APIKeyStatusActive,
		CreatedAt:      time.Now().UTC(),
	}
	s.apiKeys[key.ID] = key
	return key, nil
}

func (s *fakeStore) ListAPIKeys(_ context.Context, tenant repository.Tenant) ([]domain.APIKey, error) {
	keys := make([]domain.APIKey, 0)
	for _, key := range s.apiKeys {
		if key.OrganizationID == tenant.OrganizationID() {
			keys = append(keys, key)
		}
	}
	return keys, nil
}

func (s *fakeStore) GetAPIKeyByHash(_ context.Context, keyHash string) (domain.APIKey, error) {
	for _, key := range s.apiKeys {
		if key.KeyHash == keyHash {
			return key, nil
		}
	}
	return domain.APIKey{}, repository.ErrNotFound
}

func (s *fakeStore) RevokeAPIKey(_ context.Context, params repository.RevokeAPIKeyParams) (domain.APIKey, error) {
	key, ok := s.apiKeys[params.ID]
	if !ok || key.OrganizationID != params.Tenant.OrganizationID() {
		return domain.APIKey{}, repository.ErrNotFound
	}
	if key.Status != domain.APIKeyStatusRevoked {
		now := time.Now().UTC()
		key.Status = domain.APIKeyStatusRevoked
		key.RevokedAt = &now
		s.apiKeys[key.ID] = key
	}
	return key, nil
}

func TestCreateAPIKey(t *testing.T) {
	store := newFakeStore(t)
	service := NewService(store, time.Hour)
	organization := store.organizationsBySlug["nus"]
	tenant, err := repository.NewTenant(organization.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	key, token, err := service.CreateAPIKey(context.Background(), tenant, AuditInfo{}, CreateAPIKeyInput{
		Name: "  ingestion  ",
		Role: domain.RoleSupervisor,
	})
	if err != nil {
		t.Fatalf("CreateAPIKey() error = %v", err)
	}
	if key.Name != "ingestion" {
		t.Errorf("Name = %q, want ingestion", key.Name)
	}
	if key.Role != domain.RoleSupervisor {
		t.Errorf("Role = %q, want supervisor", key.Role)
	}
	if !strings.HasPrefix(token, apiKeyPrefix) {
		t.Errorf("token = %q, want prefix %q", token, apiKeyPrefix)
	}
	if key.KeyHash != hashToken(token) {
		t.Error("stored key hash does not match token")
	}
	if key.KeyHash == token {
		t.Error("token stored in plaintext")
	}
}

func TestCreateAPIKeyValidation(t *testing.T) {
	store := newFakeStore(t)
	service := NewService(store, time.Hour)
	tenant, err := repository.NewTenant(store.organizationsBySlug["nus"].ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	_, _, err = service.CreateAPIKey(context.Background(), tenant, AuditInfo{}, CreateAPIKeyInput{Name: " ", Role: "owner"})
	var validation *APIKeyValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want APIKeyValidationError", err)
	}
	if len(validation.Fields) != 2 {
		t.Errorf("field errors = %d, want 2", len(validation.Fields))
	}
}

func TestAuthenticateAPIKey(t *testing.T) {
	store := newFakeStore(t)
	service := NewService(store, time.Hour)
	organization := store.organizationsBySlug["nus"]
	tenant, err := repository.NewTenant(organization.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	key, token, err := service.CreateAPIKey(context.Background(), tenant, AuditInfo{}, CreateAPIKeyInput{
		Name: "worker",
		Role: domain.RoleAnalyst,
	})
	if err != nil {
		t.Fatalf("CreateAPIKey() error = %v", err)
	}

	principal, err := service.AuthenticateAPIKey(context.Background(), token)
	if err != nil {
		t.Fatalf("AuthenticateAPIKey() error = %v", err)
	}
	if principal.APIKey == nil || principal.APIKey.ID != key.ID {
		t.Errorf("APIKey = %+v, want id %s", principal.APIKey, key.ID)
	}
	if principal.Organization.ID != organization.ID {
		t.Errorf("Organization = %s, want %s", principal.Organization.ID, organization.ID)
	}
	if len(principal.Roles) != 1 || principal.Roles[0].Name != domain.RoleAnalyst {
		t.Errorf("Roles = %+v, want analyst", principal.Roles)
	}
	actorType, actorID := principal.Actor()
	if actorType != domain.AuditActorSystem || actorID == nil || *actorID != key.ID {
		t.Errorf("Actor() = %q, %v, want system, %s", actorType, actorID, key.ID)
	}

	if _, err := service.AuthenticateAPIKey(context.Background(), "unknown"); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("unknown key error = %v, want ErrUnauthorized", err)
	}

	if _, err := service.RevokeAPIKey(context.Background(), tenant, AuditInfo{}, key.ID); err != nil {
		t.Fatalf("RevokeAPIKey() error = %v", err)
	}
	if _, err := service.AuthenticateAPIKey(context.Background(), token); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("revoked key error = %v, want ErrUnauthorized", err)
	}
}
