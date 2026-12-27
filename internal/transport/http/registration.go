package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/registration"
	"github.com/hiljaker/forsetti/internal/repository"
)

type RegistrationService interface {
	RegisterWorkspace(ctx context.Context, input registration.RegisterWorkspaceInput, audit registration.AuditInfo) (registration.WorkspaceResult, error)
	RequestJoin(ctx context.Context, input registration.JoinInput, audit registration.AuditInfo) (domain.JoinRequest, error)
	ListPendingJoinRequests(ctx context.Context, tenant repository.Tenant) ([]domain.JoinRequest, error)
	ApproveJoinRequest(ctx context.Context, tenant repository.Tenant, audit registration.AuditInfo, requestID uuid.UUID, role domain.RoleName) (repository.ApproveJoinRequestResult, error)
	RejectJoinRequest(ctx context.Context, tenant repository.Tenant, audit registration.AuditInfo, requestID uuid.UUID) (domain.JoinRequest, error)
}

type registerRequest struct {
	OrganizationName string `json:"organization_name"`
	OrganizationSlug string `json:"organization_slug"`
	Name             string `json:"name"`
	Email            string `json:"email"`
	Password         string `json:"password"`
	SeedDemoData     bool   `json:"seed_demo_data"`
}

type joinRequestCreateRequest struct {
	OrganizationSlug string `json:"organization_slug"`
	Name             string `json:"name"`
	Email            string `json:"email"`
	Password         string `json:"password"`
}

type joinRequestApproveRequest struct {
	Role domain.RoleName `json:"role"`
}

type joinRequestResponse struct {
	ID           uuid.UUID  `json:"id"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	Status       string     `json:"status"`
	AssignedRole *string    `json:"assigned_role"`
	RequestedAt  time.Time  `json:"requested_at"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
}

type joinRequestListResponse struct {
	Data       []joinRequestResponse `json:"data"`
	NextCursor *string               `json:"next_cursor"`
}

func handleRegister(
	service RegistrationService,
	authService AuthService,
	secureCookie bool,
	limiter *rateLimiter,
	enabled bool,
	logger *slog.Logger,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		var request registerRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		if !limiter.Allow("register:ip:" + c.ClientIP()) {
			AbortRateLimited(c)
			return
		}
		if !enabled {
			Abort(c, stdhttp.StatusForbidden, CodeForbidden, "registration is disabled")
			return
		}

		result, err := service.RegisterWorkspace(c.Request.Context(), registration.RegisterWorkspaceInput{
			OrganizationName: request.OrganizationName,
			OrganizationSlug: request.OrganizationSlug,
			Name:             request.Name,
			Email:            request.Email,
			Password:         request.Password,
			SeedDemoData:     request.SeedDemoData,
		}, registration.AuditInfo{
			ActorType: domain.AuditActorSystem,
			RequestID: RequestID(c),
		})
		if err != nil {
			handleRegistrationError(c, logger, "register workspace failed", err)
			return
		}
		if result.DemoSeedErr != nil && logger != nil {
			logger.Warn("demo seed failed after registration",
				"error", result.DemoSeedErr,
				"organization_id", result.Organization.ID,
				"request_id", RequestID(c),
			)
		}

		login, err := authService.Login(c.Request.Context(), auth.LoginInput{
			OrganizationSlug: result.Organization.Slug,
			Email:            result.User.Email,
			Password:         request.Password,
		})
		if err != nil {
			if logger != nil {
				logger.Error("auto login after registration failed", "error", err, "request_id", RequestID(c))
			}
			AbortInternal(c)
			return
		}
		setSessionCookie(c, login.Token, login.ExpiresAt, secureCookie)
		c.JSON(stdhttp.StatusCreated, authResponseFor(login.User, login.Organization, login.Roles))
	}
}

func handleCreateJoinRequest(
	service RegistrationService,
	limiter *rateLimiter,
	enabled bool,
	logger *slog.Logger,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		var request joinRequestCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		if !limiter.Allow("join:ip:" + c.ClientIP()) {
			AbortRateLimited(c)
			return
		}
		if !enabled {
			Abort(c, stdhttp.StatusForbidden, CodeForbidden, "registration is disabled")
			return
		}

		created, err := service.RequestJoin(c.Request.Context(), registration.JoinInput{
			OrganizationSlug: request.OrganizationSlug,
			Name:             request.Name,
			Email:            request.Email,
			Password:         request.Password,
		}, registration.AuditInfo{
			ActorType: domain.AuditActorSystem,
			RequestID: RequestID(c),
		})
		if err != nil {
			handleRegistrationError(c, logger, "create join request failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, joinRequestResponseFrom(created))
	}
}

func handleListJoinRequests(service RegistrationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		requests, err := service.ListPendingJoinRequests(c.Request.Context(), tenant)
		if err != nil {
			handleRegistrationError(c, logger, "list join requests failed", err)
			return
		}
		items := make([]joinRequestResponse, 0, len(requests))
		for _, request := range requests {
			items = append(items, joinRequestResponseFrom(request))
		}
		c.JSON(stdhttp.StatusOK, joinRequestListResponse{Data: items, NextCursor: nil})
	}
}

func handleApproveJoinRequest(service RegistrationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		actorType, actorID, ok := requestAuditActor(c)
		if !ok {
			return
		}
		requestID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}
		var request joinRequestApproveRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		result, err := service.ApproveJoinRequest(c.Request.Context(), tenant, registration.AuditInfo{
			ActorType: actorType,
			ActorID:   actorID,
			RequestID: RequestID(c),
		}, requestID, request.Role)
		if err != nil {
			handleRegistrationError(c, logger, "approve join request failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, joinRequestResponseFrom(result.Request))
	}
}

func handleRejectJoinRequest(service RegistrationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		actorType, actorID, ok := requestAuditActor(c)
		if !ok {
			return
		}
		requestID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "id", Message: "must be a valid UUID"}})
			return
		}

		rejected, err := service.RejectJoinRequest(c.Request.Context(), tenant, registration.AuditInfo{
			ActorType: actorType,
			ActorID:   actorID,
			RequestID: RequestID(c),
		}, requestID)
		if err != nil {
			handleRegistrationError(c, logger, "reject join request failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, joinRequestResponseFrom(rejected))
	}
}

func handleRegistrationError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *registration.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrJoinRequestReviewed):
		AbortStateConflict(c, "join request already reviewed")
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func joinRequestResponseFrom(request domain.JoinRequest) joinRequestResponse {
	var assignedRole *string
	if request.AssignedRole != nil {
		value := string(*request.AssignedRole)
		assignedRole = &value
	}
	return joinRequestResponse{
		ID:           request.ID,
		Email:        request.Email,
		Name:         request.Name,
		Status:       string(request.Status),
		AssignedRole: assignedRole,
		RequestedAt:  request.RequestedAt,
		ReviewedAt:   request.ReviewedAt,
	}
}
