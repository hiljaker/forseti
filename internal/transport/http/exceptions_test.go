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
	"github.com/hiljaker/forsetti/internal/exception"
	"github.com/hiljaker/forsetti/internal/payout"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeExceptionService struct {
	result         exception.ListResult
	detail         exception.Detail
	assigned       domain.ExceptionCase
	err            error
	lastList       exception.ListInput
	lastViewer     exception.Viewer
	lastTenant     repository.Tenant
	lastID         uuid.UUID
	lastAssign     exception.AssignInput
	lastAudit      repository.AuditInfo
	actionResult   exception.ActionResult
	reopenResult   exception.ReopenResult
	lastAction     exception.ActionInput
	lastReopen     exception.ReopenInput
	listCalled     bool
	getCalled      bool
	assignCalled   bool
	actionCalled   bool
	approvalCalled bool
	reopenCalled   bool
}

func (f *fakeExceptionService) List(_ context.Context, tenant repository.Tenant, viewer exception.Viewer, input exception.ListInput) (exception.ListResult, error) {
	f.lastTenant = tenant
	f.lastViewer = viewer
	f.lastList = input
	f.listCalled = true
	return f.result, f.err
}

func (f *fakeExceptionService) Get(_ context.Context, tenant repository.Tenant, viewer exception.Viewer, id uuid.UUID) (exception.Detail, error) {
	f.lastTenant = tenant
	f.lastViewer = viewer
	f.lastID = id
	f.getCalled = true
	return f.detail, f.err
}

func (f *fakeExceptionService) Assign(_ context.Context, tenant repository.Tenant, viewer exception.Viewer, audit repository.AuditInfo, id uuid.UUID, input exception.AssignInput) (domain.ExceptionCase, error) {
	f.lastTenant = tenant
	f.lastViewer = viewer
	f.lastAudit = audit
	f.lastID = id
	f.lastAssign = input
	f.assignCalled = true
	return f.assigned, f.err
}

func (f *fakeExceptionService) SubmitAction(_ context.Context, tenant repository.Tenant, viewer exception.Viewer, audit repository.AuditInfo, id uuid.UUID, input exception.ActionInput) (exception.ActionResult, error) {
	f.lastTenant = tenant
	f.lastViewer = viewer
	f.lastAudit = audit
	f.lastID = id
	f.lastAction = input
	f.actionCalled = true
	return f.actionResult, f.err
}

func (f *fakeExceptionService) RequestApproval(_ context.Context, tenant repository.Tenant, viewer exception.Viewer, audit repository.AuditInfo, id uuid.UUID, input exception.ActionInput) (exception.ActionResult, error) {
	f.lastTenant = tenant
	f.lastViewer = viewer
	f.lastAudit = audit
	f.lastID = id
	f.lastAction = input
	f.approvalCalled = true
	return f.actionResult, f.err
}

func (f *fakeExceptionService) RequestReopen(_ context.Context, tenant repository.Tenant, viewer exception.Viewer, audit repository.AuditInfo, id uuid.UUID, input exception.ReopenInput) (exception.ReopenResult, error) {
	f.lastTenant = tenant
	f.lastViewer = viewer
	f.lastAudit = audit
	f.lastID = id
	f.lastReopen = input
	f.reopenCalled = true
	return f.reopenResult, f.err
}

func TestListExceptionsForwardsFiltersAndViewer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	assigneeID := uuid.New()
	exceptionID := uuid.New()
	openAt := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	service := &fakeExceptionService{result: exception.ListResult{
		Exceptions: []domain.ExceptionCase{{
			ID:         exceptionID,
			Layer:      domain.ExceptionLayerPayment,
			Type:       "missing_provider_record",
			ReasonCode: "MISSING_PROVIDER_RECORD",
			Severity:   domain.ExceptionSeverityHigh,
			Status:     domain.ExceptionStatusOpen,
			EntityType: "expected_payment",
			EntityID:   uuid.New(),
			Currency:   "IDR",
			OpenedAt:   openAt,
		}},
		NextCursor: "next-cursor",
	}}
	principal := principalWithRoles(domain.RoleAnalyst)
	router := NewRouter(RouterConfig{
		Auth:      &fakeAuthService{principal: principal},
		Exception: service,
	})
	request := authenticatedRequest(http.MethodGet,
		"/v1/exceptions?layer=payment&type=missing_provider_record&severity=high&status=open&assignee_id="+assigneeID.String()+"&limit=25&cursor=abc",
		"")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if !service.listCalled {
		t.Fatal("service List was not called")
	}
	if service.lastList.Layer != "payment" || service.lastList.Type != "missing_provider_record" ||
		service.lastList.Severity != "high" || service.lastList.Status != "open" ||
		service.lastList.Limit != 25 || service.lastList.Cursor != "abc" {
		t.Errorf("list input = %+v", service.lastList)
	}
	if service.lastList.AssigneeID == nil || *service.lastList.AssigneeID != assigneeID {
		t.Errorf("assignee filter = %v", service.lastList.AssigneeID)
	}
	if service.lastViewer.UserID == nil || *service.lastViewer.UserID != principal.User.ID {
		t.Errorf("viewer user = %v, want %s", service.lastViewer.UserID, principal.User.ID)
	}
	if service.lastViewer.CanSeeAll() {
		t.Error("analyst viewer must not see all")
	}
	if service.lastTenant.OrganizationID() != principal.Organization.ID {
		t.Errorf("tenant = %s, want %s", service.lastTenant.OrganizationID(), principal.Organization.ID)
	}
	var body struct {
		Data       []exceptionSummaryResponse `json:"data"`
		NextCursor string                     `json:"next_cursor"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != exceptionID || body.Data[0].ReasonCode != "MISSING_PROVIDER_RECORD" {
		t.Errorf("data = %+v", body.Data)
	}
	if body.NextCursor != "next-cursor" {
		t.Errorf("next_cursor = %q", body.NextCursor)
	}
}

func TestExceptionEndpointsPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	exceptionID := uuid.New()
	service := &fakeExceptionService{
		result: exception.ListResult{Exceptions: []domain.ExceptionCase{{ID: exceptionID}}},
		detail: exception.Detail{Exception: domain.ExceptionCase{ID: exceptionID}},
	}
	tests := []struct {
		name string
		role domain.RoleName
	}{
		{name: "analyst", role: domain.RoleAnalyst},
		{name: "supervisor", role: domain.RoleSupervisor},
		{name: "admin", role: domain.RoleAdmin},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:      &fakeAuthService{principal: principalWithRoles(test.role)},
				Exception: service,
			})
			listResponse := httptest.NewRecorder()
			router.ServeHTTP(listResponse, authenticatedRequest(http.MethodGet, "/v1/exceptions", ""))
			if listResponse.Code != http.StatusOK {
				t.Fatalf("list status = %d, want 200; body=%s", listResponse.Code, listResponse.Body.String())
			}
			detailResponse := httptest.NewRecorder()
			router.ServeHTTP(detailResponse, authenticatedRequest(http.MethodGet, "/v1/exceptions/"+exceptionID.String(), ""))
			if detailResponse.Code != http.StatusOK {
				t.Fatalf("detail status = %d, want 200; body=%s", detailResponse.Code, detailResponse.Body.String())
			}
			wantSeeAll := test.role == domain.RoleSupervisor || test.role == domain.RoleAdmin
			if service.lastViewer.CanSeeAll() != wantSeeAll {
				t.Errorf("CanSeeAll = %v, want %v", service.lastViewer.CanSeeAll(), wantSeeAll)
			}
		})
	}
}

func TestListExceptionsValidationAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &fakeExceptionService{}
	router := NewRouter(RouterConfig{
		Auth:      &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Exception: service,
	})

	invalidQueries := []string{
		"/v1/exceptions?assignee_id=not-a-uuid",
		"/v1/exceptions?limit=500",
	}
	for _, path := range invalidQueries {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, authenticatedRequest(http.MethodGet, path, ""))
		if response.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400; body=%s", path, response.Code, response.Body.String())
		}
	}

	service.err = &exception.ValidationError{Fields: []exception.FieldError{{Field: "layer", Message: "must be payment, settlement, or bank"}}}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/exceptions?layer=invalid", ""))
	if response.Code != http.StatusBadRequest {
		t.Fatalf("validation status = %d, want 400; body=%s", response.Code, response.Body.String())
	}

	service.err = repository.ErrNotFound
	response = httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/exceptions/"+uuid.NewString(), ""))
	if response.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d, want 404; body=%s", response.Code, response.Body.String())
	}

	service.err = context.DeadlineExceeded
	response = httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/exceptions", ""))
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("internal status = %d, want 500; body=%s", response.Code, response.Body.String())
	}
}

func TestAssignExceptionEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	exceptionID := uuid.New()
	assigneeID := uuid.New()
	service := &fakeExceptionService{assigned: domain.ExceptionCase{
		ID:         exceptionID,
		Status:     domain.ExceptionStatusAssigned,
		AssigneeID: &assigneeID,
		OpenedAt:   time.Now().UTC().Add(-2 * time.Hour),
	}}
	principal := principalWithRoles(domain.RoleSupervisor)
	router := NewRouter(RouterConfig{
		Auth:      &fakeAuthService{principal: principal},
		Exception: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/exceptions/"+exceptionID.String()+"/assign",
		`{"assignee_id":"`+assigneeID.String()+`","note":"investigate"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if !service.assignCalled || service.lastID != exceptionID {
		t.Fatalf("assign called=%v id=%s", service.assignCalled, service.lastID)
	}
	if service.lastAssign.AssigneeID == nil || *service.lastAssign.AssigneeID != assigneeID {
		t.Errorf("assignee = %v, want %s", service.lastAssign.AssigneeID, assigneeID)
	}
	if service.lastAssign.Note != "investigate" {
		t.Errorf("note = %q", service.lastAssign.Note)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser || service.lastAudit.ActorID == nil || *service.lastAudit.ActorID != principal.User.ID {
		t.Errorf("audit = %+v", service.lastAudit)
	}
	var body exceptionSummaryResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.AssigneeID == nil || *body.AssigneeID != assigneeID {
		t.Errorf("response assignee = %v", body.AssigneeID)
	}
	if body.AgingBucket != "0-1d" {
		t.Errorf("aging bucket = %q, want 0-1d", body.AgingBucket)
	}
}

func TestAssignExceptionPermissionsAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name       string
		role       domain.RoleName
		body       string
		err        error
		wantStatus int
	}{
		{name: "analyst self assign", role: domain.RoleAnalyst, body: "", wantStatus: http.StatusOK},
		{name: "admin forbidden", role: domain.RoleAdmin, body: `{}`, wantStatus: http.StatusForbidden},
		{name: "analyst assigning other forbidden", role: domain.RoleAnalyst, body: `{"assignee_id":"` + uuid.NewString() + `"}`, err: exception.ErrForbidden, wantStatus: http.StatusForbidden},
		{name: "invalid assignee uuid", role: domain.RoleSupervisor, body: `{"assignee_id":"bad"}`, wantStatus: http.StatusBadRequest},
		{name: "state conflict", role: domain.RoleSupervisor, body: `{}`, err: repository.ErrExceptionAssignmentNotAllowed, wantStatus: http.StatusConflict},
		{name: "not found", role: domain.RoleSupervisor, body: `{}`, err: repository.ErrNotFound, wantStatus: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeExceptionService{assigned: domain.ExceptionCase{ID: uuid.New(), OpenedAt: time.Now().UTC()}, err: test.err}
			router := NewRouter(RouterConfig{
				Auth:      &fakeAuthService{principal: principalWithRoles(test.role)},
				Exception: service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/exceptions/"+uuid.NewString()+"/assign", test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestExceptionActionEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	exceptionID := uuid.New()
	approvalID := uuid.New()
	resolutionType := "refund"
	reasonCode := "BANK_FEE"
	service := &fakeExceptionService{actionResult: exception.ActionResult{
		Exception: domain.ExceptionCase{
			ID:                   exceptionID,
			Status:               domain.ExceptionStatusPendingApproval,
			OpenedAt:             time.Now().UTC(),
			ResolutionType:       &resolutionType,
			ResolutionReasonCode: &reasonCode,
		},
		Approval: &domain.Approval{ID: approvalID, Status: domain.ApprovalStatusPending},
	}}
	principal := principalWithRoles(domain.RoleAnalyst)
	router := NewRouter(RouterConfig{
		Auth:      &fakeAuthService{principal: principal},
		Exception: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/exceptions/"+exceptionID.String()+"/actions", `{
		"resolution_type":"refund",
		"reason_code":"BANK_FEE",
		"note":"kembalikan dana",
		"evidence":{"bank_entry_id":"`+uuid.NewString()+`"}
	}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202; body=%s", response.Code, response.Body.String())
	}
	if !service.actionCalled || service.lastAction.ResolutionType != "refund" || service.lastAction.ReasonCode != "BANK_FEE" {
		t.Errorf("action input = %+v", service.lastAction)
	}
	if service.lastAction.Note != "kembalikan dana" || len(service.lastAction.Evidence) == 0 {
		t.Errorf("action input = %+v", service.lastAction)
	}
	var body exceptionActionResultResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ApprovalID == nil || *body.ApprovalID != approvalID || body.Status != "pending_approval" {
		t.Errorf("body = %+v", body)
	}
}

func TestExceptionActionPermissionsAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := `{"resolution_type":"refund","reason_code":"BANK_FEE","note":"x","evidence":{"ref":"1"}}`
	tests := []struct {
		name       string
		role       domain.RoleName
		err        error
		body       string
		wantStatus int
	}{
		{name: "analyst can submit", role: domain.RoleAnalyst, wantStatus: http.StatusOK},
		{name: "admin forbidden", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
		{name: "force match", role: domain.RoleAnalyst, err: exception.ErrForceMatchForbidden, wantStatus: http.StatusUnprocessableEntity},
		{name: "validation", role: domain.RoleAnalyst, err: &exception.ValidationError{Fields: []exception.FieldError{{Field: "evidence", Message: "is required"}}}, wantStatus: http.StatusBadRequest},
		{name: "state conflict", role: domain.RoleAnalyst, err: repository.ErrExceptionResolutionNotAllowed, wantStatus: http.StatusConflict},
		{name: "pending conflict", role: domain.RoleAnalyst, err: repository.ErrConflict, wantStatus: http.StatusConflict},
		{name: "invalid body", role: domain.RoleAnalyst, body: `{`, wantStatus: http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeExceptionService{
				actionResult: exception.ActionResult{Exception: domain.ExceptionCase{ID: uuid.New(), Status: domain.ExceptionStatusClosed, OpenedAt: time.Now().UTC()}},
				err:          test.err,
			}
			router := NewRouter(RouterConfig{
				Auth:      &fakeAuthService{principal: principalWithRoles(test.role)},
				Exception: service,
			})
			requestBody := test.body
			if requestBody == "" {
				requestBody = body
			}
			request := authenticatedRequest(http.MethodPost, "/v1/exceptions/"+uuid.NewString()+"/actions", requestBody)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			if test.wantStatus == http.StatusOK {
				var payload exceptionActionResultResponse
				if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if payload.Status != "closed" || payload.ApprovalID != nil {
					t.Errorf("payload = %+v", payload)
				}
			}
		})
	}
}

func TestExceptionRequestApprovalAndReopenEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	exceptionID := uuid.New()
	approvalID := uuid.New()
	now := time.Now().UTC()
	service := &fakeExceptionService{
		actionResult: exception.ActionResult{
			Exception: domain.ExceptionCase{ID: exceptionID, Status: domain.ExceptionStatusPendingApproval, OpenedAt: now},
			Approval:  &domain.Approval{ID: approvalID, Status: domain.ApprovalStatusPending},
		},
		reopenResult: exception.ReopenResult{
			Exception: domain.ExceptionCase{ID: exceptionID, Status: domain.ExceptionStatusClosed, OpenedAt: now},
			Approval:  domain.Approval{ID: approvalID, Status: domain.ApprovalStatusPending},
		},
	}
	analystRouter := NewRouter(RouterConfig{
		Auth:      &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Exception: service,
	})
	requestApproval := httptest.NewRecorder()
	analystRouter.ServeHTTP(requestApproval, authenticatedRequest(http.MethodPost, "/v1/exceptions/"+exceptionID.String()+"/request-approval",
		`{"resolution_type":"auto_matched","reason_code":"BANK_FEE","note":"review","evidence":{"ref":"1"}}`))
	if requestApproval.Code != http.StatusAccepted {
		t.Fatalf("request approval status = %d, want 202; body=%s", requestApproval.Code, requestApproval.Body.String())
	}
	if !service.approvalCalled || service.lastAction.ResolutionType != "auto_matched" {
		t.Errorf("request approval input = %+v", service.lastAction)
	}
	var approvalBody exceptionActionResultResponse
	if err := json.NewDecoder(requestApproval.Body).Decode(&approvalBody); err != nil {
		t.Fatalf("decode request approval: %v", err)
	}
	if approvalBody.ApprovalID == nil || *approvalBody.ApprovalID != approvalID || approvalBody.Status != "pending_approval" {
		t.Errorf("approval body = %+v", approvalBody)
	}

	analystReopen := httptest.NewRecorder()
	analystRouter.ServeHTTP(analystReopen, authenticatedRequest(http.MethodPost, "/v1/exceptions/"+exceptionID.String()+"/reopen", `{"reason":"bukti baru"}`))
	if analystReopen.Code != http.StatusForbidden {
		t.Fatalf("analyst reopen status = %d, want 403; body=%s", analystReopen.Code, analystReopen.Body.String())
	}

	supervisorRouter := NewRouter(RouterConfig{
		Auth:      &fakeAuthService{principal: principalWithRoles(domain.RoleSupervisor)},
		Exception: service,
	})
	reopen := httptest.NewRecorder()
	supervisorRouter.ServeHTTP(reopen, authenticatedRequest(http.MethodPost, "/v1/exceptions/"+exceptionID.String()+"/reopen",
		`{"reason":"bukti baru","evidence":{"provider_ref":"P-1"}}`))
	if reopen.Code != http.StatusAccepted {
		t.Fatalf("reopen status = %d, want 202; body=%s", reopen.Code, reopen.Body.String())
	}
	if !service.reopenCalled || service.lastReopen.Reason != "bukti baru" || len(service.lastReopen.Evidence) == 0 {
		t.Errorf("reopen input = %+v", service.lastReopen)
	}
	var reopenBody exceptionActionResultResponse
	if err := json.NewDecoder(reopen.Body).Decode(&reopenBody); err != nil {
		t.Fatalf("decode reopen: %v", err)
	}
	if reopenBody.ApprovalID == nil || *reopenBody.ApprovalID != approvalID {
		t.Errorf("reopen body = %+v", reopenBody)
	}

	service.err = repository.ErrExceptionReopenNotAllowed
	conflict := httptest.NewRecorder()
	supervisorRouter.ServeHTTP(conflict, authenticatedRequest(http.MethodPost, "/v1/exceptions/"+exceptionID.String()+"/reopen", `{"reason":"x"}`))
	if conflict.Code != http.StatusConflict {
		t.Fatalf("reopen conflict status = %d, want 409; body=%s", conflict.Code, conflict.Body.String())
	}
}

func TestGetExceptionDetailResponseContainsThreeSources(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	providerAccountID := uuid.New()
	bankAccountID := uuid.New()
	bankStatementID := uuid.New()
	statementEntryID := uuid.New()
	bankEntryID := uuid.New()
	expectedPaymentID := uuid.New()
	providerTransactionID := uuid.New()
	payoutID := uuid.New()
	service := &fakeExceptionService{detail: exception.Detail{
		Exception: domain.ExceptionCase{
			ID:         uuid.New(),
			Layer:      domain.ExceptionLayerPayment,
			Type:       "amount_mismatch",
			ReasonCode: "AMOUNT_MISMATCH",
			Severity:   domain.ExceptionSeverityHigh,
			Status:     domain.ExceptionStatusOpen,
			EntityType: "expected_payment",
			EntityID:   expectedPaymentID,
			Currency:   "IDR",
			OpenedAt:   now,
			Evidence:   json.RawMessage(`{"ref":"ORD-1"}`),
		},
		Merchant: exception.MerchantRecord{
			ExpectedPayment: &domain.ExpectedPayment{
				ID:                  expectedPaymentID,
				ProviderAccountID:   providerAccountID,
				ExpectedAmountMinor: 1_000_000,
				Currency:            "IDR",
				Status:              domain.ExpectedPaymentStatusOpen,
				DueAt:               now,
				CreatedAt:           now,
			},
			PaymentAttempts: []domain.PaymentAttempt{{ID: uuid.New(), ExpectedPaymentID: expectedPaymentID, AttemptRef: "ATT-1"}},
			FinancialEntry: &domain.FinancialEntry{
				ID:                uuid.New(),
				ProviderAccountID: providerAccountID,
				EntryType:         domain.FinancialEntryPaymentCredit,
				Direction:         domain.FinancialDirectionIn,
				AmountMinor:       1_000_000,
				Currency:          "IDR",
			},
		},
		Provider: exception.ProviderRecord{
			ProviderAccount: &domain.ProviderAccount{ID: providerAccountID, ProviderCode: "alpha", Name: "Alpha"},
			ProviderTransactions: []domain.ProviderTransaction{{
				ID:                    providerTransactionID,
				ProviderAccountID:     providerAccountID,
				ProviderTransactionID: "TRX-1",
				AmountMinor:           1_000_000,
				Currency:              "IDR",
			}},
			Payout: &domain.Payout{
				ID:                payoutID,
				ProviderAccountID: providerAccountID,
				BankAccountID:     bankAccountID,
				PayoutRef:         "PAY-1",
				AmountMinor:       900_000,
				Currency:          "IDR",
				Status:            domain.PayoutStatusPaidOut,
			},
		},
		Bank: exception.BankRecord{
			BankAccount:   &domain.BankAccount{ID: bankAccountID, BankName: "Bank Demo", Currency: "IDR"},
			BankStatement: &domain.BankStatement{ID: bankStatementID, BankAccountID: bankAccountID, StatementRef: "ST-1", ImportedAt: now},
			BankStatementEntries: []domain.BankStatementEntry{{
				ID:              statementEntryID,
				BankStatementID: bankStatementID,
				RowNumber:       1,
				EffectiveDate:   now,
				Direction:       domain.BankDirectionIn,
				AmountMinor:     1_000_000,
				Currency:        "IDR",
			}},
			BankEntries: []domain.BankEntry{{
				ID:               bankEntryID,
				BankAccountID:    bankAccountID,
				StatementEntryID: &statementEntryID,
				EntryType:        domain.BankEntryTypeCredit,
				Direction:        domain.BankDirectionIn,
				AmountMinor:      1_000_000,
				Currency:         "IDR",
				EffectiveDate:    now,
				CreatedAt:        now,
			}},
		},
		Actions:     []domain.ExceptionAction{{ID: uuid.New(), Action: "create", ActorType: domain.AuditActorUser}},
		AuditEvents: []domain.AuditEvent{{ID: uuid.New(), Action: "exception.create", EntityType: "exception", CreatedAt: now}},
	}}
	principal := principalWithRoles(domain.RoleAnalyst)
	router := NewRouter(RouterConfig{
		Auth:      &fakeAuthService{principal: principal},
		Exception: service,
	})
	request := authenticatedRequest(http.MethodGet, "/v1/exceptions/"+service.detail.Exception.ID.String(), "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastID != service.detail.Exception.ID {
		t.Errorf("last id = %s, want %s", service.lastID, service.detail.Exception.ID)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body["reason_code"] != "AMOUNT_MISMATCH" {
		t.Errorf("embedded summary reason_code = %v", body["reason_code"])
	}
	merchant, ok := body["merchant"].(map[string]any)
	if !ok || merchant["expected_payment"] == nil || merchant["financial_entry"] == nil {
		t.Fatalf("merchant = %v", body["merchant"])
	}
	provider, ok := body["provider"].(map[string]any)
	if !ok || provider["provider_account"] == nil || provider["payout"] == nil {
		t.Fatalf("provider = %v", body["provider"])
	}
	if transactions, ok := provider["provider_transactions"].([]any); !ok || len(transactions) != 1 {
		t.Errorf("provider_transactions = %v", provider["provider_transactions"])
	}
	bank, ok := body["bank"].(map[string]any)
	if !ok || bank["bank_account"] == nil || bank["bank_statement"] == nil {
		t.Fatalf("bank = %v", body["bank"])
	}
	if entries, ok := bank["bank_statement_entries"].([]any); !ok || len(entries) != 1 {
		t.Errorf("bank_statement_entries = %v", bank["bank_statement_entries"])
	}
	if entries, ok := bank["bank_entries"].([]any); !ok || len(entries) != 1 {
		t.Errorf("bank_entries = %v", bank["bank_entries"])
	}
	if actions, ok := body["actions"].([]any); !ok || len(actions) != 1 {
		t.Errorf("actions = %v", body["actions"])
	}
	if events, ok := body["audit"].([]any); !ok || len(events) != 1 {
		t.Errorf("audit = %v", body["audit"])
	}
	var payoutResponse payout.Response
	if raw, err := json.Marshal(provider["payout"]); err != nil {
		t.Fatalf("marshal payout: %v", err)
	} else if err := json.Unmarshal(raw, &payoutResponse); err != nil {
		t.Fatalf("unmarshal payout: %v", err)
	}
	if payoutResponse.PayoutRef != "PAY-1" {
		t.Errorf("payout ref = %q", payoutResponse.PayoutRef)
	}
}
