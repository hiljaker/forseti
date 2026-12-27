package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

const (
	sessionCookieName = "forsetti_session"
	authPrincipalKey  = "auth_principal"
)

type AuthService interface {
	Login(ctx context.Context, input auth.LoginInput) (auth.LoginResult, error)
	Logout(ctx context.Context, token string) error
	Authenticate(ctx context.Context, token string) (auth.Principal, error)
	CompleteOnboarding(ctx context.Context, tenant repository.Tenant, userID uuid.UUID) (domain.User, error)
}

type APIKeyService interface {
	CreateAPIKey(ctx context.Context, tenant repository.Tenant, audit auth.AuditInfo, input auth.CreateAPIKeyInput) (domain.APIKey, string, error)
	ListAPIKeys(ctx context.Context, tenant repository.Tenant) ([]domain.APIKey, error)
	RevokeAPIKey(ctx context.Context, tenant repository.Tenant, audit auth.AuditInfo, keyID uuid.UUID) (domain.APIKey, error)
	AuthenticateAPIKey(ctx context.Context, token string) (auth.Principal, error)
}

type loginRequest struct {
	OrganizationSlug string `json:"organization_slug"`
	Email            string `json:"email"`
	Password         string `json:"password"`
}

type authUserResponse struct {
	ID    uuid.UUID `json:"id"`
	Email string    `json:"email"`
	Name  string    `json:"name"`
}

type authOrganizationResponse struct {
	ID   uuid.UUID `json:"id"`
	Slug string    `json:"slug"`
	Name string    `json:"name"`
}

type onboardingResponse struct {
	Completed bool `json:"completed"`
}

type authResponse struct {
	AuthType     string                   `json:"auth_type"`
	User         authUserResponse         `json:"user"`
	Organization authOrganizationResponse `json:"organization"`
	Roles        []string                 `json:"roles"`
	Onboarding   onboardingResponse       `json:"onboarding"`
}

type authAPIKeyResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Role string    `json:"role"`
}

type apiKeyAuthResponse struct {
	AuthType     string                   `json:"auth_type"`
	APIKey       authAPIKeyResponse       `json:"api_key"`
	Organization authOrganizationResponse `json:"organization"`
	Roles        []string                 `json:"roles"`
}

func handleLogin(service AuthService, secureCookie bool, limiter *rateLimiter, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		var request loginRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		fields := make([]FieldError, 0, 3)
		if strings.TrimSpace(request.OrganizationSlug) == "" {
			fields = append(fields, FieldError{Field: "organization_slug", Message: "is required"})
		}
		if strings.TrimSpace(request.Email) == "" {
			fields = append(fields, FieldError{Field: "email", Message: "is required"})
		}
		if request.Password == "" {
			fields = append(fields, FieldError{Field: "password", Message: "is required"})
		}
		if len(fields) > 0 {
			AbortValidation(c, fields)
			return
		}

		ipKey := "ip:" + c.ClientIP()
		accountKey := "account:" + strings.ToLower(strings.TrimSpace(request.OrganizationSlug)) + "|" + strings.ToLower(strings.TrimSpace(request.Email))
		if !limiter.Allow(ipKey) || !limiter.Allow(accountKey) {
			AbortRateLimited(c)
			return
		}

		result, err := service.Login(c.Request.Context(), auth.LoginInput{
			OrganizationSlug: request.OrganizationSlug,
			Email:            request.Email,
			Password:         request.Password,
		})
		if errors.Is(err, auth.ErrInvalidCredentials) {
			Abort(c, stdhttp.StatusUnauthorized, CodeUnauthorized, "invalid credentials")
			return
		}
		if errors.Is(err, auth.ErrPendingApproval) {
			Abort(c, stdhttp.StatusForbidden, CodeAccountPending, "join request pending approval")
			return
		}
		if err != nil {
			logger.Error("login failed", "error", err, "request_id", RequestID(c))
			AbortInternal(c)
			return
		}

		setSessionCookie(c, result.Token, result.ExpiresAt, secureCookie)
		c.JSON(stdhttp.StatusOK, authResponseFor(result.User, result.Organization, result.Roles))
	}
}

func handleLogout(service AuthService, secureCookie bool, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if token, err := c.Cookie(sessionCookieName); err == nil && token != "" {
			if err := service.Logout(c.Request.Context(), token); err != nil {
				logger.Error("logout failed", "error", err, "request_id", RequestID(c))
				AbortInternal(c)
				return
			}
		}

		clearSessionCookie(c, secureCookie)
		c.Status(stdhttp.StatusNoContent)
	}
}

func requireAuth(service AuthService, apiKeyService APIKeyService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, cookieErr := c.Cookie(sessionCookieName)
		if cookieErr == nil && token != "" {
			principal, err := service.Authenticate(c.Request.Context(), token)
			if errors.Is(err, auth.ErrUnauthorized) {
				AbortUnauthorized(c)
				return
			}
			if err != nil {
				logger.Error("authenticate failed", "error", err, "request_id", RequestID(c))
				AbortInternal(c)
				return
			}
			c.Set(authPrincipalKey, principal)
			c.Next()
			return
		}

		apiKey := bearerToken(c.GetHeader("Authorization"))
		if apiKey == "" || apiKeyService == nil {
			AbortUnauthorized(c)
			return
		}

		principal, err := apiKeyService.AuthenticateAPIKey(c.Request.Context(), apiKey)
		if errors.Is(err, auth.ErrUnauthorized) {
			AbortUnauthorized(c)
			return
		}
		if err != nil {
			logger.Error("authenticate api key failed", "error", err, "request_id", RequestID(c))
			AbortInternal(c)
			return
		}

		c.Set(authPrincipalKey, principal)
		c.Next()
	}
}

func bearerToken(header string) string {
	const prefix = "bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

func handleCompleteOnboarding(service AuthService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := principalFrom(c)
		if !ok {
			AbortUnauthorized(c)
			return
		}
		if principal.APIKey != nil {
			AbortForbidden(c)
			return
		}
		tenant, err := repository.NewTenant(principal.Organization.ID)
		if err != nil {
			AbortInternal(c)
			return
		}
		updated, err := service.CompleteOnboarding(c.Request.Context(), tenant, principal.User.ID)
		if errors.Is(err, repository.ErrNotFound) {
			AbortNotFound(c)
			return
		}
		if err != nil {
			if logger != nil {
				logger.Error("complete onboarding failed", "error", err, "request_id", RequestID(c))
			}
			AbortInternal(c)
			return
		}
		c.JSON(stdhttp.StatusOK, onboardingResponse{Completed: updated.IsOnboardingComplete()})
	}
}

func handleMe(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return
	}
	if principal.APIKey != nil {
		c.JSON(stdhttp.StatusOK, apiKeyAuthResponseFor(principal))
		return
	}
	c.JSON(stdhttp.StatusOK, authResponseFor(principal.User, principal.Organization, principal.Roles))
}

func principalFrom(c *gin.Context) (auth.Principal, bool) {
	value, ok := c.Get(authPrincipalKey)
	if !ok {
		return auth.Principal{}, false
	}
	principal, ok := value.(auth.Principal)
	return principal, ok
}

func setSessionCookie(c *gin.Context, token string, expiresAt time.Time, secure bool) {
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge < 1 {
		maxAge = 1
	}
	c.SetSameSite(stdhttp.SameSiteLaxMode)
	c.SetCookie(sessionCookieName, token, maxAge, "/", "", secure, true)
}

func clearSessionCookie(c *gin.Context, secure bool) {
	c.SetSameSite(stdhttp.SameSiteLaxMode)
	c.SetCookie(sessionCookieName, "", -1, "/", "", secure, true)
}

func authResponseFor(user domain.User, organization domain.Organization, roles []domain.Role) authResponse {
	roleNames := make([]string, 0, len(roles))
	for _, role := range roles {
		roleNames = append(roleNames, string(role.Name))
	}

	return authResponse{
		AuthType: "session",
		User: authUserResponse{
			ID:    user.ID,
			Email: user.Email,
			Name:  user.Name,
		},
		Organization: authOrganizationResponse{
			ID:   organization.ID,
			Slug: organization.Slug,
			Name: organization.Name,
		},
		Roles:      roleNames,
		Onboarding: onboardingResponse{Completed: user.IsOnboardingComplete()},
	}
}

func apiKeyAuthResponseFor(principal auth.Principal) apiKeyAuthResponse {
	if principal.APIKey == nil {
		return apiKeyAuthResponse{}
	}
	roleNames := make([]string, 0, len(principal.Roles))
	for _, role := range principal.Roles {
		roleNames = append(roleNames, string(role.Name))
	}
	return apiKeyAuthResponse{
		AuthType: "api_key",
		APIKey: authAPIKeyResponse{
			ID:   principal.APIKey.ID,
			Name: principal.APIKey.Name,
			Role: string(principal.APIKey.Role),
		},
		Organization: authOrganizationResponse{
			ID:   principal.Organization.ID,
			Slug: principal.Organization.Slug,
			Name: principal.Organization.Name,
		},
		Roles: roleNames,
	}
}
