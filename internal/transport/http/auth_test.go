package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeAuthService struct {
	loginResult            auth.LoginResult
	loginErr               error
	principal              auth.Principal
	authenticateErr        error
	logoutToken            string
	logoutErr              error
	completeOnboardingUser domain.User
	completeOnboardingErr  error
}

func (f *fakeAuthService) Login(context.Context, auth.LoginInput) (auth.LoginResult, error) {
	return f.loginResult, f.loginErr
}

func (f *fakeAuthService) Logout(_ context.Context, token string) error {
	f.logoutToken = token
	return f.logoutErr
}

func (f *fakeAuthService) Authenticate(context.Context, string) (auth.Principal, error) {
	return f.principal, f.authenticateErr
}

func (f *fakeAuthService) CompleteOnboarding(context.Context, repository.Tenant, uuid.UUID) (domain.User, error) {
	return f.completeOnboardingUser, f.completeOnboardingErr
}

func TestLoginEndpoint(t *testing.T) {
	expiresAt := time.Now().Add(time.Hour)
	service := &fakeAuthService{
		loginResult: auth.LoginResult{
			User: domain.User{
				ID:    uuid.New(),
				Email: "analyst@example.test",
				Name:  "Nusantara Analyst",
			},
			Organization: domain.Organization{
				ID:   uuid.New(),
				Slug: "nus",
				Name: "Nusantara Demo",
			},
			Roles:     []domain.Role{{Name: domain.RoleAnalyst}},
			Token:     "session-token",
			ExpiresAt: expiresAt,
		},
	}
	router := NewRouter(RouterConfig{Auth: service})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(
		`{"organization_slug":"nus","email":"analyst@example.test","password":"demo-password"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	var body authResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Organization.Slug != "nus" || body.User.Email != "analyst@example.test" {
		t.Errorf("body = %+v", body)
	}
	if len(body.Roles) != 1 || body.Roles[0] != string(domain.RoleAnalyst) {
		t.Errorf("roles = %v, want analyst", body.Roles)
	}

	cookie := findCookie(t, response, sessionCookieName)
	if cookie.Value != "session-token" {
		t.Errorf("cookie value = %q, want session-token", cookie.Value)
	}
	if !cookie.HttpOnly {
		t.Error("cookie is not HttpOnly")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie SameSite = %v, want Lax", cookie.SameSite)
	}
	if cookie.Secure {
		t.Error("cookie Secure = true, want false in test")
	}
	if cookie.Path != "/" {
		t.Errorf("cookie Path = %q, want /", cookie.Path)
	}
	if cookie.Domain != "" {
		t.Errorf("cookie Domain = %q, want empty", cookie.Domain)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	service := &fakeAuthService{loginErr: auth.ErrInvalidCredentials}
	router := NewRouter(RouterConfig{Auth: service})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(
		`{"organization_slug":"nus","email":"analyst@example.test","password":"wrong"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if body := decodeError(t, response); body.Error.Code != CodeUnauthorized {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeUnauthorized)
	}
}

func TestLoginValidation(t *testing.T) {
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{}})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	body := decodeError(t, response)
	if body.Error.Code != CodeValidation {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeValidation)
	}
	if len(body.Error.FieldErrors) != 3 {
		t.Errorf("field errors = %d, want 3", len(body.Error.FieldErrors))
	}
}

func TestMeEndpoint(t *testing.T) {
	principal := auth.Principal{
		User: domain.User{
			ID:    uuid.New(),
			Email: "analyst@example.test",
			Name:  "Nusantara Analyst",
		},
		Organization: domain.Organization{
			ID:   uuid.New(),
			Slug: "nus",
			Name: "Nusantara Demo",
		},
		Roles: []domain.Role{{Name: domain.RoleAnalyst}},
	}

	t.Run("authenticated", func(t *testing.T) {
		service := &fakeAuthService{principal: principal}
		router := NewRouter(RouterConfig{Auth: service})

		request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-token"})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
		}

		var body authResponse
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.User.ID != principal.User.ID {
			t.Errorf("user id = %s, want %s", body.User.ID, principal.User.ID)
		}
	})

	t.Run("missing cookie", func(t *testing.T) {
		router := NewRouter(RouterConfig{Auth: &fakeAuthService{principal: principal}})
		request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
		}
	})

	t.Run("invalid session", func(t *testing.T) {
		service := &fakeAuthService{authenticateErr: auth.ErrUnauthorized}
		router := NewRouter(RouterConfig{Auth: service})
		request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "invalid"})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if response.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
		}
	})
}

func TestLogoutEndpoint(t *testing.T) {
	service := &fakeAuthService{}
	router := NewRouter(RouterConfig{Auth: service})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-token"})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}
	if service.logoutToken != "session-token" {
		t.Errorf("logout token = %q, want session-token", service.logoutToken)
	}
	cookie := findCookie(t, response, sessionCookieName)
	if cookie.Value != "" {
		t.Errorf("cookie value = %q, want empty", cookie.Value)
	}
}

func TestSecureSessionCookie(t *testing.T) {
	service := &fakeAuthService{
		loginResult: auth.LoginResult{
			Token:     "session-token",
			ExpiresAt: time.Now().Add(time.Hour),
		},
	}
	router := NewRouter(RouterConfig{Auth: service, SessionCookieSecure: true})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(
		`{"organization_slug":"nus","email":"analyst@example.test","password":"demo-password"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	cookie := findCookie(t, response, sessionCookieName)
	if !cookie.Secure {
		t.Error("cookie Secure = false, want true")
	}
}

func TestSessionCookieHardening(t *testing.T) {
	service := &fakeAuthService{
		loginResult: auth.LoginResult{
			Token:     "session-token",
			ExpiresAt: time.Now().Add(time.Hour),
		},
	}
	router := NewRouter(RouterConfig{Auth: service, SessionCookieSecure: true})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(
		`{"organization_slug":"nus","email":"analyst@example.test","password":"demo-password"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	cookie := findCookie(t, response, sessionCookieName)
	if cookie.Domain != "" {
		t.Errorf("cookie Domain = %q, want host-only (empty)", cookie.Domain)
	}
	if cookie.Path != "/" {
		t.Errorf("cookie Path = %q, want /", cookie.Path)
	}
	if !cookie.HttpOnly {
		t.Error("cookie HttpOnly = false, want true")
	}
	if !cookie.Secure {
		t.Error("cookie Secure = false, want true")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie SameSite = %v, want Lax", cookie.SameSite)
	}
}

func findCookie(t *testing.T, response *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()

	for _, cookie := range response.Result().Cookies() {
		if cookie.Name == name {
			return cookie
		}
	}
	t.Fatalf("cookie %q not found", name)
	return nil
}
