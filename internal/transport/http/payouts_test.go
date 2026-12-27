package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/payout"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakePayoutService struct {
	createResult payout.CreatePayoutResult
	payout       domain.Payout
	payouts      []domain.Payout
	allocations  []domain.PayoutAllocation
	allocateRes  repository.AllocatePayoutResult
	err          error

	lastCreate   payout.CreatePayoutInput
	lastKey      string
	lastAudit    payout.AuditInfo
	lastList     payout.ListPayoutsInput
	lastStatus   payout.UpdateStatusInput
	lastStatusID uuid.UUID
	lastAllocate payout.AllocateInput
	lastAllocID  uuid.UUID
	lastReturn   payout.ReturnInput
	lastReturnID uuid.UUID
	returnRes    payout.ReturnResult
}

func (f *fakePayoutService) CreatePayout(_ context.Context, _ repository.Tenant, audit payout.AuditInfo, idempotencyKey string, input payout.CreatePayoutInput) (payout.CreatePayoutResult, error) {
	f.lastAudit = audit
	f.lastKey = idempotencyKey
	f.lastCreate = input
	return f.createResult, f.err
}

func (f *fakePayoutService) GetPayout(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.Payout, error) {
	return f.payout, f.err
}

func (f *fakePayoutService) GetPayoutDetail(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.Payout, []domain.PayoutAllocation, error) {
	return f.payout, f.allocations, f.err
}

func (f *fakePayoutService) ListPayouts(_ context.Context, _ repository.Tenant, input payout.ListPayoutsInput) ([]domain.Payout, error) {
	f.lastList = input
	return f.payouts, f.err
}

func (f *fakePayoutService) UpdateStatus(_ context.Context, _ repository.Tenant, audit payout.AuditInfo, id uuid.UUID, input payout.UpdateStatusInput) (domain.Payout, error) {
	f.lastAudit = audit
	f.lastStatusID = id
	f.lastStatus = input
	return f.payout, f.err
}

func (f *fakePayoutService) Allocate(_ context.Context, _ repository.Tenant, audit payout.AuditInfo, id uuid.UUID, input payout.AllocateInput) (repository.AllocatePayoutResult, error) {
	f.lastAudit = audit
	f.lastAllocID = id
	f.lastAllocate = input
	return f.allocateRes, f.err
}

func (f *fakePayoutService) ReturnPayout(_ context.Context, _ repository.Tenant, audit payout.AuditInfo, id uuid.UUID, idempotencyKey string, input payout.ReturnInput) (payout.ReturnResult, error) {
	f.lastAudit = audit
	f.lastReturnID = id
	f.lastKey = idempotencyKey
	f.lastReturn = input
	return f.returnRes, f.err
}

func TestCreatePayoutEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{"id":"0190f000-0000-7000-8000-000000000001"}`)
	service := &fakePayoutService{createResult: payout.CreatePayoutResult{Status: 201, Body: body}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Payout: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/payouts", `{
		"provider_account_id": "0190f000-0000-7000-8000-000000000010",
		"bank_account_id": "0190f000-0000-7000-8000-000000000011",
		"settlement_batch_id": "0190f000-0000-7000-8000-000000000012",
		"payout_ref": "PO-1",
		"currency": "IDR",
		"occurred_at": "2026-01-31T00:00:00Z",
		"source": "report"
	}`)
	request.Header.Set("Idempotency-Key", "payout-key-1")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	if response.Body.String() != string(body) {
		t.Errorf("body = %s, want %s", response.Body.String(), body)
	}
	if service.lastKey != "payout-key-1" {
		t.Errorf("idempotency key = %q", service.lastKey)
	}
	if service.lastCreate.PayoutRef != "PO-1" || service.lastCreate.SettlementBatchID == "" {
		t.Errorf("input = %+v", service.lastCreate)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser {
		t.Errorf("audit actor = %q", service.lastAudit.ActorType)
	}
}

func TestCreatePayoutNegativePayable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Payout: &fakePayoutService{err: payout.ErrNegativePayable},
	})
	request := authenticatedRequest(http.MethodPost, "/v1/payouts", `{
		"provider_account_id": "0190f000-0000-7000-8000-000000000010",
		"bank_account_id": "0190f000-0000-7000-8000-000000000011",
		"payout_ref": "PO-1",
		"amount_minor": 1000,
		"currency": "IDR",
		"occurred_at": "2026-01-31T00:00:00Z"
	}`)
	request.Header.Set("Idempotency-Key", "payout-key-neg")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422; body=%s", response.Code, response.Body.String())
	}
}

func TestCreatePayoutValidationAndPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakePayoutService{err: &payout.ValidationError{Fields: []payout.FieldError{{Field: "payout_ref", Message: "is required"}}}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Payout: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/payouts", `{"provider_account_id":"x"}`)
	request.Header.Set("Idempotency-Key", "payout-key-2")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.Code)
	}

	adminRouter := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAdmin)},
		Payout: service,
	})
	request = authenticatedRequest(http.MethodPost, "/v1/payouts", `{}`)
	request.Header.Set("Idempotency-Key", "payout-key-3")
	response = httptest.NewRecorder()
	adminRouter.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Errorf("admin status = %d, want 400 validation from service", response.Code)
	}
}

func TestListPayoutsFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	bankID := uuid.New()
	service := &fakePayoutService{payouts: []domain.Payout{{
		ID:                     uuid.New(),
		ProviderAccountID:      providerID,
		BankAccountID:          bankID,
		PayoutRef:              "PO-1",
		AmountMinor:            100_000,
		Currency:               "IDR",
		Status:                 domain.PayoutStatusExpected,
		AllocationStatus:       domain.PayoutAllocationAllocated,
		UnallocatedAmountMinor: 0,
		CreatedAt:              time.Now().UTC(),
	}}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Payout: service,
	})
	request := authenticatedRequest(http.MethodGet, "/v1/payouts?provider_account_id="+providerID.String()+"&status=expected&allocation_status=allocated&from=2026-01-01&to=2026-01-31&limit=10", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastList.ProviderAccountID == nil || *service.lastList.ProviderAccountID != providerID {
		t.Error("provider filter not forwarded")
	}
	if service.lastList.Status == nil || *service.lastList.Status != "expected" {
		t.Errorf("status filter = %v", service.lastList.Status)
	}
	if service.lastList.Limit != 10 {
		t.Errorf("limit = %d, want 10", service.lastList.Limit)
	}
	var body struct {
		Data []payout.Response `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].PayoutRef != "PO-1" {
		t.Errorf("data = %+v", body.Data)
	}
}

func TestUpdatePayoutStatusEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payoutID := uuid.New()
	service := &fakePayoutService{payout: domain.Payout{ID: payoutID, Status: domain.PayoutStatusInitiated}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Payout: service,
	})
	request := authenticatedRequest(http.MethodPatch, "/v1/payouts/"+payoutID.String()+"/status", `{"status":"initiated","reason":"bank request"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastStatusID != payoutID || service.lastStatus.Status != "initiated" {
		t.Errorf("status input = %+v id=%s", service.lastStatus, service.lastStatusID)
	}

	service.err = repository.ErrInvalidReference
	request = authenticatedRequest(http.MethodPatch, "/v1/payouts/"+payoutID.String()+"/status", `{"status":"paid_out"}`)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", response.Code)
	}
}

func TestAllocatePayoutEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payoutID := uuid.New()
	transactionID := uuid.New()
	service := &fakePayoutService{
		payout: domain.Payout{ID: payoutID, Status: domain.PayoutStatusExpected},
		allocations: []domain.PayoutAllocation{{
			ID:                    uuid.New(),
			PayoutID:              payoutID,
			ProviderTransactionID: &transactionID,
			AmountMinor:           40_000,
			Status:                domain.PayoutAllocationStateActive,
			ActorType:             domain.ActorTypeUser,
			CreatedAt:             time.Now().UTC(),
		}},
	}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Payout: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/payouts/"+payoutID.String()+"/allocate", `{
		"target_type": "provider_transaction",
		"target_id": "`+transactionID.String()+`",
		"amount_minor": 40000,
		"reason": "manual allocation"
	}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastAllocID != payoutID || service.lastAllocate.AmountMinor != 40_000 {
		t.Errorf("allocate input = %+v id=%s", service.lastAllocate, service.lastAllocID)
	}
	var body payout.DetailResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Allocations) != 1 || body.Allocations[0].AmountMinor != 40_000 {
		t.Errorf("allocations = %+v", body.Allocations)
	}
}

func TestReturnPayoutEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	payoutID := uuid.New()
	body := []byte(`{"payout":{"id":"0190f000-0000-7000-8000-000000000001"},"carry_forward_minor":100000}`)
	service := &fakePayoutService{returnRes: payout.ReturnResult{Status: 201, Body: body}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Payout: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/payouts/"+payoutID.String()+"/return", `{
		"amount_minor": 100000,
		"effective_date": "2026-01-31",
		"reason": "bank return"
	}`)
	request.Header.Set("Idempotency-Key", "return-key-1")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	if service.lastReturnID != payoutID || service.lastReturn.AmountMinor != 100_000 || service.lastKey != "return-key-1" {
		t.Errorf("return input = %+v id=%s key=%s", service.lastReturn, service.lastReturnID, service.lastKey)
	}

	service.err = repository.ErrOverAllocation
	request = authenticatedRequest(http.MethodPost, "/v1/payouts/"+payoutID.String()+"/return", `{"amount_minor":1000,"effective_date":"2026-01-31"}`)
	request.Header.Set("Idempotency-Key", "return-key-2")
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409", response.Code)
	}
}
