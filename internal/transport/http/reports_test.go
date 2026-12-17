package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/reporting"
	"github.com/hiljaker/forseti/internal/repository"
)

type fakeReportService struct {
	summary    reporting.SummaryReport
	aging      reporting.ExceptionAgingReport
	variance   reporting.SettlementVarianceReport
	bank       reporting.BankStatusReport
	err        error
	lastFilter reporting.Filter
	lastTenant repository.Tenant
	called     bool
}

func (f *fakeReportService) Summary(_ context.Context, tenant repository.Tenant, filter reporting.Filter) (reporting.SummaryReport, error) {
	f.lastTenant = tenant
	f.lastFilter = filter
	f.called = true
	return f.summary, f.err
}
func (f *fakeReportService) ExceptionAging(_ context.Context, tenant repository.Tenant, filter reporting.Filter) (reporting.ExceptionAgingReport, error) {
	f.lastTenant = tenant
	f.lastFilter = filter
	f.called = true
	return f.aging, f.err
}
func (f *fakeReportService) SettlementVariance(_ context.Context, tenant repository.Tenant, filter reporting.Filter) (reporting.SettlementVarianceReport, error) {
	f.lastTenant = tenant
	f.lastFilter = filter
	f.called = true
	return f.variance, f.err
}
func (f *fakeReportService) BankStatus(_ context.Context, tenant repository.Tenant, filter reporting.Filter) (reporting.BankStatusReport, error) {
	f.lastTenant = tenant
	f.lastFilter = filter
	f.called = true
	return f.bank, f.err
}

func TestReportEndpointsPermissionsAndFilters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	providerID := uuid.New()
	service := &fakeReportService{
		summary: reporting.SummaryReport{
			ExpectedMinor: 1_500_000, MatchedMinor: 1_000_000, PendingMinor: 500_000,
			ExceptionCount: 1, BankAwaitingMinor: 1_000_000, MatchRate: 66.67,
		},
		aging:    reporting.ExceptionAgingReport{Total: 1},
		variance: reporting.SettlementVarianceReport{TotalBatches: 1},
		bank:     reporting.BankStatusReport{},
	}
	for _, role := range []domain.RoleName{domain.RoleAnalyst, domain.RoleSupervisor, domain.RoleAdmin} {
		t.Run(string(role), func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:   &fakeAuthService{principal: principalWithRoles(role)},
				Report: service,
			})
			query := "?period_id=" + periodID.String() + "&provider_account_id=" + providerID.String() + "&layer=payment"
			for _, path := range []string{
				"/v1/reports/summary", "/v1/reports/exceptions/aging", "/v1/reports/settlement-variance", "/v1/reports/bank-status",
			} {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, authenticatedRequest(http.MethodGet, path+query, ""))
				if response.Code != http.StatusOK {
					t.Fatalf("GET %s status = %d, want 200; body=%s", path, response.Code, response.Body.String())
				}
			}
		})
	}
	if !service.called || service.lastFilter.PeriodID == nil || *service.lastFilter.PeriodID != periodID ||
		service.lastFilter.ProviderAccountID == nil || *service.lastFilter.ProviderAccountID != providerID ||
		service.lastFilter.Layer != "payment" {
		t.Errorf("filter = %+v", service.lastFilter)
	}
}

func TestReportEndpointsValidationAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeReportService{}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Report: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/reports/summary?period_id=bad", ""))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid period status = %d, want 400", response.Code)
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/reports/bank-status?bank_account_id=bad", ""))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid bank account status = %d, want 400", response.Code)
	}
	service.err = &reporting.ValidationError{Fields: []reporting.FieldError{{Field: "layer", Message: "bad"}}}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/reports/summary?layer=bad", ""))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("validation status = %d, want 400; body=%s", response.Code, response.Body.String())
	}
	service.err = context.DeadlineExceeded
	response = httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/reports/summary", ""))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("internal status = %d, want 500", response.Code)
	}
}

func TestReportSummaryResponseShape(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	service := &fakeReportService{summary: reporting.SummaryReport{
		Filters:       reporting.FilterEcho{PeriodID: &periodID},
		ExpectedMinor: 1000, MatchedMinor: 750, PendingMinor: 250, MatchRate: 75,
		Layers: []reporting.LayerSummary{{Layer: "payment", ExpectedMinor: 1000, MatchedMinor: 750, PendingMinor: 250}},
	}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Report: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/reports/summary", ""))
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	for _, field := range []string{"expected_minor", "matched_minor", "pending_minor", "exception_count", "bank_awaiting_minor", "layers"} {
		if _, ok := body[field]; !ok {
			t.Errorf("missing field %q in %v", field, body)
		}
	}
}
