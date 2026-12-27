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
	"github.com/hiljaker/forsetti/internal/period"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakePeriodService struct {
	created        domain.Period
	listItems      []domain.Period
	period         domain.Period
	err            error
	reopenResult   period.ReopenResult
	closeResult    period.CloseResult
	lateDataResult period.LateDataResult
	lastInput      period.CreateInput
	lastList       period.ListInput
	lastReopen     period.ReopenInput
	lastClose      period.CloseInput
	lastLateData   period.LateDataInput
	lastAudit      repository.AuditInfo
	lastTenant     repository.Tenant
	lastID         uuid.UUID
	createCalled   bool
	listCalled     bool
	reopenCalled   bool
	closeCalled    bool
	lateDataCalled bool
}

func (f *fakePeriodService) Create(_ context.Context, tenant repository.Tenant, audit repository.AuditInfo, input period.CreateInput) (domain.Period, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastInput = input
	f.createCalled = true
	return f.created, f.err
}

func (f *fakePeriodService) Get(_ context.Context, tenant repository.Tenant, id uuid.UUID) (domain.Period, error) {
	f.lastTenant = tenant
	f.lastID = id
	return f.period, f.err
}

func (f *fakePeriodService) List(_ context.Context, tenant repository.Tenant, input period.ListInput) ([]domain.Period, error) {
	f.lastTenant = tenant
	f.lastList = input
	f.listCalled = true
	return f.listItems, f.err
}

func (f *fakePeriodService) RequestReopen(_ context.Context, tenant repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input period.ReopenInput) (period.ReopenResult, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastID = id
	f.lastReopen = input
	f.reopenCalled = true
	return f.reopenResult, f.err
}

func (f *fakePeriodService) Close(_ context.Context, tenant repository.Tenant, audit repository.AuditInfo, id uuid.UUID, input period.CloseInput) (period.CloseResult, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastID = id
	f.lastClose = input
	f.closeCalled = true
	return f.closeResult, f.err
}

func (f *fakePeriodService) ClassifyLateData(_ context.Context, tenant repository.Tenant, audit repository.AuditInfo, originalPeriodID uuid.UUID, input period.LateDataInput) (period.LateDataResult, error) {
	f.lastTenant = tenant
	f.lastAudit = audit
	f.lastID = originalPeriodID
	f.lastLateData = input
	f.lateDataCalled = true
	return f.lateDataResult, f.err
}

func TestPeriodRoutesPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	createdAt := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	service := &fakePeriodService{
		created: domain.Period{
			ID:        periodID,
			StartDate: createdAt,
			EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
			Timezone:  "GMT+7",
			Status:    domain.PeriodStatusOpen,
			Version:   1,
			CreatedAt: createdAt,
		},
		period: domain.Period{ID: periodID, StartDate: createdAt, EndDate: createdAt, Timezone: "GMT+7", Status: domain.PeriodStatusOpen},
		listItems: []domain.Period{{
			ID: periodID, StartDate: createdAt, EndDate: createdAt, Timezone: "GMT+7", Status: domain.PeriodStatusOpen,
		}},
	}
	tests := []struct {
		name           string
		role           domain.RoleName
		wantCreateCode int
	}{
		{name: "analyst", role: domain.RoleAnalyst, wantCreateCode: http.StatusForbidden},
		{name: "supervisor", role: domain.RoleSupervisor, wantCreateCode: http.StatusForbidden},
		{name: "admin", role: domain.RoleAdmin, wantCreateCode: http.StatusCreated},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:   &fakeAuthService{principal: principalWithRoles(test.role)},
				Period: service,
			})
			listResponse := httptest.NewRecorder()
			router.ServeHTTP(listResponse, authenticatedRequest(http.MethodGet, "/v1/periods", ""))
			if listResponse.Code != http.StatusOK {
				t.Fatalf("list status = %d, want 200; body=%s", listResponse.Code, listResponse.Body.String())
			}
			getResponse := httptest.NewRecorder()
			router.ServeHTTP(getResponse, authenticatedRequest(http.MethodGet, "/v1/periods/"+periodID.String(), ""))
			if getResponse.Code != http.StatusOK {
				t.Fatalf("get status = %d, want 200; body=%s", getResponse.Code, getResponse.Body.String())
			}
			createResponse := httptest.NewRecorder()
			router.ServeHTTP(createResponse, authenticatedRequest(http.MethodPost, "/v1/periods",
				`{"start_date":"2026-01-01","end_date":"2026-01-31","timezone":"GMT+7"}`))
			if createResponse.Code != test.wantCreateCode {
				t.Fatalf("create status = %d, want %d; body=%s", createResponse.Code, test.wantCreateCode, createResponse.Body.String())
			}
		})
	}
}

func TestListPeriodsForwardsFilterAndResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	service := &fakePeriodService{listItems: []domain.Period{{
		ID:        periodID,
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
		Timezone:  "GMT+7",
		Status:    domain.PeriodStatusOpen,
		Version:   1,
	}}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Period: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodGet, "/v1/periods?status=open&limit=25", ""))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if service.lastList.Status != "open" || service.lastList.Limit != 25 {
		t.Errorf("list input = %+v", service.lastList)
	}
	var body struct {
		Data       []periodResponse `json:"data"`
		NextCursor any              `json:"next_cursor"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != periodID || body.Data[0].StartDate != "2026-01-01" ||
		body.Data[0].EndDate != "2026-01-31" || body.Data[0].Status != "open" || body.Data[0].Timezone != "GMT+7" {
		t.Errorf("data = %+v", body.Data)
	}
	if body.NextCursor != nil {
		t.Errorf("next_cursor = %v, want nil", body.NextCursor)
	}

	invalid := httptest.NewRecorder()
	router.ServeHTTP(invalid, authenticatedRequest(http.MethodGet, "/v1/periods?limit=500", ""))
	if invalid.Code != http.StatusBadRequest {
		t.Errorf("invalid limit status = %d, want 400", invalid.Code)
	}
}

func TestPeriodLateDataEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	targetPeriodID := uuid.New()
	entryID := uuid.New()
	adjustmentID := uuid.New()
	now := time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC)
	service := &fakePeriodService{lateDataResult: period.LateDataResult{
		Classification: domain.LateDataClassificationPriorPeriodAdjustment,
		Materiality:    domain.LateDataMateriality{AmountMinor: 100_000, RecordCount: 1, PeriodGrossMinor: 50_000_000, Material: false},
		OriginalPeriod: domain.Period{ID: periodID},
		TargetPeriod:   domain.Period{ID: targetPeriodID},
		Adjustment: &domain.PriorPeriodAdjustment{
			ID: adjustmentID, OriginalPeriodID: periodID, TargetPeriodID: targetPeriodID,
			OriginalFinancialEntryID: entryID, FinancialEntryID: uuid.New(),
			ProviderAccountID: uuid.New(), AmountMinor: 100_000, Currency: "IDR",
			Direction: domain.FinancialDirectionIn, Reason: "data terlambat", Evidence: json.RawMessage(`{"ref":"1"}`),
			CreatedAt: now,
		},
	}}
	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "analyst allowed", role: domain.RoleAnalyst, wantStatus: http.StatusCreated},
		{name: "supervisor allowed", role: domain.RoleSupervisor, wantStatus: http.StatusCreated},
		{name: "admin forbidden", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:   &fakeAuthService{principal: principalWithRoles(test.role)},
				Period: service,
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/late-data",
				`{"original_financial_entry_id":"`+entryID.String()+`","amount_minor":100000,"direction":"in","record_count":1,"reason":"data terlambat","evidence":{"ref":"1"}}`))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
	if !service.lateDataCalled || service.lastID != periodID || service.lastLateData.OriginalFinancialEntryID != entryID ||
		service.lastLateData.AmountMinor != 100_000 || service.lastLateData.Direction != "in" {
		t.Errorf("late data call = %+v id=%s", service.lastLateData, service.lastID)
	}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Period: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/late-data",
		`{"original_financial_entry_id":"`+entryID.String()+`","amount_minor":100000,"direction":"in","record_count":1,"reason":"data terlambat","evidence":{"ref":"1"}}`))
	var body periodLateDataResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Classification != "prior_period_adjustment" || body.Adjustment == nil || body.Adjustment.ID != adjustmentID ||
		body.OriginalPeriodID != periodID || body.TargetPeriodID != targetPeriodID {
		t.Errorf("body = %+v", body)
	}

	approvalID := uuid.New()
	service.lateDataResult = period.LateDataResult{
		Classification: domain.LateDataClassificationReopenCandidate,
		Materiality:    domain.LateDataMateriality{AmountMinor: 10_000_000, Material: true},
		OriginalPeriod: domain.Period{ID: periodID},
		TargetPeriod:   domain.Period{ID: targetPeriodID},
		ReopenPeriod:   &domain.Period{ID: periodID, Status: domain.PeriodStatusPendingReopen},
		Approval:       &domain.Approval{ID: approvalID, Status: domain.ApprovalStatusPending},
	}
	reopenResponse := httptest.NewRecorder()
	router.ServeHTTP(reopenResponse, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/late-data",
		`{"original_financial_entry_id":"`+entryID.String()+`","amount_minor":10000000,"direction":"in","reason":"data material"}`))
	if reopenResponse.Code != http.StatusAccepted {
		t.Fatalf("reopen candidate status = %d, want 202; body=%s", reopenResponse.Code, reopenResponse.Body.String())
	}
	var reopenBody periodLateDataResponse
	if err := json.NewDecoder(reopenResponse.Body).Decode(&reopenBody); err != nil {
		t.Fatalf("decode reopen response: %v", err)
	}
	if reopenBody.Classification != "reopen_candidate" || reopenBody.Reopen == nil ||
		reopenBody.Reopen.ApprovalID != approvalID || reopenBody.Reopen.Period.Status != "pending_reopen" {
		t.Errorf("reopen body = %+v", reopenBody)
	}

	service.err = repository.ErrPeriodLateDataNotAllowed
	blocked := httptest.NewRecorder()
	router.ServeHTTP(blocked, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/late-data",
		`{"original_financial_entry_id":"`+entryID.String()+`","amount_minor":100000,"direction":"in","reason":"x"}`))
	if blocked.Code != http.StatusConflict {
		t.Fatalf("blocked status = %d, want 409; body=%s", blocked.Code, blocked.Body.String())
	}
	service.err = repository.ErrInvalidReference
	invalid := httptest.NewRecorder()
	router.ServeHTTP(invalid, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/late-data",
		`{"original_financial_entry_id":"`+entryID.String()+`","amount_minor":100000,"direction":"in","reason":"x"}`))
	if invalid.Code != http.StatusUnprocessableEntity {
		t.Fatalf("invalid reference status = %d, want 422; body=%s", invalid.Code, invalid.Body.String())
	}
	service.err = &period.ValidationError{Fields: []period.FieldError{{Field: "amount_minor", Message: "must be greater than 0"}}}
	validation := httptest.NewRecorder()
	router.ServeHTTP(validation, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/late-data",
		`{"original_financial_entry_id":"`+entryID.String()+`","amount_minor":0,"direction":"in","reason":"x"}`))
	if validation.Code != http.StatusBadRequest {
		t.Fatalf("validation status = %d, want 400; body=%s", validation.Code, validation.Body.String())
	}
}

func TestPeriodCloseEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	now := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	closedAt := time.Date(2026, 2, 1, 3, 0, 0, 0, time.UTC)
	service := &fakePeriodService{closeResult: period.CloseResult{
		Period: domain.Period{
			ID: periodID, StartDate: now, EndDate: now, Timezone: "GMT+7",
			Status: domain.PeriodStatusClosed, ClosedAt: &closedAt, Version: 2, CreatedAt: now,
		},
		Summary: domain.PeriodCloseSummary{OpenMedium: 1, OpenTotal: 1, ResolvedTotal: 2, RunCount: 1},
	}}
	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "supervisor can close", role: domain.RoleSupervisor, wantStatus: http.StatusOK},
		{name: "analyst forbidden", role: domain.RoleAnalyst, wantStatus: http.StatusForbidden},
		{name: "admin forbidden", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:   &fakeAuthService{principal: principalWithRoles(test.role)},
				Period: service,
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/close", `{"note":"bawa medium"}`))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
	if !service.closeCalled || service.lastClose.Note != "bawa medium" || service.lastID != periodID {
		t.Errorf("close call = %+v id=%s", service.lastClose, service.lastID)
	}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleSupervisor)},
		Period: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/close", `{"note":"bawa medium"}`))
	var body periodCloseResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "closed" || body.Summary.OpenMedium != 1 || body.Note != "bawa medium" {
		t.Errorf("body = %+v", body)
	}

	service.err = &repository.PeriodCloseBlockedError{Summary: domain.PeriodCloseSummary{OpenCritical: 2, OpenHigh: 1}}
	blocked := httptest.NewRecorder()
	router.ServeHTTP(blocked, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/close", `{}`))
	if blocked.Code != http.StatusConflict {
		t.Fatalf("blocked status = %d, want 409; body=%s", blocked.Code, blocked.Body.String())
	}
	service.err = &period.ValidationError{Fields: []period.FieldError{{Field: "note", Message: "is required"}}}
	validation := httptest.NewRecorder()
	router.ServeHTTP(validation, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/close", `{}`))
	if validation.Code != http.StatusBadRequest {
		t.Fatalf("validation status = %d, want 400; body=%s", validation.Code, validation.Body.String())
	}
	service.err = repository.ErrPeriodCloseNotAllowed
	conflict := httptest.NewRecorder()
	router.ServeHTTP(conflict, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/close", `{}`))
	if conflict.Code != http.StatusConflict {
		t.Fatalf("state conflict status = %d, want 409; body=%s", conflict.Code, conflict.Body.String())
	}
}

func TestPeriodRequestReopenEndpoint(t *testing.T) {
	gin.SetMode(gin.TestMode)
	periodID := uuid.New()
	approvalID := uuid.New()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	service := &fakePeriodService{reopenResult: period.ReopenResult{
		Period: domain.Period{
			ID: periodID, StartDate: now, EndDate: now, Timezone: "GMT+7",
			Status: domain.PeriodStatusPendingReopen, Version: 2, CreatedAt: now,
		},
		Approval: domain.Approval{ID: approvalID, Status: domain.ApprovalStatusPending},
	}}
	tests := []struct {
		name       string
		role       domain.RoleName
		wantStatus int
	}{
		{name: "analyst can request", role: domain.RoleAnalyst, wantStatus: http.StatusAccepted},
		{name: "supervisor can request", role: domain.RoleSupervisor, wantStatus: http.StatusAccepted},
		{name: "admin forbidden", role: domain.RoleAdmin, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:   &fakeAuthService{principal: principalWithRoles(test.role)},
				Period: service,
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/request-reopen", `{"reason":"data provider terlambat"}`))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
	if !service.reopenCalled || service.lastReopen.Reason != "data provider terlambat" || service.lastID != periodID {
		t.Errorf("reopen call = %+v id=%s", service.lastReopen, service.lastID)
	}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principalWithRoles(domain.RoleSupervisor)},
		Period: service,
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/request-reopen", `{"reason":"data provider terlambat"}`))
	var body periodReopenResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ApprovalID == nil || *body.ApprovalID != approvalID || body.Status != "pending_reopen" {
		t.Errorf("body = %+v", body)
	}

	service.err = repository.ErrPeriodReopenNotAllowed
	conflict := httptest.NewRecorder()
	router.ServeHTTP(conflict, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/request-reopen", `{"reason":"x"}`))
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want 409; body=%s", conflict.Code, conflict.Body.String())
	}
	service.err = &period.ValidationError{Fields: []period.FieldError{{Field: "reason", Message: "is required"}}}
	validation := httptest.NewRecorder()
	router.ServeHTTP(validation, authenticatedRequest(http.MethodPost, "/v1/periods/"+periodID.String()+"/request-reopen", `{"reason":""}`))
	if validation.Code != http.StatusBadRequest {
		t.Fatalf("validation status = %d, want 400; body=%s", validation.Code, validation.Body.String())
	}
}

func TestCreatePeriodForwardsInputAndErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	principal := principalWithRoles(domain.RoleAdmin)
	service := &fakePeriodService{created: domain.Period{
		ID:        uuid.New(),
		StartDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
		Timezone:  "GMT+7",
		Status:    domain.PeriodStatusOpen,
		Version:   1,
	}}
	router := NewRouter(RouterConfig{
		Auth:   &fakeAuthService{principal: principal},
		Period: service,
	})
	request := authenticatedRequest(http.MethodPost, "/v1/periods",
		`{"start_date":"2026-02-01","end_date":"2026-02-28","timezone":"GMT+7"}`)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", response.Code, response.Body.String())
	}
	if !service.createCalled || service.lastInput.StartDate != "2026-02-01" || service.lastInput.EndDate != "2026-02-28" {
		t.Errorf("create input = %+v", service.lastInput)
	}
	if service.lastAudit.ActorType != domain.AuditActorUser || service.lastAudit.ActorID == nil || *service.lastAudit.ActorID != principal.User.ID {
		t.Errorf("audit = %+v", service.lastAudit)
	}
	if service.lastTenant.OrganizationID() != principal.Organization.ID {
		t.Errorf("tenant = %s", service.lastTenant.OrganizationID())
	}
	var created periodResponse
	if err := json.NewDecoder(response.Body).Decode(&created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.StartDate != "2026-02-01" || created.EndDate != "2026-02-28" || created.Status != "open" {
		t.Errorf("created = %+v", created)
	}

	tests := []struct {
		name       string
		err        error
		body       string
		wantStatus int
	}{
		{name: "validation", err: &period.ValidationError{Fields: []period.FieldError{{Field: "start_date", Message: "must use YYYY-MM-DD"}}}, wantStatus: http.StatusBadRequest},
		{name: "overlap conflict", err: repository.ErrConflict, wantStatus: http.StatusConflict},
		{name: "not found", err: repository.ErrNotFound, wantStatus: http.StatusNotFound},
		{name: "invalid body", body: `{`, wantStatus: http.StatusBadRequest},
		{name: "internal", err: context.DeadlineExceeded, wantStatus: http.StatusInternalServerError},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakePeriodService{err: test.err}
			router := NewRouter(RouterConfig{
				Auth:   &fakeAuthService{principal: principal},
				Period: service,
			})
			body := test.body
			if body == "" {
				body = `{"start_date":"2026-01-15","end_date":"2026-02-15"}`
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, authenticatedRequest(http.MethodPost, "/v1/periods", body))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}
