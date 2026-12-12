package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/configuration"
	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository"
)

type fakeConfigurationService struct {
	feeSchedules    []domain.FeeSchedule
	reservePolicies []domain.ReservePolicy
	expectedWindows []domain.ExpectedWindow
	matchingRules   []domain.MatchingRule
	feeSchedule     domain.FeeSchedule
	reservePolicy   domain.ReservePolicy
	expectedWindow  domain.ExpectedWindow
	matchingRule    domain.MatchingRule
	err             error

	lastFeeCreate     repository.CreateFeeScheduleParams
	lastFeeInput      configuration.CreateFeeScheduleInput
	lastFeeUpdate     configuration.UpdateFeeScheduleInput
	lastReserveInput  configuration.CreateReservePolicyInput
	lastReserveUpdate configuration.UpdateReservePolicyInput
	lastWindowInput   configuration.CreateExpectedWindowInput
	lastWindowUpdate  configuration.UpdateExpectedWindowInput
	lastRuleInput     configuration.CreateMatchingRuleInput
	lastRuleUpdate    configuration.UpdateMatchingRuleInput
}

func (f *fakeConfigurationService) ListFeeSchedules(context.Context, repository.Tenant, uuid.UUID) ([]domain.FeeSchedule, error) {
	return f.feeSchedules, f.err
}

func (f *fakeConfigurationService) GetFeeSchedule(context.Context, repository.Tenant, uuid.UUID) (domain.FeeSchedule, error) {
	return f.feeSchedule, f.err
}

func (f *fakeConfigurationService) CreateFeeSchedule(_ context.Context, _ repository.Tenant, _ configuration.AuditInfo, _ uuid.UUID, input configuration.CreateFeeScheduleInput) (domain.FeeSchedule, error) {
	f.lastFeeInput = input
	return f.feeSchedule, f.err
}

func (f *fakeConfigurationService) UpdateFeeSchedule(_ context.Context, _ repository.Tenant, _ configuration.AuditInfo, _ uuid.UUID, input configuration.UpdateFeeScheduleInput) (domain.FeeSchedule, error) {
	f.lastFeeUpdate = input
	return f.feeSchedule, f.err
}

func (f *fakeConfigurationService) ListReservePolicies(context.Context, repository.Tenant, uuid.UUID) ([]domain.ReservePolicy, error) {
	return f.reservePolicies, f.err
}

func (f *fakeConfigurationService) GetReservePolicy(context.Context, repository.Tenant, uuid.UUID) (domain.ReservePolicy, error) {
	return f.reservePolicy, f.err
}

func (f *fakeConfigurationService) CreateReservePolicy(_ context.Context, _ repository.Tenant, _ configuration.AuditInfo, _ uuid.UUID, input configuration.CreateReservePolicyInput) (domain.ReservePolicy, error) {
	f.lastReserveInput = input
	return f.reservePolicy, f.err
}

func (f *fakeConfigurationService) UpdateReservePolicy(_ context.Context, _ repository.Tenant, _ configuration.AuditInfo, _ uuid.UUID, input configuration.UpdateReservePolicyInput) (domain.ReservePolicy, error) {
	f.lastReserveUpdate = input
	return f.reservePolicy, f.err
}

func TestFeeSchedulePermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	feeID := uuid.New()
	service := &fakeConfigurationService{
		feeSchedules: []domain.FeeSchedule{{ID: feeID, ProviderAccountID: providerID, Version: 1, Percentage: "0.0250", Status: domain.ConfigStatusActive}},
		feeSchedule:  domain.FeeSchedule{ID: feeID, ProviderAccountID: providerID, Version: 1, Percentage: "0.0250", Status: domain.ConfigStatusActive},
	}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst can list", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/provider-accounts/" + providerID.String() + "/fee-schedules", wantStatus: http.StatusOK},
		{name: "analyst cannot create", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/provider-accounts/" + providerID.String() + "/fee-schedules", body: `{"percentage":0.025,"effective_from":"2026-12-12"}`, wantStatus: http.StatusForbidden},
		{name: "supervisor cannot create", role: domain.RoleSupervisor, method: http.MethodPost, path: "/v1/provider-accounts/" + providerID.String() + "/fee-schedules", body: `{"percentage":0.025,"effective_from":"2026-12-12"}`, wantStatus: http.StatusForbidden},
		{name: "admin can create", role: domain.RoleAdmin, method: http.MethodPost, path: "/v1/provider-accounts/" + providerID.String() + "/fee-schedules", body: `{"percentage":0.025,"effective_from":"2026-12-12"}`, wantStatus: http.StatusCreated},
		{name: "admin can patch", role: domain.RoleAdmin, method: http.MethodPatch, path: "/v1/fee-schedules/" + feeID.String(), body: `{"status":"inactive"}`, wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:          &fakeAuthService{principal: principalWithRoles(test.role)},
				Configuration: service,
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

func TestFeeScheduleImmutableConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeConfigurationService{err: configuration.ErrImmutable}
	router := NewRouter(RouterConfig{
		Auth:          &fakeAuthService{principal: principalWithRoles(domain.RoleAdmin)},
		Configuration: service,
	})

	request := authenticatedRequest(http.MethodPatch, "/v1/fee-schedules/"+uuid.NewString(), `{"percentage":0.05}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusConflict, response.Body.String())
	}
	var body ErrorResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != CodeStateConflict {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeStateConflict)
	}
}

func TestReservePolicyCreateDefaults(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeConfigurationService{
		reservePolicy: domain.ReservePolicy{ID: uuid.New(), ProviderAccountID: providerID, Version: 1, Rate: "0.0500", Status: domain.ConfigStatusActive},
	}
	router := NewRouter(RouterConfig{
		Auth:          &fakeAuthService{principal: principalWithRoles(domain.RoleAdmin)},
		Configuration: service,
	})

	request := authenticatedRequest(http.MethodPost, "/v1/provider-accounts/"+providerID.String()+"/reserve-policies", `{"rate":0.05,"effective_from":"2026-12-12"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if service.lastReserveInput.Rate != "0.05" {
		t.Errorf("Rate = %q, want 0.05", service.lastReserveInput.Rate)
	}
}

func TestConfigurationValidationError(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeConfigurationService{
		err: &configuration.ValidationError{Fields: []configuration.FieldError{{Field: "percentage", Message: "invalid"}}},
	}
	router := NewRouter(RouterConfig{
		Auth:          &fakeAuthService{principal: principalWithRoles(domain.RoleAdmin)},
		Configuration: service,
	})

	request := authenticatedRequest(http.MethodPost, "/v1/provider-accounts/"+uuid.NewString()+"/fee-schedules", `{"percentage":2,"effective_from":"2026-12-12"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusBadRequest, response.Body.String())
	}
	var body ErrorResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Error.FieldErrors) != 1 || body.Error.FieldErrors[0].Field != "percentage" {
		t.Errorf("field errors = %+v", body.Error.FieldErrors)
	}
}

func TestConfigurationResponseShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeConfigurationService{
		feeSchedules: []domain.FeeSchedule{{
			ID:                uuid.New(),
			ProviderAccountID: providerID,
			Version:           1,
			Percentage:        "0.0250",
			VATRate:           "0.1100",
			WithholdingRate:   "0.0000",
			WithholdingBasis:  domain.WithholdingBasisGross,
			EffectiveFrom:     time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
			Status:            domain.ConfigStatusActive,
			CreatedAt:         time.Now().UTC(),
		}},
	}
	router := NewRouter(RouterConfig{
		Auth:          &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Configuration: service,
	})

	request := authenticatedRequest(http.MethodGet, "/v1/provider-accounts/"+providerID.String()+"/fee-schedules", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	var body struct {
		Data []feeScheduleResponse `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || string(body.Data[0].Percentage) != "0.0250" {
		t.Errorf("data = %+v", body.Data)
	}
}

func (f *fakeConfigurationService) ListExpectedWindows(context.Context, repository.Tenant, *uuid.UUID, string) ([]domain.ExpectedWindow, error) {
	return f.expectedWindows, f.err
}

func (f *fakeConfigurationService) CreateExpectedWindow(_ context.Context, _ repository.Tenant, _ configuration.AuditInfo, input configuration.CreateExpectedWindowInput) (domain.ExpectedWindow, error) {
	f.lastWindowInput = input
	return f.expectedWindow, f.err
}

func (f *fakeConfigurationService) UpdateExpectedWindow(_ context.Context, _ repository.Tenant, _ configuration.AuditInfo, _ uuid.UUID, input configuration.UpdateExpectedWindowInput) (domain.ExpectedWindow, error) {
	f.lastWindowUpdate = input
	return f.expectedWindow, f.err
}

func (f *fakeConfigurationService) ListMatchingRules(context.Context, repository.Tenant, string) ([]domain.MatchingRule, error) {
	return f.matchingRules, f.err
}

func (f *fakeConfigurationService) CreateMatchingRule(_ context.Context, _ repository.Tenant, _ configuration.AuditInfo, input configuration.CreateMatchingRuleInput) (domain.MatchingRule, error) {
	f.lastRuleInput = input
	return f.matchingRule, f.err
}

func (f *fakeConfigurationService) UpdateMatchingRule(_ context.Context, _ repository.Tenant, _ configuration.AuditInfo, _ uuid.UUID, input configuration.UpdateMatchingRuleInput) (domain.MatchingRule, error) {
	f.lastRuleUpdate = input
	return f.matchingRule, f.err
}

func TestWindowAndRulePermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	windowID := uuid.New()
	ruleID := uuid.New()
	service := &fakeConfigurationService{
		expectedWindows: []domain.ExpectedWindow{{ID: windowID, ProviderAccountID: providerID, PaymentMethod: "va", Version: 1, WindowDays: 2, Status: domain.ConfigStatusActive}},
		expectedWindow:  domain.ExpectedWindow{ID: windowID, ProviderAccountID: providerID, PaymentMethod: "va", Version: 1, WindowDays: 2, Status: domain.ConfigStatusActive},
		matchingRules:   []domain.MatchingRule{{ID: ruleID, Layer: domain.RuleLayerPayment, Name: "reference", Priority: 1, Version: 1, MatchType: domain.MatchTypeExact, Status: domain.ConfigStatusActive}},
		matchingRule:    domain.MatchingRule{ID: ruleID, Layer: domain.RuleLayerPayment, Name: "reference", Priority: 1, Version: 1, MatchType: domain.MatchTypeExact, Status: domain.ConfigStatusActive},
	}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst can list windows", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/expected-windows", wantStatus: http.StatusOK},
		{name: "analyst cannot create window", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/expected-windows", body: `{"provider_account_id":"` + providerID.String() + `","payment_method":"va","window_days":2,"effective_from":"2026-12-12"}`, wantStatus: http.StatusForbidden},
		{name: "supervisor can create window", role: domain.RoleSupervisor, method: http.MethodPost, path: "/v1/expected-windows", body: `{"provider_account_id":"` + providerID.String() + `","payment_method":"va","window_days":2,"effective_from":"2026-12-12"}`, wantStatus: http.StatusCreated},
		{name: "supervisor can patch window", role: domain.RoleSupervisor, method: http.MethodPatch, path: "/v1/expected-windows/" + windowID.String(), body: `{"status":"inactive"}`, wantStatus: http.StatusOK},
		{name: "analyst can list rules", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/rules", wantStatus: http.StatusOK},
		{name: "analyst cannot create rule", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/rules", body: `{"layer":"payment","name":"reference","priority":1,"match_type":"exact"}`, wantStatus: http.StatusForbidden},
		{name: "supervisor can create rule", role: domain.RoleSupervisor, method: http.MethodPost, path: "/v1/rules", body: `{"layer":"payment","name":"reference","priority":1,"match_type":"exact"}`, wantStatus: http.StatusCreated},
		{name: "admin can patch rule", role: domain.RoleAdmin, method: http.MethodPatch, path: "/v1/rules/" + ruleID.String(), body: `{"status":"inactive"}`, wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:          &fakeAuthService{principal: principalWithRoles(test.role)},
				Configuration: service,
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

func TestReservePolicyPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	policyID := uuid.New()
	service := &fakeConfigurationService{
		reservePolicies: []domain.ReservePolicy{{ID: policyID, ProviderAccountID: providerID, Version: 1, Rate: "0.0500", Status: domain.ConfigStatusActive}},
		reservePolicy:   domain.ReservePolicy{ID: policyID, ProviderAccountID: providerID, Version: 1, Rate: "0.0500", Status: domain.ConfigStatusActive},
	}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst can list", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/provider-accounts/" + providerID.String() + "/reserve-policies", wantStatus: http.StatusOK},
		{name: "analyst cannot create", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/provider-accounts/" + providerID.String() + "/reserve-policies", body: `{"rate":0.05,"effective_from":"2026-12-12"}`, wantStatus: http.StatusForbidden},
		{name: "supervisor cannot create", role: domain.RoleSupervisor, method: http.MethodPost, path: "/v1/provider-accounts/" + providerID.String() + "/reserve-policies", body: `{"rate":0.05,"effective_from":"2026-12-12"}`, wantStatus: http.StatusForbidden},
		{name: "admin can create", role: domain.RoleAdmin, method: http.MethodPost, path: "/v1/provider-accounts/" + providerID.String() + "/reserve-policies", body: `{"rate":0.05,"effective_from":"2026-12-12"}`, wantStatus: http.StatusCreated},
		{name: "admin can patch", role: domain.RoleAdmin, method: http.MethodPatch, path: "/v1/reserve-policies/" + policyID.String(), body: `{"status":"inactive"}`, wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:          &fakeAuthService{principal: principalWithRoles(test.role)},
				Configuration: service,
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

func TestConfigurationContractResponses(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeConfigurationService{
		reservePolicies: []domain.ReservePolicy{{
			ID:                   uuid.New(),
			ProviderAccountID:    providerID,
			Version:              2,
			Basis:                domain.ReserveBasisGross,
			Rate:                 "0.0500",
			ReleaseDelayDays:     90,
			ReleaseFrequency:     domain.ReleaseFrequencyMonthly,
			MinimumBalanceMinor:  0,
			AllowedNegativeMinor: 1000,
			EarlyReleaseOnRefund: false,
			EffectiveFrom:        time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
			Status:               domain.ConfigStatusActive,
			CreatedAt:            time.Now().UTC(),
		}},
		expectedWindows: []domain.ExpectedWindow{{
			ID:                uuid.New(),
			ProviderAccountID: providerID,
			PaymentMethod:     "va",
			Version:           1,
			WindowDays:        2,
			EffectiveFrom:     time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
			Status:            domain.ConfigStatusActive,
			CreatedAt:         time.Now().UTC(),
		}},
		matchingRules: []domain.MatchingRule{{
			ID:             uuid.New(),
			Layer:          domain.RuleLayerPayment,
			Name:           "reference",
			Priority:       1,
			Version:        1,
			Conditions:     []byte(`[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]`),
			MatchType:      domain.MatchTypeExact,
			ToleranceMinor: 0,
			Status:         domain.ConfigStatusActive,
			CreatedAt:      time.Now().UTC(),
		}},
	}
	router := NewRouter(RouterConfig{
		Auth:          &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Configuration: service,
	})

	t.Run("reserve policy", func(t *testing.T) {
		request := authenticatedRequest(http.MethodGet, "/v1/provider-accounts/"+providerID.String()+"/reserve-policies", "")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d; body=%s", response.Code, response.Body.String())
		}
		var body struct {
			Data []reservePolicyResponse `json:"data"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(body.Data) != 1 || string(body.Data[0].Rate) != "0.0500" || body.Data[0].ReleaseDelayDays != 90 {
			t.Errorf("data = %+v", body.Data)
		}
	})

	t.Run("expected window", func(t *testing.T) {
		request := authenticatedRequest(http.MethodGet, "/v1/expected-windows?provider_account_id="+providerID.String()+"&payment_method=va", "")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d; body=%s", response.Code, response.Body.String())
		}
		var body struct {
			Data []expectedWindowResponse `json:"data"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(body.Data) != 1 || body.Data[0].PaymentMethod != "va" || body.Data[0].WindowDays != 2 {
			t.Errorf("data = %+v", body.Data)
		}
	})

	t.Run("matching rule", func(t *testing.T) {
		request := authenticatedRequest(http.MethodGet, "/v1/rules?layer=payment", "")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d; body=%s", response.Code, response.Body.String())
		}
		var body struct {
			Data []matchingRuleResponse `json:"data"`
		}
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(body.Data) != 1 || body.Data[0].Layer != "payment" || string(body.Data[0].Conditions) == "" {
			t.Errorf("data = %+v", body.Data)
		}
	})
}

func TestConfigurationErrorContract(t *testing.T) {
	gin.SetMode(gin.TestMode)
	id := uuid.NewString()

	tests := []struct {
		name       string
		err        error
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{
			name:       "validation",
			err:        &configuration.ValidationError{Fields: []configuration.FieldError{{Field: "rate", Message: "invalid"}}},
			method:     http.MethodPatch,
			path:       "/v1/reserve-policies/" + id,
			body:       `{"status":"inactive"}`,
			wantStatus: http.StatusBadRequest,
			wantCode:   CodeValidation,
		},
		{
			name:       "not found",
			err:        repository.ErrNotFound,
			method:     http.MethodPatch,
			path:       "/v1/rules/" + id,
			body:       `{"status":"inactive"}`,
			wantStatus: http.StatusNotFound,
			wantCode:   CodeNotFound,
		},
		{
			name:       "duplicate",
			err:        repository.ErrConflict,
			method:     http.MethodPost,
			path:       "/v1/expected-windows",
			body:       `{"provider_account_id":"` + id + `","payment_method":"va","window_days":2,"effective_from":"2026-12-12"}`,
			wantStatus: http.StatusConflict,
			wantCode:   CodeDuplicate,
		},
		{
			name:       "internal",
			err:        errors.New("boom"),
			method:     http.MethodGet,
			path:       "/v1/rules",
			wantStatus: http.StatusInternalServerError,
			wantCode:   CodeInternal,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeConfigurationService{err: test.err}
			router := NewRouter(RouterConfig{
				Auth:          &fakeAuthService{principal: principalWithRoles(domain.RoleAdmin)},
				Configuration: service,
			})
			request := authenticatedRequest(test.method, test.path, test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			var body ErrorResponse
			if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Error.Code != test.wantCode {
				t.Errorf("code = %q, want %q", body.Error.Code, test.wantCode)
			}
			if body.Error.RequestID == "" {
				t.Error("request_id is empty")
			}
		})
	}
}
