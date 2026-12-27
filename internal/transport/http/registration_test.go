package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/registration"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeRegistrationService struct {
	workspaceResult registration.WorkspaceResult
	err             error

	requests       []domain.JoinRequest
	approveResult  repository.ApproveJoinRequestResult
	rejectedResult domain.JoinRequest

	lastWorkspaceInput registration.RegisterWorkspaceInput
	lastJoinInput      registration.JoinInput
	lastAudit          registration.AuditInfo
	lastRequestID      uuid.UUID
	lastRole           domain.RoleName
}

func (f *fakeRegistrationService) RegisterWorkspace(_ context.Context, input registration.RegisterWorkspaceInput, audit registration.AuditInfo) (registration.WorkspaceResult, error) {
	f.lastWorkspaceInput = input
	f.lastAudit = audit
	return f.workspaceResult, f.err
}

func (f *fakeRegistrationService) RequestJoin(_ context.Context, input registration.JoinInput, audit registration.AuditInfo) (domain.JoinRequest, error) {
	f.lastJoinInput = input
	f.lastAudit = audit
	if f.err != nil {
		return domain.JoinRequest{}, f.err
	}
	return f.requests[0], nil
}

func (f *fakeRegistrationService) ListPendingJoinRequests(context.Context, repository.Tenant) ([]domain.JoinRequest, error) {
	return f.requests, f.err
}

func (f *fakeRegistrationService) ApproveJoinRequest(_ context.Context, _ repository.Tenant, audit registration.AuditInfo, requestID uuid.UUID, role domain.RoleName) (repository.ApproveJoinRequestResult, error) {
	f.lastAudit = audit
	f.lastRequestID = requestID
	f.lastRole = role
	return f.approveResult, f.err
}

func (f *fakeRegistrationService) RejectJoinRequest(_ context.Context, _ repository.Tenant, audit registration.AuditInfo, requestID uuid.UUID) (domain.JoinRequest, error) {
	f.lastAudit = audit
	f.lastRequestID = requestID
	return f.rejectedResult, f.err
}

func TestRegisterEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	orgID := uuid.New()
	userID := uuid.New()
	registrationService := &fakeRegistrationService{
		workspaceResult: registration.WorkspaceResult{
			Organization: domain.Organization{ID: orgID, Name: "Baru", Slug: "baru", Status: domain.OrganizationStatusActive},
			User:         domain.User{ID: userID, OrganizationID: orgID, Email: "owner@example.test", Name: "Owner", Status: domain.UserStatusActive},
		},
	}
	authService := &fakeAuthService{
		loginResult: auth.LoginResult{
			User:         domain.User{ID: userID, Email: "owner@example.test", Name: "Owner"},
			Organization: domain.Organization{ID: orgID, Name: "Baru", Slug: "baru"},
			Roles:        []domain.Role{{Name: domain.RoleAdmin}},
			Token:        "new-session",
			ExpiresAt:    time.Now().Add(time.Hour),
		},
	}
	router := NewRouter(RouterConfig{Auth: authService, Registration: registrationService, RegistrationEnabled: true})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(
		`{"organization_name":"Baru","organization_slug":"baru","name":"Owner","email":"owner@example.test","password":"long-enough","seed_demo_data":true}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}
	var body authResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Onboarding.Completed {
		t.Error("onboarding.completed = true, want false for new user")
	}
	if len(body.Roles) != 1 || body.Roles[0] != string(domain.RoleAdmin) {
		t.Errorf("roles = %v, want admin", body.Roles)
	}
	if !registrationService.lastWorkspaceInput.SeedDemoData {
		t.Error("seed_demo_data was not passed to service")
	}
	if registrationService.lastAudit.ActorType != domain.AuditActorSystem {
		t.Errorf("audit actor = %q, want system", registrationService.lastAudit.ActorType)
	}
	cookie := findCookie(t, response, sessionCookieName)
	if cookie.Value != "new-session" {
		t.Errorf("cookie = %q, want new-session", cookie.Value)
	}
}

func TestRegisterDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(RouterConfig{
		Auth:                &fakeAuthService{},
		Registration:        &fakeRegistrationService{},
		RegistrationEnabled: false,
	})
	request := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(
		`{"organization_name":"Baru","organization_slug":"baru","name":"Owner","email":"owner@example.test","password":"long-enough"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestRegisterValidationError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeRegistrationService{err: &registration.ValidationError{Fields: []registration.FieldError{{Field: "password", Message: "must be at least 8 characters"}}}}
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{}, Registration: service, RegistrationEnabled: true})
	request := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(
		`{"organization_name":"Baru","organization_slug":"baru","name":"Owner","email":"owner@example.test","password":"short"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	body := decodeError(t, response)
	if body.Error.Code != CodeValidation || len(body.Error.FieldErrors) != 1 || body.Error.FieldErrors[0].Field != "password" {
		t.Errorf("error = %+v", body.Error)
	}
}

func TestRegisterDuplicateSlug(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeRegistrationService{err: repository.ErrConflict}
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{}, Registration: service, RegistrationEnabled: true})
	request := httptest.NewRequest(http.MethodPost, "/v1/auth/register", strings.NewReader(
		`{"organization_name":"Baru","organization_slug":"nus","name":"Owner","email":"owner@example.test","password":"long-enough"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusConflict)
	}
	if body := decodeError(t, response); body.Error.Code != CodeDuplicate {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeDuplicate)
	}
}

func TestCreateJoinRequestEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	service := &fakeRegistrationService{
		requests: []domain.JoinRequest{{
			ID:          uuid.New(),
			Email:       "join@example.test",
			Name:        "Join User",
			Status:      domain.JoinRequestStatusPending,
			RequestedAt: now,
		}},
	}
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{}, Registration: service, RegistrationEnabled: true})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/join-requests", strings.NewReader(
		`{"organization_slug":"nus","name":"Join User","email":"join@example.test","password":"long-enough"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body.String())
	}
	var body joinRequestResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != string(domain.JoinRequestStatusPending) || body.AssignedRole != nil {
		t.Errorf("body = %+v", body)
	}
	if strings.Contains(response.Body.String(), "password") {
		t.Error("response must not expose password data")
	}
}

func TestCreateJoinRequestErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "organization not found", err: repository.ErrNotFound, wantStatus: http.StatusNotFound, wantCode: CodeNotFound},
		{name: "already member or pending", err: repository.ErrConflict, wantStatus: http.StatusConflict, wantCode: CodeDuplicate},
		{name: "validation", err: &registration.ValidationError{Fields: []registration.FieldError{{Field: "email", Message: "must be a valid email address"}}}, wantStatus: http.StatusBadRequest, wantCode: CodeValidation},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{Auth: &fakeAuthService{}, Registration: &fakeRegistrationService{err: test.err}, RegistrationEnabled: true})
			request := httptest.NewRequest(http.MethodPost, "/v1/auth/join-requests", strings.NewReader(
				`{"organization_slug":"nus","name":"Join User","email":"join@example.test","password":"long-enough"}`,
			))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
			if body := decodeError(t, response); body.Error.Code != test.wantCode {
				t.Errorf("code = %q, want %q", body.Error.Code, test.wantCode)
			}
		})
	}
}

func TestJoinRequestPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeRegistrationService{requests: []domain.JoinRequest{}}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst cannot list", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/join-requests", wantStatus: http.StatusForbidden},
		{name: "supervisor cannot list", role: domain.RoleSupervisor, method: http.MethodGet, path: "/v1/join-requests", wantStatus: http.StatusForbidden},
		{name: "admin can list", role: domain.RoleAdmin, method: http.MethodGet, path: "/v1/join-requests", wantStatus: http.StatusOK},
		{name: "analyst cannot approve", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/join-requests/" + uuid.NewString() + "/approve", body: `{"role":"analyst"}`, wantStatus: http.StatusForbidden},
		{name: "analyst cannot reject", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/join-requests/" + uuid.NewString() + "/reject", wantStatus: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			authService := &fakeAuthService{principal: principalWithRoles(test.role)}
			router := NewRouter(RouterConfig{Auth: authService, Registration: service, RegistrationEnabled: true})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(test.method, test.path, test.body))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", response.Code, test.wantStatus)
			}
		})
	}
}

func TestApproveAndRejectJoinRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	requestID := uuid.New()
	service := &fakeRegistrationService{
		approveResult: repository.ApproveJoinRequestResult{
			Request: domain.JoinRequest{
				ID:           requestID,
				Email:        "join@example.test",
				Name:         "Join User",
				Status:       domain.JoinRequestStatusApproved,
				AssignedRole: rolePointer(domain.RoleSupervisor),
			},
		},
		rejectedResult: domain.JoinRequest{
			ID:     requestID,
			Email:  "join@example.test",
			Name:   "Join User",
			Status: domain.JoinRequestStatusRejected,
		},
	}
	router := NewRouter(RouterConfig{
		Auth:                &fakeAuthService{principal: principalWithRoles(domain.RoleAdmin)},
		Registration:        service,
		RegistrationEnabled: true,
	})

	t.Run("approve", func(t *testing.T) {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/join-requests/"+requestID.String()+"/approve", `{"role":"supervisor"}`))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
		}
		if service.lastRequestID != requestID || service.lastRole != domain.RoleSupervisor {
			t.Errorf("service call = id:%s role:%s", service.lastRequestID, service.lastRole)
		}
		var body joinRequestResponse
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if body.Status != string(domain.JoinRequestStatusApproved) || body.AssignedRole == nil || *body.AssignedRole != "supervisor" {
			t.Errorf("body = %+v", body)
		}
	})

	t.Run("reject", func(t *testing.T) {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/join-requests/"+requestID.String()+"/reject", ""))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
		}
		if service.lastRequestID != requestID {
			t.Errorf("service request id = %s, want %s", service.lastRequestID, requestID)
		}
	})

	t.Run("already reviewed", func(t *testing.T) {
		service.err = repository.ErrJoinRequestReviewed
		t.Cleanup(func() { service.err = nil })
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/join-requests/"+requestID.String()+"/reject", ""))
		if response.Code != http.StatusConflict {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusConflict)
		}
		if body := decodeError(t, response); body.Error.Code != CodeStateConflict {
			t.Errorf("code = %q, want %q", body.Error.Code, CodeStateConflict)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/join-requests/not-a-uuid/reject", ""))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
		}
	})

	t.Run("approval validation error", func(t *testing.T) {
		service.err = &registration.ValidationError{Fields: []registration.FieldError{{Field: "role", Message: "must be one of analyst, supervisor, admin"}}}
		t.Cleanup(func() { service.err = nil })
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/join-requests/"+requestID.String()+"/approve", `{"role":"owner"}`))
		if response.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
		}
	})
}

func TestLoginPendingApproval(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{loginErr: auth.ErrPendingApproval}})
	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(
		`{"organization_slug":"nus","email":"join@example.test","password":"long-enough"}`,
	))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
	if body := decodeError(t, response); body.Error.Code != CodeAccountPending {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeAccountPending)
	}
}

func TestCompleteOnboardingEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	principal := principalWithRoles(domain.RoleAnalyst)

	t.Run("marks completed", func(t *testing.T) {
		authService := &fakeAuthService{
			principal: principal,
			completeOnboardingUser: domain.User{
				ID:                    principal.User.ID,
				OnboardingCompletedAt: &now,
				OnboardingVersion:     domain.CurrentOnboardingVersion,
			},
		}
		router := NewRouter(RouterConfig{Auth: authService})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/me/onboarding/complete", ""))
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
		}
		var body onboardingResponse
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !body.Completed {
			t.Error("onboarding.completed = false, want true")
		}
	})

	t.Run("not found", func(t *testing.T) {
		router := NewRouter(RouterConfig{Auth: &fakeAuthService{principal: principal, completeOnboardingErr: repository.ErrNotFound}})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/me/onboarding/complete", ""))
		if response.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusNotFound)
		}
	})

	t.Run("api key forbidden", func(t *testing.T) {
		apiKeyPrincipal := principalWithRoles(domain.RoleAnalyst)
		apiKeyPrincipal.APIKey = &domain.APIKey{ID: uuid.New()}
		router := NewRouter(RouterConfig{Auth: &fakeAuthService{principal: apiKeyPrincipal}})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/me/onboarding/complete", ""))
		if response.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		router := NewRouter(RouterConfig{Auth: &fakeAuthService{principal: principal, completeOnboardingErr: errors.New("boom")}})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/me/onboarding/complete", ""))
		if response.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
		}
	})
}

func rolePointer(role domain.RoleName) *domain.RoleName {
	return &role
}
