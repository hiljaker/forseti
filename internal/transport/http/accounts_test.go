package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/accounts"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeAccountService struct {
	providerAccounts []domain.ProviderAccount
	bankAccounts     []domain.BankAccount
	providerAccount  domain.ProviderAccount
	bankAccount      domain.BankAccount
	err              error

	lastTenant         repository.Tenant
	lastAudit          accounts.AuditInfo
	lastCreateProvider accounts.CreateProviderAccountInput
	lastUpdateProvider accounts.UpdateProviderAccountInput
	lastCreateBank     accounts.CreateBankAccountInput
	lastUpdateBank     accounts.UpdateBankAccountInput
}

func (f *fakeAccountService) ListProviderAccounts(ctx context.Context, tenant repository.Tenant) ([]domain.ProviderAccount, error) {
	f.lastTenant = tenant
	return f.providerAccounts, f.err
}

func (f *fakeAccountService) GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error) {
	f.lastTenant = tenant
	return f.providerAccount, f.err
}

func (f *fakeAccountService) CreateProviderAccount(ctx context.Context, tenant repository.Tenant, audit accounts.AuditInfo, input accounts.CreateProviderAccountInput) (domain.ProviderAccount, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastCreateProvider = input
	return f.providerAccount, f.err
}

func (f *fakeAccountService) UpdateProviderAccount(ctx context.Context, tenant repository.Tenant, audit accounts.AuditInfo, accountID uuid.UUID, input accounts.UpdateProviderAccountInput) (domain.ProviderAccount, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastUpdateProvider = input
	return f.providerAccount, f.err
}

func (f *fakeAccountService) ListBankAccounts(ctx context.Context, tenant repository.Tenant) ([]domain.BankAccount, error) {
	f.lastTenant = tenant
	return f.bankAccounts, f.err
}

func (f *fakeAccountService) GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error) {
	f.lastTenant = tenant
	return f.bankAccount, f.err
}

func (f *fakeAccountService) CreateBankAccount(ctx context.Context, tenant repository.Tenant, audit accounts.AuditInfo, input accounts.CreateBankAccountInput) (domain.BankAccount, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastCreateBank = input
	return f.bankAccount, f.err
}

func (f *fakeAccountService) UpdateBankAccount(ctx context.Context, tenant repository.Tenant, audit accounts.AuditInfo, accountID uuid.UUID, input accounts.UpdateBankAccountInput) (domain.BankAccount, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastUpdateBank = input
	return f.bankAccount, f.err
}

func newAccountsTestRouter(role domain.RoleName, service *fakeAccountService) *gin.Engine {
	authService := &fakeAuthService{principal: principalWithRoles(role)}
	return NewRouter(RouterConfig{Auth: authService, Accounts: service})
}

func authenticatedRequest(method, path, body string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-token"})
	return request
}

func TestProviderAccountPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accountID := uuid.New()
	service := &fakeAccountService{
		providerAccounts: []domain.ProviderAccount{{ID: accountID, ProviderCode: "alpha", Name: "Alpha", Status: domain.ProviderAccountStatusActive}},
		providerAccount:  domain.ProviderAccount{ID: accountID, ProviderCode: "alpha", Name: "Alpha", Status: domain.ProviderAccountStatusActive},
	}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst can list", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/provider-accounts", wantStatus: http.StatusOK},
		{name: "analyst cannot create", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/provider-accounts", body: `{"provider_code":"alpha","name":"Alpha","external_account_ref":"ext-1"}`, wantStatus: http.StatusForbidden},
		{name: "supervisor cannot create", role: domain.RoleSupervisor, method: http.MethodPost, path: "/v1/provider-accounts", body: `{"provider_code":"alpha","name":"Alpha","external_account_ref":"ext-1"}`, wantStatus: http.StatusForbidden},
		{name: "admin can create", role: domain.RoleAdmin, method: http.MethodPost, path: "/v1/provider-accounts", body: `{"provider_code":"alpha","name":"Alpha","external_account_ref":"ext-1"}`, wantStatus: http.StatusCreated},
		{name: "analyst cannot update", role: domain.RoleAnalyst, method: http.MethodPatch, path: "/v1/provider-accounts/" + accountID.String(), body: `{"name":"Updated"}`, wantStatus: http.StatusForbidden},
		{name: "admin can update", role: domain.RoleAdmin, method: http.MethodPatch, path: "/v1/provider-accounts/" + accountID.String(), body: `{"name":"Updated"}`, wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := newAccountsTestRouter(test.role, service)
			request := authenticatedRequest(test.method, test.path, test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestBankAccountPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accountID := uuid.New()
	service := &fakeAccountService{
		bankAccounts: []domain.BankAccount{{ID: accountID, BankName: "Bank", Currency: "IDR", Status: domain.BankAccountStatusActive}},
		bankAccount:  domain.BankAccount{ID: accountID, BankName: "Bank", Currency: "IDR", Status: domain.BankAccountStatusActive},
	}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst can list", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/bank-accounts", wantStatus: http.StatusOK},
		{name: "analyst cannot create", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/bank-accounts", body: `{"bank_name":"Bank","account_number_masked":"****1234","currency":"IDR"}`, wantStatus: http.StatusForbidden},
		{name: "admin can create", role: domain.RoleAdmin, method: http.MethodPost, path: "/v1/bank-accounts", body: `{"bank_name":"Bank","account_number_masked":"****1234","currency":"IDR"}`, wantStatus: http.StatusCreated},
		{name: "admin can update", role: domain.RoleAdmin, method: http.MethodPatch, path: "/v1/bank-accounts/" + accountID.String(), body: `{"status":"inactive"}`, wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := newAccountsTestRouter(test.role, service)
			request := authenticatedRequest(test.method, test.path, test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestCreateProviderAccountPassesAudit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := principalWithRoles(domain.RoleAdmin)
	accountID := uuid.New()
	service := &fakeAccountService{
		providerAccount: domain.ProviderAccount{
			ID:           accountID,
			ProviderCode: "alpha",
			Name:         "Alpha",
			Status:       domain.ProviderAccountStatusActive,
		},
	}
	authService := &fakeAuthService{principal: principal}
	router := NewRouter(RouterConfig{Auth: authService, Accounts: service})

	request := authenticatedRequest(http.MethodPost, "/v1/provider-accounts", `{"provider_code":"alpha","name":"Alpha","external_account_ref":"ext-1"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if service.lastTenant.OrganizationID() != principal.Organization.ID {
		t.Errorf("tenant = %s, want %s", service.lastTenant.OrganizationID(), principal.Organization.ID)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser || service.lastAudit.ActorID == nil || *service.lastAudit.ActorID != principal.User.ID {
		t.Errorf("audit actor = %+v, want user %s", service.lastAudit, principal.User.ID)
	}
	if service.lastAudit.RequestID == "" {
		t.Error("audit request_id is empty")
	}
	if service.lastCreateProvider.ProviderCode != "alpha" || service.lastCreateProvider.ExternalAccountRef != "ext-1" {
		t.Errorf("input = %+v", service.lastCreateProvider)
	}
}

func TestProviderAccountErrorMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name       string
		err        error
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{name: "not found", err: repository.ErrNotFound, method: http.MethodGet, path: "/v1/provider-accounts/" + uuid.NewString(), wantStatus: http.StatusNotFound, wantCode: CodeNotFound},
		{name: "duplicate", err: repository.ErrConflict, method: http.MethodPost, path: "/v1/provider-accounts", body: `{"provider_code":"alpha","name":"Alpha","external_account_ref":"ext-1"}`, wantStatus: http.StatusConflict, wantCode: CodeDuplicate},
		{name: "validation", err: &accounts.ValidationError{Fields: []accounts.FieldError{{Field: "name", Message: "is required"}}}, method: http.MethodPost, path: "/v1/provider-accounts", body: `{"provider_code":"alpha","name":"","external_account_ref":"ext-1"}`, wantStatus: http.StatusBadRequest, wantCode: CodeValidation},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeAccountService{err: test.err}
			router := newAccountsTestRouter(domain.RoleAdmin, service)
			request := authenticatedRequest(test.method, test.path, test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			body := decodeError(t, response)
			if body.Error.Code != test.wantCode {
				t.Errorf("code = %q, want %q", body.Error.Code, test.wantCode)
			}
		})
	}
}

func TestListProviderAccountsResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accountID := uuid.New()
	service := &fakeAccountService{
		providerAccounts: []domain.ProviderAccount{{
			ID:                 accountID,
			ProviderCode:       "alpha",
			Name:               "Alpha",
			ExternalAccountRef: "ext-1",
			Config:             json.RawMessage(`{"endpoint":"https://alpha.example.test"}`),
			Status:             domain.ProviderAccountStatusActive,
		}},
	}
	router := newAccountsTestRouter(domain.RoleAnalyst, service)

	request := authenticatedRequest(http.MethodGet, "/v1/provider-accounts", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}

	var body struct {
		Data []struct {
			ID           uuid.UUID       `json:"id"`
			ProviderCode string          `json:"provider_code"`
			Config       json.RawMessage `json:"config"`
			Status       string          `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != accountID || body.Data[0].ProviderCode != "alpha" {
		t.Errorf("data = %+v", body.Data)
	}
}
