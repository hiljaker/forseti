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
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/reserve"
)

type fakeReserveService struct {
	balances       []domain.ReserveBalance
	movements      []domain.ReserveMovement
	reconciliation repository.ReserveReconciliation
	err            error

	lastBalances  reserve.ListBalancesInput
	lastMovements reserve.ListMovementsInput
	lastReconcile reserve.ReconcileInput
	lastAudit     repository.AuditInfo
}

func (f *fakeReserveService) ListBalances(_ context.Context, _ repository.Tenant, input reserve.ListBalancesInput) ([]domain.ReserveBalance, error) {
	f.lastBalances = input
	return f.balances, f.err
}

func (f *fakeReserveService) ListMovements(_ context.Context, _ repository.Tenant, input reserve.ListMovementsInput) ([]domain.ReserveMovement, error) {
	f.lastMovements = input
	return f.movements, f.err
}

func (f *fakeReserveService) Reconcile(_ context.Context, _ repository.Tenant, audit repository.AuditInfo, input reserve.ReconcileInput) (repository.ReserveReconciliation, error) {
	f.lastReconcile = input
	f.lastAudit = audit
	return f.reconciliation, f.err
}

func TestReserveBalancesEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeReserveService{balances: []domain.ReserveBalance{{
		ProviderAccountID: providerID,
		Currency:          "IDR",
		HoldsMinor:        50_000,
		ApplicationsMinor: 20_000,
		BalanceMinor:      30_000,
	}}}
	router := NewRouter(RouterConfig{
		Auth:    &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Reserve: service,
	})
	request := authenticatedRequest(http.MethodGet, "/v1/reserve-balances?provider_account_id="+providerID.String()+"&currency=IDR&as_of=2026-01-31", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Data []reserveBalanceResponse `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].BalanceMinor != 30_000 || body.Data[0].AsOf != "2026-01-31" {
		t.Errorf("data = %+v", body.Data)
	}
	if service.lastBalances.ProviderAccountID == nil || *service.lastBalances.ProviderAccountID != providerID {
		t.Errorf("provider filter = %+v", service.lastBalances.ProviderAccountID)
	}
	if service.lastBalances.AsOf.Format("2006-01-02") != "2026-01-31" {
		t.Errorf("as_of = %s", service.lastBalances.AsOf)
	}
}

func TestReserveMovementsEndpointFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeReserveService{movements: []domain.ReserveMovement{{
		ID:                uuid.New(),
		ProviderAccountID: providerID,
		ReservePolicyID:   uuid.New(),
		MovementType:      domain.ReserveMovementHold,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       50_000,
		Currency:          "IDR",
		EffectiveDate:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		Status:            domain.ReserveMovementStatusSettled,
		FinancialEntryID:  uuid.New(),
		SourceKey:         "reserve:hold:test",
		CreatedAt:         time.Now().UTC(),
	}}}
	router := NewRouter(RouterConfig{
		Auth:    &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Reserve: service,
	})
	request := authenticatedRequest(http.MethodGet, "/v1/reserve-movements?provider_account_id="+providerID.String()+"&movement_type=hold&status=settled&from=2026-01-01&to=2026-01-31&limit=10", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastMovements.ProviderAccountID == nil || *service.lastMovements.ProviderAccountID != providerID {
		t.Error("provider filter not forwarded")
	}
	if service.lastMovements.MovementType == nil || *service.lastMovements.MovementType != domain.ReserveMovementHold {
		t.Errorf("movement type filter = %v", service.lastMovements.MovementType)
	}
	if service.lastMovements.Limit != 10 {
		t.Errorf("limit = %d, want 10", service.lastMovements.Limit)
	}
}

func TestReserveMovementInvalidFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(RouterConfig{
		Auth:    &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Reserve: &fakeReserveService{},
	})
	request := authenticatedRequest(http.MethodGet, "/v1/reserve-movements?movement_type=unknown", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.Code)
	}
}

func TestReconcileReservePermissionsAndResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	exceptionID := uuid.New()
	service := &fakeReserveService{reconciliation: repository.ReserveReconciliation{
		Balance:              domain.ReserveBalance{ProviderAccountID: providerID, Currency: "IDR", BalanceMinor: 40_000},
		ReportedBalanceMinor: 50_000,
		VarianceMinor:        -10_000,
		Matched:              false,
		Exception:            &domain.ExceptionCase{ID: exceptionID},
	}}
	body := `{"provider_account_id":"` + providerID.String() + `","currency":"IDR","reported_balance_minor":50000,"as_of":"2026-01-31"}`

	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{"analyst can reconcile", domain.RoleAnalyst, http.StatusOK},
		{"supervisor can reconcile", domain.RoleSupervisor, http.StatusOK},
		{"admin cannot reconcile", domain.RoleAdmin, http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:    &fakeAuthService{principal: principalWithRoles(test.role)},
				Reserve: service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/reserve-reconciliations", body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			if test.wantStatus == http.StatusOK {
				var result reserveReconcileResponse
				if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if result.Matched || result.ExceptionID == nil || *result.ExceptionID != exceptionID {
					t.Errorf("response = %+v", result)
				}
			}
		})
	}
	if service.lastAudit.RequestID == "" {
		t.Error("audit request id not forwarded")
	}
}

func TestReserveBalanceNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeReserveService{err: repository.ErrNotFound}
	router := NewRouter(RouterConfig{
		Auth:    &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Reserve: service,
	})
	request := authenticatedRequest(http.MethodGet, "/v1/reserve-balances?provider_account_id="+uuid.NewString(), "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", response.Code)
	}
}
