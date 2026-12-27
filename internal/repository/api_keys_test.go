package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestAPIKeyLifecycleAndAudit(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "API Key Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, err := repository.NewTenant(org.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	key, err := repo.CreateAPIKey(ctx, repository.CreateAPIKeyParams{
		Tenant:  tenant,
		Name:    "ingestion",
		KeyHash: "hash-" + uuid.NewString(),
		Role:    domain.RoleSupervisor,
		Audit:   testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateAPIKey() error = %v", err)
	}
	if key.Status != domain.APIKeyStatusActive {
		t.Errorf("Status = %q, want active", key.Status)
	}
	if key.Role != domain.RoleSupervisor {
		t.Errorf("Role = %q, want supervisor", key.Role)
	}

	byHash, err := repo.GetAPIKeyByHash(ctx, key.KeyHash)
	if err != nil {
		t.Fatalf("GetAPIKeyByHash() error = %v", err)
	}
	if byHash.ID != key.ID {
		t.Errorf("GetAPIKeyByHash() id = %s, want %s", byHash.ID, key.ID)
	}

	keys, err := repo.ListAPIKeys(ctx, tenant)
	if err != nil {
		t.Fatalf("ListAPIKeys() error = %v", err)
	}
	if len(keys) != 1 {
		t.Fatalf("ListAPIKeys() len = %d, want 1", len(keys))
	}

	revoked, err := repo.RevokeAPIKey(ctx, repository.RevokeAPIKeyParams{
		Tenant: tenant,
		ID:     key.ID,
		Audit:  testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("RevokeAPIKey() error = %v", err)
	}
	if revoked.Status != domain.APIKeyStatusRevoked || revoked.RevokedAt == nil {
		t.Errorf("RevokeAPIKey() = %+v, want revoked with timestamp", revoked)
	}

	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "api_key", key.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity() error = %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("audit events = %d, want 2 (create + revoke)", len(events))
	}
	if events[0].Action != "api_key.create" || events[1].Action != "api_key.revoke" {
		t.Errorf("actions = %q, %q", events[0].Action, events[1].Action)
	}

	// Revoke kedua idempotent dan tidak menambah audit event.
	if _, err := repo.RevokeAPIKey(ctx, repository.RevokeAPIKeyParams{Tenant: tenant, ID: key.ID, Audit: testAuditInfo()}); err != nil {
		t.Fatalf("RevokeAPIKey(second) error = %v", err)
	}
	events, err = repo.ListAuditEventsByEntity(ctx, tenant, "api_key", key.ID)
	if err != nil {
		t.Fatalf("ListAuditEventsByEntity(second) error = %v", err)
	}
	if len(events) != 2 {
		t.Errorf("audit events after idempotent revoke = %d, want 2", len(events))
	}
}

func TestAPIKeyCrossOrganization(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	orgA, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Org A", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(A) error = %v", err)
	}
	orgB, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Org B", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(B) error = %v", err)
	}
	tenantA, _ := repository.NewTenant(orgA.ID)
	tenantB, _ := repository.NewTenant(orgB.ID)

	key, err := repo.CreateAPIKey(ctx, repository.CreateAPIKeyParams{
		Tenant:  tenantA,
		Name:    "org-a-key",
		KeyHash: "hash-" + uuid.NewString(),
		Role:    domain.RoleAnalyst,
		Audit:   testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateAPIKey() error = %v", err)
	}

	keys, err := repo.ListAPIKeys(ctx, tenantB)
	if err != nil {
		t.Fatalf("ListAPIKeys(B) error = %v", err)
	}
	if len(keys) != 0 {
		t.Errorf("ListAPIKeys(B) len = %d, want 0", len(keys))
	}

	if _, err := repo.RevokeAPIKey(ctx, repository.RevokeAPIKeyParams{Tenant: tenantB, ID: key.ID, Audit: testAuditInfo()}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("RevokeAPIKey(cross-org) error = %v, want ErrNotFound", err)
	}
}

func TestAuditEventsImmutable(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Audit Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	key, err := repo.CreateAPIKey(ctx, repository.CreateAPIKeyParams{
		Tenant:  tenant,
		Name:    "audit-key",
		KeyHash: "hash-" + uuid.NewString(),
		Role:    domain.RoleAdmin,
		Audit:   testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateAPIKey() error = %v", err)
	}

	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "api_key", key.ID)
	if err != nil || len(events) == 0 {
		t.Fatalf("ListAuditEventsByEntity() = %v, %v", events, err)
	}

	if _, err := testPool.Exec(ctx, `UPDATE audit_events SET action = 'tampered' WHERE id = $1`, events[0].ID); err == nil {
		t.Error("UPDATE audit_events succeeded, want error")
	}
	if _, err := testPool.Exec(ctx, `DELETE FROM audit_events WHERE id = $1`, events[0].ID); err == nil {
		t.Error("DELETE audit_events succeeded, want error")
	}
}

func TestListAuditEventsFilters(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Filter Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	key, err := repo.CreateAPIKey(ctx, repository.CreateAPIKeyParams{
		Tenant:  tenant,
		Name:    "filter-key",
		KeyHash: "hash-" + uuid.NewString(),
		Role:    domain.RoleAdmin,
		Audit:   testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateAPIKey() error = %v", err)
	}

	events, err := repo.ListAuditEvents(ctx, repository.ListAuditEventsParams{
		Tenant:     tenant,
		EntityType: "api_key",
		EntityID:   &key.ID,
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("ListAuditEvents() error = %v", err)
	}
	if len(events) != 1 || events[0].Action != "api_key.create" {
		t.Errorf("events = %+v, want one api_key.create", events)
	}

	events, err = repo.ListAuditEvents(ctx, repository.ListAuditEventsParams{
		Tenant:     tenant,
		EntityType: "organization",
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("ListAuditEvents(organization) error = %v", err)
	}
	if len(events) != 0 {
		t.Errorf("organization events = %d, want 0", len(events))
	}
}
