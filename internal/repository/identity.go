package repository

import (
	"context"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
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

func userFromRow(row sqlcgen.User) domain.User {
	return domain.User{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		Email:          row.Email,
		PasswordHash:   row.PasswordHash,
		Name:           row.Name,
		Status:         domain.UserStatus(row.Status),
		CreatedAt:      row.CreatedAt.Time.UTC(),
	}
}

func roleFromRow(row sqlcgen.Role) domain.Role {
	return domain.Role{
		ID:   row.ID,
		Name: domain.RoleName(row.Name),
	}
}
