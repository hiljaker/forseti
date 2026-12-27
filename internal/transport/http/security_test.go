package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

func newSecurityTestRouter(role domain.RoleName) *gin.Engine {
	return NewRouter(RouterConfig{
		Auth:             &fakeAuthService{principal: principalWithRoles(role)},
		Imports:          &fakeImportService{},
		ProviderSync:     &fakeProviderSyncService{},
		ExpectedPayments: &fakeExpectedPaymentService{},
		Runs:             &fakeRunService{},
		ManualMatch:      &fakeManualMatchService{},
		Approvals:        &fakeApprovalService{},
		Candidates:       &fakeCandidateService{},
		Exception:        &fakeExceptionService{},
		Period:           &fakePeriodService{},
		Reserve:          &fakeReserveService{},
		Payout:           &fakePayoutService{},
		Bank:             &fakeBankService{},
	})
}

// TestAdminCanWriteFinancial memastikan Admin (superuser) lolos otorisasi
// pada seluruh aksi write finansial. Status lanjutan mengikuti validasi atau
// state handler masing-masing; yang dilarang hanyalah 401/403.
func TestAdminCanWriteFinancial(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newSecurityTestRouter(domain.RoleAdmin)
	id := uuid.NewString()

	writes := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "provider sync", method: http.MethodPost, path: "/v1/provider-sync", body: `{"provider_account_id":"` + id + `"}`},
		{name: "create expected payment", method: http.MethodPost, path: "/v1/expected-payments", body: `{}`},
		{name: "create run", method: http.MethodPost, path: "/v1/reconciliation-runs", body: `{}`},
		{name: "rerun", method: http.MethodPost, path: "/v1/reconciliation-runs/" + id + "/rerun", body: `{}`},
		{name: "manual match", method: http.MethodPost, path: "/v1/matches/manual", body: `{}`},
		{name: "approve approval", method: http.MethodPost, path: "/v1/approvals/" + id + "/approve", body: `{}`},
		{name: "reject approval", method: http.MethodPost, path: "/v1/approvals/" + id + "/reject", body: `{}`},
		{name: "accept candidate", method: http.MethodPost, path: "/v1/candidates/" + id + "/accept", body: `{}`},
		{name: "reject candidate", method: http.MethodPost, path: "/v1/candidates/" + id + "/reject", body: `{}`},
		{name: "assign exception", method: http.MethodPost, path: "/v1/exceptions/" + id + "/assign", body: `{}`},
		{name: "resolve exception", method: http.MethodPost, path: "/v1/exceptions/" + id + "/actions", body: `{}`},
		{name: "request exception approval", method: http.MethodPost, path: "/v1/exceptions/" + id + "/request-approval", body: `{}`},
		{name: "reopen exception", method: http.MethodPost, path: "/v1/exceptions/" + id + "/reopen", body: `{}`},
		{name: "close period", method: http.MethodPost, path: "/v1/periods/" + id + "/close", body: `{}`},
		{name: "request period reopen", method: http.MethodPost, path: "/v1/periods/" + id + "/request-reopen", body: `{}`},
		{name: "late data", method: http.MethodPost, path: "/v1/periods/" + id + "/late-data", body: `{}`},
		{name: "reconcile reserve", method: http.MethodPost, path: "/v1/reserve-reconciliations", body: `{}`},
		{name: "create payout", method: http.MethodPost, path: "/v1/payouts", body: `{}`},
		{name: "allocate payout", method: http.MethodPost, path: "/v1/payouts/" + id + "/allocate", body: `{}`},
		{name: "return payout", method: http.MethodPost, path: "/v1/payouts/" + id + "/return", body: `{}`},
		{name: "update payout status", method: http.MethodPatch, path: "/v1/payouts/" + id + "/status", body: `{}`},
		{name: "classify bank entry", method: http.MethodPatch, path: "/v1/bank-entries/" + id, body: `{}`},
		{name: "upload import", method: http.MethodPost, path: "/v1/imports", body: `{}`},
	}
	for _, test := range writes {
		t.Run("write/"+test.name, func(t *testing.T) {
			request := authenticatedRequest(test.method, test.path, test.body)
			if test.path == "/v1/expected-payments" || test.path == "/v1/payouts" || test.path == "/v1/payouts/"+id+"/return" {
				request.Header.Set("Idempotency-Key", "security-"+test.name+"-"+uuid.NewString())
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code == http.StatusForbidden || response.Code == http.StatusUnauthorized {
				t.Fatalf("%s %s status = %d, want allowed for admin; body=%s", test.method, test.path, response.Code, response.Body.String())
			}
		})
	}

	reads := []string{
		"/v1/exceptions",
		"/v1/periods",
		"/v1/reconciliation-runs",
		"/v1/payouts",
		"/v1/bank-entries",
	}
	for _, path := range reads {
		t.Run("read"+path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodGet, path, ""))
			if response.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200; body=%s", path, response.Code, response.Body.String())
			}
		})
	}
}

// TestAnalystCannotApproveAtAPI menutup AC-061 di level router untuk seluruh
// endpoint approval dan close period.
func TestAnalystCannotApproveAtAPI(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := newSecurityTestRouter(domain.RoleAnalyst)
	id := uuid.NewString()
	requests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{name: "list approvals", method: http.MethodGet, path: "/v1/approvals"},
		{name: "approve", method: http.MethodPost, path: "/v1/approvals/" + id + "/approve", body: `{}`},
		{name: "reject", method: http.MethodPost, path: "/v1/approvals/" + id + "/reject", body: `{}`},
		{name: "close period", method: http.MethodPost, path: "/v1/periods/" + id + "/close", body: `{}`},
		{name: "create period", method: http.MethodPost, path: "/v1/periods", body: `{}`},
		{name: "reopen exception", method: http.MethodPost, path: "/v1/exceptions/" + id + "/reopen", body: `{}`},
	}
	for _, test := range requests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(test.method, test.path, test.body))
			if response.Code != http.StatusForbidden {
				t.Fatalf("%s %s status = %d, want 403; body=%s", test.method, test.path, response.Code, response.Body.String())
			}
		})
	}
}
