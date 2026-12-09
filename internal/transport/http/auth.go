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

	"github.com/hiljaker/forseti/internal/auth"
	"github.com/hiljaker/forseti/internal/domain"
)

const (
	sessionCookieName = "forseti_session"
	authPrincipalKey  = "auth_principal"
)

type AuthService interface {
	Login(ctx context.Context, input auth.LoginInput) (auth.LoginResult, error)
	Logout(ctx context.Context, token string) error
	Authenticate(ctx context.Context, token string) (auth.Principal, error)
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

type authResponse struct {
	User         authUserResponse         `json:"user"`
	Organization authOrganizationResponse `json:"organization"`
	Roles        []string                 `json:"roles"`
}

func handleLogin(service AuthService, secureCookie bool, logger *slog.Logger) gin.HandlerFunc {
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

		result, err := service.Login(c.Request.Context(), auth.LoginInput{
			OrganizationSlug: request.OrganizationSlug,
			Email:            request.Email,
			Password:         request.Password,
		})
		if errors.Is(err, auth.ErrInvalidCredentials) {
			Abort(c, stdhttp.StatusUnauthorized, CodeUnauthorized, "invalid credentials")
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

func requireAuth(service AuthService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(sessionCookieName)
		if err != nil || token == "" {
			AbortUnauthorized(c)
			return
		}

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
	}
}

func handleMe(c *gin.Context) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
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
		Roles: roleNames,
	}
}
