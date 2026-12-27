package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/authz"
	"github.com/hiljaker/forsetti/internal/domain"
)

func TestRequirePermission(t *testing.T) {
	tests := []struct {
		name       string
		role       domain.RoleName
		permission authz.Permission
		wantStatus int
		wantCalled bool
	}{
		{
			name:       "analyst can write financial",
			role:       domain.RoleAnalyst,
			permission: authz.PermissionFinancialWrite,
			wantStatus: http.StatusNoContent,
			wantCalled: true,
		},
		{
			name:       "analyst cannot approve",
			role:       domain.RoleAnalyst,
			permission: authz.PermissionExceptionApprove,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "supervisor can write rule",
			role:       domain.RoleSupervisor,
			permission: authz.PermissionConfigRuleWrite,
			wantStatus: http.StatusNoContent,
			wantCalled: true,
		},
		{
			name:       "admin can read financial",
			role:       domain.RoleAdmin,
			permission: authz.PermissionFinancialRead,
			wantStatus: http.StatusNoContent,
			wantCalled: true,
		},
		{
			name:       "admin can write financial",
			role:       domain.RoleAdmin,
			permission: authz.PermissionFinancialWrite,
			wantStatus: http.StatusNoContent,
			wantCalled: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router, called := newPermissionTestRouter(principalWithRoles(test.role), test.permission)

			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			request.Header.Set(requestIDHeader, "test-permission")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			if *called != test.wantCalled {
				t.Errorf("handler called = %t, want %t", *called, test.wantCalled)
			}

			if test.wantStatus == http.StatusForbidden {
				body := decodeError(t, response)
				if body.Error.Code != CodeForbidden {
					t.Errorf("code = %q, want %q", body.Error.Code, CodeForbidden)
				}
				if body.Error.RequestID != "test-permission" {
					t.Errorf("request_id = %q, want test-permission", body.Error.RequestID)
				}
			}
		})
	}
}

func TestRequirePermissionUnionOfRoles(t *testing.T) {
	roles := []domain.RoleName{domain.RoleAnalyst, domain.RoleAdmin}
	router, called := newPermissionTestRouter(principalWithRoles(roles...), authz.PermissionOrganizationWrite)

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if !*called {
		t.Error("handler was not called")
	}
}

func TestRequirePermissionWithoutPrincipal(t *testing.T) {
	gin.SetMode(gin.TestMode)
	called := false

	router := gin.New()
	router.Use(requestIDMiddleware())
	router.GET("/protected", requirePermission(authz.PermissionFinancialRead, defaultLogger()), func(c *gin.Context) {
		called = true
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if called {
		t.Error("handler was called without a principal")
	}

	body := decodeError(t, response)
	if body.Error.Code != CodeUnauthorized {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeUnauthorized)
	}
}

func TestMeEndpointAcceptsEveryRole(t *testing.T) {
	for _, role := range []domain.RoleName{
		domain.RoleAnalyst,
		domain.RoleSupervisor,
		domain.RoleAdmin,
	} {
		t.Run(string(role), func(t *testing.T) {
			service := &fakeAuthService{principal: principalWithRoles(role)}
			router := NewRouter(RouterConfig{Auth: service})

			request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
			request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-token"})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
			}
		})
	}
}

func TestMeEndpointRejectsPrincipalWithoutRoles(t *testing.T) {
	service := &fakeAuthService{principal: principalWithRoles()}
	router := NewRouter(RouterConfig{Auth: service})

	request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-token"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}

	body := decodeError(t, response)
	if body.Error.Code != CodeForbidden {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeForbidden)
	}
}

func newPermissionTestRouter(principal auth.Principal, permission authz.Permission) (*gin.Engine, *bool) {
	gin.SetMode(gin.TestMode)
	called := false

	router := gin.New()
	router.Use(requestIDMiddleware())
	router.Use(func(c *gin.Context) {
		c.Set(authPrincipalKey, principal)
		c.Next()
	})
	router.GET("/protected", requirePermission(permission, defaultLogger()), func(c *gin.Context) {
		called = true
		c.Status(http.StatusNoContent)
	})

	return router, &called
}

func principalWithRoles(roles ...domain.RoleName) auth.Principal {
	userRoles := make([]domain.Role, 0, len(roles))
	for _, role := range roles {
		userRoles = append(userRoles, domain.Role{ID: uuid.New(), Name: role})
	}

	return auth.Principal{
		User: domain.User{
			ID:    uuid.New(),
			Email: "user@example.test",
			Name:  "Test User",
		},
		Organization: domain.Organization{
			ID:   uuid.New(),
			Slug: "nus",
			Name: "Nusantara Demo",
		},
		Roles: userRoles,
	}
}
