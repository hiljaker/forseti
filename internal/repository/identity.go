package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type CreateOrganizationParams struct {
	Name string
	Slug string
}

func (r *Repository) CreateOrganization(ctx context.Context, params CreateOrganizationParams) (domain.Organization, error) {
	id, err := newID()
	if err != nil {
		return domain.Organization{}, err
	}

	row, err := r.queries.CreateOrganization(ctx, sqlcgen.CreateOrganizationParams{
		ID:     id,
		Name:   params.Name,
		Slug:   params.Slug,
		Status: string(domain.OrganizationStatusActive),
	})
	if err != nil {
		return domain.Organization{}, mapError(err)
	}

	return organizationFromRow(row), nil
}

func (r *Repository) GetOrganizationByID(ctx context.Context, id uuid.UUID) (domain.Organization, error) {
	row, err := r.queries.GetOrganizationByID(ctx, id)
	if err != nil {
		return domain.Organization{}, mapError(err)
	}
	return organizationFromRow(row), nil
}

func (r *Repository) GetOrganizationBySlug(ctx context.Context, slug string) (domain.Organization, error) {
	row, err := r.queries.GetOrganizationBySlug(ctx, slug)
	if err != nil {
		return domain.Organization{}, mapError(err)
	}
	return organizationFromRow(row), nil
}

func (r *Repository) ListOrganizationsByUser(ctx context.Context, userID uuid.UUID) ([]domain.Organization, error) {
	rows, err := r.queries.ListOrganizationsByUser(ctx, userID)
	if err != nil {
		return nil, mapError(err)
	}

	organizations := make([]domain.Organization, 0, len(rows))
	for _, row := range rows {
		organizations = append(organizations, organizationFromRow(row))
	}
	return organizations, nil
}

func (r *Repository) CreateOrganizationWithAudit(ctx context.Context, tenant Tenant, params CreateOrganizationParams, audit AuditInfo) (domain.Organization, error) {
	id, err := newID()
	if err != nil {
		return domain.Organization{}, err
	}

	var organization domain.Organization
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CreateOrganization(ctx, sqlcgen.CreateOrganizationParams{
			ID:     id,
			Name:   params.Name,
			Slug:   params.Slug,
			Status: string(domain.OrganizationStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		organization = organizationFromRow(row)

		after, err := json.Marshal(organizationAuditPayload(organization))
		if err != nil {
			return fmt.Errorf("marshal organization audit: %w", err)
		}
		// The created organization is a separate tenant. Keeping its creation
		// audit under the creator tenant would expose the new organization's
		// metadata to every audit reader in the creator tenant.
		createdTenant, err := NewTenant(organization.ID)
		if err != nil {
			return fmt.Errorf("create organization tenant: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     createdTenant,
			Audit:      audit,
			Action:     auditActionOrganizationCreate,
			EntityType: auditEntityOrganization,
			EntityID:   organization.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.Organization{}, err
	}
	return organization, nil
}

type UpdateOrganizationParams struct {
	ID   uuid.UUID
	Name string
	Slug string
}

func (r *Repository) UpdateOrganization(ctx context.Context, tenant Tenant, params UpdateOrganizationParams, audit AuditInfo) (domain.Organization, error) {
	if params.ID != tenant.OrganizationID() {
		return domain.Organization{}, ErrNotFound
	}

	var organization domain.Organization
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		oldRow, err := queries.GetOrganizationByID(ctx, params.ID)
		if err != nil {
			return mapError(err)
		}
		before, err := json.Marshal(organizationAuditPayload(organizationFromRow(oldRow)))
		if err != nil {
			return fmt.Errorf("marshal organization audit before: %w", err)
		}

		row, err := queries.UpdateOrganization(ctx, sqlcgen.UpdateOrganizationParams{
			ID:   params.ID,
			Name: params.Name,
			Slug: params.Slug,
		})
		if err != nil {
			return mapError(err)
		}
		organization = organizationFromRow(row)

		after, err := json.Marshal(organizationAuditPayload(organization))
		if err != nil {
			return fmt.Errorf("marshal organization audit after: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     tenant,
			Audit:      audit,
			Action:     auditActionOrganizationUpdate,
			EntityType: auditEntityOrganization,
			EntityID:   organization.ID,
			Before:     before,
			After:      after,
		})
	})
	if err != nil {
		return domain.Organization{}, err
	}
	return organization, nil
}

type CreateOrganizationWithOwnerParams struct {
	OrganizationName  string
	OrganizationSlug  string
	OwnerEmail        string
	OwnerName         string
	OwnerPasswordHash string
}

// CreateOrganizationWithOwner membuat organisasi, user Admin pertama, role
// admin, dan audit event dalam satu transaksi. Tidak ada data lain yang
// dibuat; seeding dataset demo dilakukan terpisah setelah commit.
func (r *Repository) CreateOrganizationWithOwner(ctx context.Context, params CreateOrganizationWithOwnerParams, audit AuditInfo) (domain.Organization, domain.User, error) {
	organizationID, err := newID()
	if err != nil {
		return domain.Organization{}, domain.User{}, err
	}
	userID, err := newID()
	if err != nil {
		return domain.Organization{}, domain.User{}, err
	}

	var organization domain.Organization
	var user domain.User
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		orgRow, err := queries.CreateOrganization(ctx, sqlcgen.CreateOrganizationParams{
			ID:     organizationID,
			Name:   params.OrganizationName,
			Slug:   params.OrganizationSlug,
			Status: string(domain.OrganizationStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		organization = organizationFromRow(orgRow)

		userRow, err := queries.CreateUser(ctx, sqlcgen.CreateUserParams{
			ID:             userID,
			OrganizationID: organization.ID,
			Email:          params.OwnerEmail,
			PasswordHash:   params.OwnerPasswordHash,
			Name:           params.OwnerName,
			Status:         string(domain.UserStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		user = userFromRow(userRow)

		role, err := queries.GetRoleByName(ctx, string(domain.RoleAdmin))
		if err != nil {
			return mapError(err)
		}
		if err := queries.AssignUserRole(ctx, sqlcgen.AssignUserRoleParams{
			UserID: user.ID,
			RoleID: role.ID,
		}); err != nil {
			return mapError(err)
		}

		createdTenant, err := NewTenant(organization.ID)
		if err != nil {
			return fmt.Errorf("create organization tenant: %w", err)
		}
		organizationAfter, err := json.Marshal(organizationAuditPayload(organization))
		if err != nil {
			return fmt.Errorf("marshal organization audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     createdTenant,
			Audit:      audit,
			Action:     auditActionOrganizationCreate,
			EntityType: auditEntityOrganization,
			EntityID:   organization.ID,
			After:      organizationAfter,
		}); err != nil {
			return err
		}

		userAfter, err := json.Marshal(userAuditPayload(user))
		if err != nil {
			return fmt.Errorf("marshal user audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     createdTenant,
			Audit:      audit,
			Action:     auditActionUserCreate,
			EntityType: auditEntityUser,
			EntityID:   user.ID,
			After:      userAfter,
		})
	})
	if err != nil {
		return domain.Organization{}, domain.User{}, err
	}
	return organization, user, nil
}

type CreateUserParams struct {
	Tenant       Tenant
	Email        string
	PasswordHash string
	Name         string
}

func (r *Repository) CreateUser(ctx context.Context, params CreateUserParams) (domain.User, error) {
	id, err := newID()
	if err != nil {
		return domain.User{}, err
	}

	row, err := r.queries.CreateUser(ctx, sqlcgen.CreateUserParams{
		ID:             id,
		OrganizationID: params.Tenant.OrganizationID(),
		Email:          params.Email,
		PasswordHash:   params.PasswordHash,
		Name:           params.Name,
		Status:         string(domain.UserStatusActive),
	})
	if err != nil {
		return domain.User{}, mapError(err)
	}

	return userFromRow(row), nil
}

func (r *Repository) GetUserByID(ctx context.Context, tenant Tenant, userID uuid.UUID) (domain.User, error) {
	row, err := r.queries.GetUserByID(ctx, sqlcgen.GetUserByIDParams{
		ID:             userID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.User{}, mapError(err)
	}
	return userFromRow(row), nil
}

func (r *Repository) GetUserByEmail(ctx context.Context, tenant Tenant, email string) (domain.User, error) {
	row, err := r.queries.GetUserByEmail(ctx, sqlcgen.GetUserByEmailParams{
		OrganizationID: tenant.OrganizationID(),
		Email:          email,
	})
	if err != nil {
		return domain.User{}, mapError(err)
	}
	return userFromRow(row), nil
}

func (r *Repository) AssignRole(ctx context.Context, tenant Tenant, userID uuid.UUID, roleName domain.RoleName) error {
	// Pastikan user benar-benar milik tenant sebelum role global di-assign.
	if _, err := r.GetUserByID(ctx, tenant, userID); err != nil {
		return err
	}

	role, err := r.queries.GetRoleByName(ctx, string(roleName))
	if err != nil {
		return mapError(err)
	}

	if err := r.queries.AssignUserRole(ctx, sqlcgen.AssignUserRoleParams{
		UserID: userID,
		RoleID: role.ID,
	}); err != nil {
		return mapError(err)
	}

	return nil
}

func (r *Repository) CompleteUserOnboarding(ctx context.Context, tenant Tenant, userID uuid.UUID, version int) (domain.User, error) {
	row, err := r.queries.CompleteUserOnboarding(ctx, sqlcgen.CompleteUserOnboardingParams{
		ID:                userID,
		OrganizationID:    tenant.OrganizationID(),
		OnboardingVersion: version,
	})
	if err != nil {
		return domain.User{}, mapError(err)
	}
	return userFromRow(row), nil
}

func (r *Repository) ListRolesByUser(ctx context.Context, tenant Tenant, userID uuid.UUID) ([]domain.Role, error) {
	rows, err := r.queries.ListRolesByUser(ctx, sqlcgen.ListRolesByUserParams{
		UserID:         userID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return nil, mapError(err)
	}

	roles := make([]domain.Role, 0, len(rows))
	for _, row := range rows {
		roles = append(roles, roleFromRow(row))
	}
	return roles, nil
}

func organizationFromRow(row sqlcgen.Organization) domain.Organization {
	return domain.Organization{
		ID:        row.ID,
		Name:      row.Name,
		Slug:      row.Slug,
		Status:    domain.OrganizationStatus(row.Status),
		CreatedAt: row.CreatedAt.Time.UTC(),
	}
}

type organizationAudit struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func organizationAuditPayload(organization domain.Organization) organizationAudit {
	return organizationAudit{
		ID:        organization.ID,
		Name:      organization.Name,
		Slug:      organization.Slug,
		Status:    string(organization.Status),
		CreatedAt: organization.CreatedAt,
	}
}

func userFromRow(row sqlcgen.User) domain.User {
	return domain.User{
		ID:                    row.ID,
		OrganizationID:        row.OrganizationID,
		Email:                 row.Email,
		PasswordHash:          row.PasswordHash,
		Name:                  row.Name,
		Status:                domain.UserStatus(row.Status),
		CreatedAt:             row.CreatedAt.Time.UTC(),
		OnboardingCompletedAt: timePtr(row.OnboardingCompletedAt),
		OnboardingVersion:     row.OnboardingVersion,
	}
}

type userAudit struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Email          string    `json:"email"`
	Name           string    `json:"name"`
	Status         string    `json:"status"`
}

func userAuditPayload(user domain.User) userAudit {
	return userAudit{
		ID:             user.ID,
		OrganizationID: user.OrganizationID,
		Email:          user.Email,
		Name:           user.Name,
		Status:         string(user.Status),
	}
}

func roleFromRow(row sqlcgen.Role) domain.Role {
	return domain.Role{
		ID:   row.ID,
		Name: domain.RoleName(row.Name),
	}
}
