package seed

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/password"
	"github.com/hiljaker/forsetti/internal/repository"
)

const DefaultPassword = "forsetti-demo"

type Store interface {
	GetOrganizationBySlug(ctx context.Context, slug string) (domain.Organization, error)
	CreateOrganization(ctx context.Context, params repository.CreateOrganizationParams) (domain.Organization, error)
	GetUserByEmail(ctx context.Context, tenant repository.Tenant, email string) (domain.User, error)
	CreateUser(ctx context.Context, params repository.CreateUserParams) (domain.User, error)
	AssignRole(ctx context.Context, tenant repository.Tenant, userID uuid.UUID, roleName domain.RoleName) error
}

type UserSpec struct {
	Email string
	Name  string
	Role  domain.RoleName
}

type OrganizationSpec struct {
	Slug  string
	Name  string
	Users []UserSpec
}

var DemoOrganizations = []OrganizationSpec{
	{
		Slug: "nus",
		Name: "Nusantara Demo",
		Users: []UserSpec{
			{Email: "analyst@example.test", Name: "Nusantara Analyst", Role: domain.RoleAnalyst},
			{Email: "supervisor@example.test", Name: "Nusantara Supervisor", Role: domain.RoleSupervisor},
			{Email: "admin@example.test", Name: "Nusantara Admin", Role: domain.RoleAdmin},
		},
	},
	{
		Slug: "acme",
		Name: "Acme Demo",
		Users: []UserSpec{
			{Email: "analyst@example.test", Name: "Acme Analyst", Role: domain.RoleAnalyst},
			{Email: "supervisor@example.test", Name: "Acme Supervisor", Role: domain.RoleSupervisor},
			{Email: "admin@example.test", Name: "Acme Admin", Role: domain.RoleAdmin},
		},
	},
}

type Result struct {
	OrganizationsCreated int
	UsersCreated         int
	ExistingUsers        int
}

func Run(ctx context.Context, store Store, plainPassword string) (Result, error) {
	var result Result
	if plainPassword == "" {
		return result, errors.New("seed password is required")
	}

	passwordHash, err := password.Hash(plainPassword)
	if err != nil {
		return result, fmt.Errorf("hash seed password: %w", err)
	}

	for _, organizationSpec := range DemoOrganizations {
		organization, err := store.GetOrganizationBySlug(ctx, organizationSpec.Slug)
		switch {
		case errors.Is(err, repository.ErrNotFound):
			organization, err = store.CreateOrganization(ctx, repository.CreateOrganizationParams{
				Name: organizationSpec.Name,
				Slug: organizationSpec.Slug,
			})
			if err != nil {
				return result, fmt.Errorf("create organization %q: %w", organizationSpec.Slug, err)
			}
			result.OrganizationsCreated++
		case err != nil:
			return result, fmt.Errorf("get organization %q: %w", organizationSpec.Slug, err)
		}

		tenant, err := repository.NewTenant(organization.ID)
		if err != nil {
			return result, fmt.Errorf("create tenant %q: %w", organizationSpec.Slug, err)
		}

		for _, userSpec := range organizationSpec.Users {
			user, err := store.GetUserByEmail(ctx, tenant, userSpec.Email)
			switch {
			case errors.Is(err, repository.ErrNotFound):
				user, err = store.CreateUser(ctx, repository.CreateUserParams{
					Tenant:       tenant,
					Email:        userSpec.Email,
					PasswordHash: passwordHash,
					Name:         userSpec.Name,
				})
				if err != nil {
					return result, fmt.Errorf("create user %q in %q: %w", userSpec.Email, organizationSpec.Slug, err)
				}
				result.UsersCreated++
			case err != nil:
				return result, fmt.Errorf("get user %q in %q: %w", userSpec.Email, organizationSpec.Slug, err)
			default:
				result.ExistingUsers++
			}

			if err := store.AssignRole(ctx, tenant, user.ID, userSpec.Role); err != nil {
				return result, fmt.Errorf("assign role %q to %q in %q: %w", userSpec.Role, userSpec.Email, organizationSpec.Slug, err)
			}
		}
	}

	return result, nil
}
