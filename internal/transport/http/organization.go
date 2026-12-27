package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/organization"
	"github.com/hiljaker/forsetti/internal/repository"
)

type OrganizationService interface {
	Get(ctx context.Context, tenant repository.Tenant) (domain.Organization, error)
	ListForUser(ctx context.Context, userID uuid.UUID) ([]domain.Organization, error)
	Create(ctx context.Context, tenant repository.Tenant, audit organization.AuditInfo, input organization.CreateInput) (domain.Organization, error)
	Update(ctx context.Context, tenant repository.Tenant, audit organization.AuditInfo, input organization.UpdateInput) (domain.Organization, error)
}

type organizationCreateRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type organizationUpdateRequest struct {
	Name *string `json:"name"`
	Slug *string `json:"slug"`
}

type organizationResponse struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Slug   string    `json:"slug"`
	Status string    `json:"status"`
}

func handleGetOrganization(service OrganizationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}

		current, err := service.Get(c.Request.Context(), tenant)
		if err != nil {
			handleOrganizationError(c, logger, "get organization failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, organizationResponseFrom(current))
	}
}

func handleListOrganizations(service OrganizationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := principalFrom(c)
		if !ok {
			AbortUnauthorized(c)
			return
		}

		organizations, err := service.ListForUser(c.Request.Context(), principal.User.ID)
		if err != nil {
			handleOrganizationError(c, logger, "list organizations failed", err)
			return
		}

		items := make([]organizationResponse, 0, len(organizations))
		for _, item := range organizations {
			items = append(items, organizationResponseFrom(item))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleCreateOrganization(service OrganizationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := organizationRequestContext(c)
		if !ok {
			return
		}

		var request organizationCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		created, err := service.Create(c.Request.Context(), tenant, audit, organization.CreateInput{
			Name: request.Name,
			Slug: request.Slug,
		})
		if err != nil {
			handleOrganizationError(c, logger, "create organization failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, organizationResponseFrom(created))
	}
}

func handleUpdateOrganization(service OrganizationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := organizationRequestContext(c)
		if !ok {
			return
		}

		var request organizationUpdateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		updated, err := service.Update(c.Request.Context(), tenant, audit, organization.UpdateInput{
			Name: request.Name,
			Slug: request.Slug,
		})
		if err != nil {
			handleOrganizationError(c, logger, "update organization failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, organizationResponseFrom(updated))
	}
}

func organizationRequestContext(c *gin.Context) (repository.Tenant, organization.AuditInfo, bool) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return repository.Tenant{}, organization.AuditInfo{}, false
	}

	tenant, err := repository.NewTenant(principal.Organization.ID)
	if err != nil {
		AbortInternal(c)
		return repository.Tenant{}, organization.AuditInfo{}, false
	}

	actorType, actorID, ok := requestAuditActor(c)
	if !ok {
		return repository.Tenant{}, organization.AuditInfo{}, false
	}
	return tenant, organization.AuditInfo{
		ActorType: actorType,
		ActorID:   actorID,
		RequestID: RequestID(c),
	}, true
}

func handleOrganizationError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *organization.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func organizationResponseFrom(organization domain.Organization) organizationResponse {
	return organizationResponse{
		ID:     organization.ID,
		Name:   organization.Name,
		Slug:   organization.Slug,
		Status: string(organization.Status),
	}
}
