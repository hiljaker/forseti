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

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/ingestion"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeExpectedPaymentService struct {
	result     ingestion.ExpectedPaymentResult
	err        error
	lastKey    string
	lastInput  ingestion.CreateExpectedPaymentInput
	lastAudit  ingestion.AuditInfo
	lastTenant repository.Tenant
}

func (f *fakeExpectedPaymentService) CreateExpectedPayment(_ context.Context, tenant repository.Tenant, audit ingestion.AuditInfo, key string, input ingestion.CreateExpectedPaymentInput) (ingestion.ExpectedPaymentResult, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastKey = key
	f.lastInput = input
	return f.result, f.err
}

func TestExpectedPaymentPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := `{"provider_account_id":"` + uuid.NewString() + `","expected_amount_minor":1000,"currency":"IDR","due_at":"2026-12-12T00:00:00Z"}`
	service := &fakeExpectedPaymentService{result: ingestion.ExpectedPaymentResult{Status: http.StatusCreated, Body: []byte(`{"id":"exp_1"}`)}}

	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "analyst can create", role: domain.RoleAnalyst, wantStatus: http.StatusCreated},
		{name: "supervisor can create", role: domain.RoleSupervisor, wantStatus: http.StatusCreated},
		{name: "admin cannot create", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:             &fakeAuthService{principal: principalWithRoles(test.role)},
				ExpectedPayments: service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/expected-payments", body)
			request.Header.Set("Idempotency-Key", "key-1")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestExpectedPaymentRequestMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeExpectedPaymentService{result: ingestion.ExpectedPaymentResult{Status: http.StatusCreated, Body: []byte(`{"id":"exp_1"}`)}}
	router := NewRouter(RouterConfig{
		Auth:             &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		ExpectedPayments: service,
	})

	request := authenticatedRequest(http.MethodPost, "/v1/expected-payments", `{
		"provider_account_id":"`+providerID.String()+`",
		"merchant_order_ref":"ORD-1",
		"expected_amount_minor":1000000,
		"currency":"IDR",
		"due_at":"2026-12-12T00:00:00Z"
	}`)
	request.Header.Set("Idempotency-Key", "key-1")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if service.lastKey != "key-1" {
		t.Errorf("key = %q", service.lastKey)
	}
	if service.lastInput.ProviderAccountID != providerID.String() {
		t.Errorf("provider = %q", service.lastInput.ProviderAccountID)
	}
	if service.lastInput.ExpectedAmountMinor != 1000000 {
		t.Errorf("amount = %d", service.lastInput.ExpectedAmountMinor)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser {
		t.Errorf("audit actor = %q", service.lastAudit.ActorType)
	}
}

func TestExpectedPaymentReplay(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeExpectedPaymentService{result: ingestion.ExpectedPaymentResult{
		Status:   http.StatusCreated,
		Body:     []byte(`{"id":"exp_1","status":"open"}`),
		Replayed: true,
	}}
	router := NewRouter(RouterConfig{
		Auth:             &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		ExpectedPayments: service,
	})

	request := authenticatedRequest(http.MethodPost, "/v1/expected-payments", `{"provider_account_id":"`+uuid.NewString()+`","expected_amount_minor":1000,"currency":"IDR","due_at":"2026-12-12T00:00:00Z"}`)
	request.Header.Set("Idempotency-Key", "key-1")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusCreated)
	}
	if !strings.Contains(response.Body.String(), "exp_1") {
		t.Errorf("body = %s", response.Body.String())
	}
}

func TestExpectedPaymentErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := `{"provider_account_id":"` + uuid.NewString() + `","expected_amount_minor":1000,"currency":"IDR","due_at":"2026-12-12T00:00:00Z"}`

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "validation", err: &ingestion.ValidationError{Fields: []ingestion.FieldError{{Field: "currency", Message: "bad"}}}, wantStatus: http.StatusBadRequest, wantCode: CodeValidation},
		{name: "idempotency conflict", err: ingestion.ErrIdempotencyConflict, wantStatus: http.StatusConflict, wantCode: CodeIdempotencyConflict},
		{name: "duplicate", err: repository.ErrConflict, wantStatus: http.StatusConflict, wantCode: CodeDuplicate},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeExpectedPaymentService{err: test.err}
			router := NewRouter(RouterConfig{
				Auth:             &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
				ExpectedPayments: service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/expected-payments", body)
			request.Header.Set("Idempotency-Key", "key-1")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			var errorBody ErrorResponse
			if err := json.NewDecoder(response.Body).Decode(&errorBody); err != nil {
				t.Fatalf("decode error: %v", err)
			}
			if errorBody.Error.Code != test.wantCode {
				t.Errorf("code = %q, want %q", errorBody.Error.Code, test.wantCode)
			}
		})
	}
}

func TestExpectedPaymentInvalidJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeExpectedPaymentService{}
	router := NewRouter(RouterConfig{
		Auth:             &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		ExpectedPayments: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/expected-payments", `{`)
	request.Header.Set("Idempotency-Key", "key-1")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}
