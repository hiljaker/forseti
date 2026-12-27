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

	"github.com/hiljaker/forsetti/internal/audit"
	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeAPIKeyService struct {
	keys      []domain.APIKey
	created   domain.APIKey
	token     string
	err       error
	principal auth.Principal
	authErr   error

	lastTenant repository.Tenant
	lastAudit  auth.AuditInfo
	lastInput  auth.CreateAPIKeyInput
	lastID     uuid.UUID
}

func (f *fakeAPIKeyService) CreateAPIKey(_ context.Context, tenant repository.Tenant, audit auth.AuditInfo, input auth.CreateAPIKeyInput) (domain.APIKey, string, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastInput = input
	return f.created, f.token, f.err
}

func (f *fakeAPIKeyService) ListAPIKeys(_ context.Context, tenant repository.Tenant) ([]domain.APIKey, error) {
	f.lastTenant = tenant
	return f.keys, f.err
}

func (f *fakeAPIKeyService) RevokeAPIKey(_ context.Context, tenant repository.Tenant, audit auth.AuditInfo, keyID uuid.UUID) (domain.APIKey, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastID = keyID
	return f.created, f.err
}

func (f *fakeAPIKeyService) AuthenticateAPIKey(context.Context, string) (auth.Principal, error) {
	return f.principal, f.authErr
}

func TestAPIKeyPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keyID := uuid.New()
	service := &fakeAPIKeyService{
		keys:    []domain.APIKey{{ID: keyID, Name: "worker", Role: domain.RoleAdmin, Status: domain.APIKeyStatusActive}},
		created: domain.APIKey{ID: keyID, Name: "worker", Role: domain.RoleAdmin, Status: domain.APIKeyStatusActive},
		token:   "fsk_token",
	}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst cannot list", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/api-keys", wantStatus: http.StatusForbidden},
		{name: "supervisor cannot create", role: domain.RoleSupervisor, method: http.MethodPost, path: "/v1/api-keys", body: `{"name":"worker","role":"analyst"}`, wantStatus: http.StatusForbidden},
		{name: "admin can list", role: domain.RoleAdmin, method: http.MethodGet, path: "/v1/api-keys", wantStatus: http.StatusOK},
		{name: "admin can create", role: domain.RoleAdmin, method: http.MethodPost, path: "/v1/api-keys", body: `{"name":"worker","role":"analyst"}`, wantStatus: http.StatusCreated},
		{name: "admin can revoke", role: domain.RoleAdmin, method: http.MethodPost, path: "/v1/api-keys/" + keyID.String() + "/revoke", wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:    &fakeAuthService{principal: principalWithRoles(test.role)},
				APIKeys: service,
			})
			request := authenticatedRequest(test.method, test.path, test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestAPIKeyCreateResponseHidesMetadata(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keyID := uuid.New()
	service := &fakeAPIKeyService{
		created: domain.APIKey{
			ID:        keyID,
			Name:      "worker",
			Role:      domain.RoleAnalyst,
			KeyHash:   "secret-hash",
			Status:    domain.APIKeyStatusActive,
			CreatedAt: time.Now().UTC(),
		},
		token: "fsk_plaintext",
	}
	router := NewRouter(RouterConfig{
		Auth:    &fakeAuthService{principal: principalWithRoles(domain.RoleAdmin)},
		APIKeys: service,
	})

	request := authenticatedRequest(http.MethodPost, "/v1/api-keys", `{"name":"worker","role":"analyst"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "secret-hash") {
		t.Fatal("response contains key hash")
	}
	var body apiKeyCreateResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Key != "fsk_plaintext" {
		t.Errorf("key = %q, want fsk_plaintext", body.Key)
	}
}

func TestAPIKeyBearerAuthentication(t *testing.T) {
	gin.SetMode(gin.TestMode)
	keyID := uuid.New()
	apiKey := domain.APIKey{ID: keyID, Name: "worker", Role: domain.RoleAnalyst, Status: domain.APIKeyStatusActive}
	service := &fakeAPIKeyService{
		principal: auth.Principal{
			Organization: domain.Organization{ID: uuid.New(), Slug: "nus", Name: "Nusantara Demo"},
			Roles:        []domain.Role{{Name: domain.RoleAnalyst}},
			APIKey:       &apiKey,
		},
	}
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{}, APIKeys: service})

	request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	request.Header.Set("Authorization", "Bearer fsk_token")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}
	var body struct {
		AuthType string `json:"auth_type"`
		APIKey   struct {
			ID uuid.UUID `json:"id"`
		} `json:"api_key"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.AuthType != "api_key" || body.APIKey.ID != keyID {
		t.Errorf("body = %+v, want api_key %s", body, keyID)
	}
}

func TestAPIKeyBearerRejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeAPIKeyService{authErr: auth.ErrUnauthorized}
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{}, APIKeys: service})

	request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	request.Header.Set("Authorization", "Bearer fsk_invalid")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if response.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("WWW-Authenticate = %q, want Bearer", response.Header().Get("WWW-Authenticate"))
	}
}

func TestSessionWinsOverBearer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := principalWithRoles(domain.RoleSupervisor)
	router := NewRouter(RouterConfig{
		Auth: &fakeAuthService{principal: principal},
		APIKeys: &fakeAPIKeyService{
			principal: auth.Principal{
				Organization: domain.Organization{ID: uuid.New(), Slug: "api"},
				Roles:        []domain.Role{{Name: domain.RoleAdmin}},
			},
		},
	})

	request := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-token"})
	request.Header.Set("Authorization", "Bearer fsk_token")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var body authResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.AuthType != "session" {
		t.Errorf("auth_type = %q, want session", body.AuthType)
	}
}

type fakeAuditService struct {
	result audit.Result
	err    error
	tenant repository.Tenant
	filter audit.Filter
}

func (f *fakeAuditService) List(_ context.Context, tenant repository.Tenant, filter audit.Filter) (audit.Result, error) {
	f.tenant = tenant
	f.filter = filter
	return f.result, f.err
}

func TestAuditEndpointPermissionsAndFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	eventID := uuid.New()
	entityID := uuid.New()
	actorID := uuid.New()
	service := &fakeAuditService{result: audit.Result{
		Events: []domain.AuditEvent{{
			ID:         eventID,
			ActorType:  domain.AuditActorUser,
			ActorID:    &actorID,
			Action:     "api_key.create",
			EntityType: "api_key",
			EntityID:   entityID,
			CreatedAt:  time.Now().UTC(),
		}},
		NextCursor: "next",
	}}

	for _, role := range []domain.RoleName{domain.RoleAnalyst, domain.RoleSupervisor, domain.RoleAdmin} {
		t.Run(string(role), func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:  &fakeAuthService{principal: principalWithRoles(role)},
				Audit: service,
			})
			request := authenticatedRequest(http.MethodGet, "/v1/audit-events?entity_type=api_key&entity_id="+entityID.String()+"&actor_id="+actorID.String()+"&action=api_key.create&from=2026-12-01&to=2026-12-31&limit=10", "")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
			}
			if service.filter.EntityType != "api_key" || service.filter.EntityID == nil || *service.filter.EntityID != entityID {
				t.Errorf("filter = %+v", service.filter)
			}
			if service.filter.Limit != 10 {
				t.Errorf("limit = %d, want 10", service.filter.Limit)
			}
			if service.filter.To == nil || service.filter.To.Hour() != 23 {
				t.Errorf("to = %v, want end of day", service.filter.To)
			}

			var body struct {
				Data       []auditEventResponse `json:"data"`
				NextCursor string               `json:"next_cursor"`
			}
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if len(body.Data) != 1 || body.Data[0].ID != eventID {
				t.Errorf("data = %+v", body.Data)
			}
			if body.NextCursor != "next" {
				t.Errorf("next_cursor = %q, want next", body.NextCursor)
			}
		})
	}
}

func TestAuditEndpointValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeAuditService{}
	router := NewRouter(RouterConfig{
		Auth:  &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Audit: service,
	})

	request := authenticatedRequest(http.MethodGet, "/v1/audit-events?entity_id=not-a-uuid&limit=abc", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusBadRequest, response.Body.String())
	}
	var body ErrorResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != CodeValidation {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeValidation)
	}
	if len(body.Error.FieldErrors) != 2 {
		t.Errorf("field errors = %d, want 2", len(body.Error.FieldErrors))
	}
}

func TestAuditServiceError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeAuditService{err: errors.New("boom")}
	router := NewRouter(RouterConfig{
		Auth:  &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Audit: service,
	})

	request := authenticatedRequest(http.MethodGet, "/v1/audit-events", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
}
