package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/ingestion"
	"github.com/hiljaker/forseti/internal/repository"
)

type fakeImportService struct {
	result    ingestion.UploadResult
	imports   []domain.ImportBatch
	batch     domain.ImportBatch
	rowErrors []domain.ImportRowError
	err       error

	lastInput  ingestion.UploadInput
	lastTenant repository.Tenant
}

func (f *fakeImportService) Upload(_ context.Context, tenant repository.Tenant, input ingestion.UploadInput) (ingestion.UploadResult, error) {
	f.lastTenant = tenant
	f.lastInput = input
	return f.result, f.err
}

func (f *fakeImportService) List(_ context.Context, tenant repository.Tenant, _, _ string) ([]domain.ImportBatch, error) {
	f.lastTenant = tenant
	return f.imports, f.err
}

func (f *fakeImportService) Get(_ context.Context, tenant repository.Tenant, _ uuid.UUID) (domain.ImportBatch, error) {
	f.lastTenant = tenant
	return f.batch, f.err
}

func (f *fakeImportService) Errors(_ context.Context, tenant repository.Tenant, _ uuid.UUID) ([]domain.ImportRowError, error) {
	f.lastTenant = tenant
	return f.rowErrors, f.err
}

func multipartImportRequest(t *testing.T, sourceType, providerID, filename, content string) *http.Request {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if err := writer.WriteField("source_type", sourceType); err != nil {
		t.Fatalf("write source_type: %v", err)
	}
	if providerID != "" {
		if err := writer.WriteField("provider_account_id", providerID); err != nil {
			t.Fatalf("write provider_account_id: %v", err)
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/v1/imports", body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-token"})
	return request
}

func TestImportPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeImportService{
		result: ingestion.UploadResult{Batch: domain.ImportBatch{ID: uuid.New(), Status: domain.ImportStatusReceived}},
	}

	tests := []struct {
		name       string
		role       domain.RoleName
		method     string
		path       string
		wantStatus int
	}{
		{name: "analyst can upload", role: domain.RoleAnalyst, method: http.MethodPost, path: "/v1/imports", wantStatus: http.StatusAccepted},
		{name: "supervisor can upload", role: domain.RoleSupervisor, method: http.MethodPost, path: "/v1/imports", wantStatus: http.StatusAccepted},
		{name: "admin cannot upload", role: domain.RoleAdmin, method: http.MethodPost, path: "/v1/imports", wantStatus: http.StatusForbidden},
		{name: "analyst can list", role: domain.RoleAnalyst, method: http.MethodGet, path: "/v1/imports", wantStatus: http.StatusOK},
		{name: "admin can list", role: domain.RoleAdmin, method: http.MethodGet, path: "/v1/imports", wantStatus: http.StatusOK},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:           &fakeAuthService{principal: principalWithRoles(test.role)},
				Imports:        service,
				ImportMaxBytes: 1 << 20,
			})
			var request *http.Request
			if test.method == http.MethodPost {
				request = multipartImportRequest(t, "provider_report", providerID.String(), "report.csv", "a,b\n1,2\n")
			} else {
				request = authenticatedRequest(test.method, test.path, "")
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestUploadImportResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	importID := uuid.New()
	service := &fakeImportService{
		result: ingestion.UploadResult{Batch: domain.ImportBatch{
			ID:         importID,
			Status:     domain.ImportStatusReceived,
			Checksum:   "abc123",
			Filename:   "report.csv",
			SourceType: domain.ImportSourceTypeProviderReport,
		}},
	}
	router := NewRouter(RouterConfig{
		Auth:           &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Imports:        service,
		ImportMaxBytes: 1 << 20,
	})

	request := multipartImportRequest(t, "provider_report", providerID.String(), "report.csv", "a,b\n1,2\n")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusAccepted, response.Body.String())
	}
	var body importUploadResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ImportID != importID || body.Status != "received" || body.Checksum != "abc123" {
		t.Errorf("body = %+v", body)
	}
	if service.lastInput.Filename != "report.csv" {
		t.Errorf("filename = %q", service.lastInput.Filename)
	}
	if service.lastInput.ProviderAccountID == nil || *service.lastInput.ProviderAccountID != providerID {
		t.Errorf("provider id = %v, want %s", service.lastInput.ProviderAccountID, providerID)
	}
	if service.lastInput.Audit.ActorType != domain.AuditActorUser {
		t.Errorf("audit actor = %q", service.lastInput.Audit.ActorType)
	}
}

func TestImportErrorMapping(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "validation", err: &ingestion.ValidationError{Fields: []ingestion.FieldError{{Field: "file", Message: "bad"}}}, wantStatus: http.StatusBadRequest, wantCode: CodeValidation},
		{name: "too large", err: ingestion.ErrFileTooLarge, wantStatus: http.StatusRequestEntityTooLarge, wantCode: CodePayloadTooLarge},
		{name: "unsupported", err: ingestion.ErrUnsupportedSource, wantStatus: http.StatusUnprocessableEntity, wantCode: CodeUnprocessable},
		{name: "storage", err: ingestion.ErrStorageUnavailable, wantStatus: http.StatusServiceUnavailable, wantCode: CodeUnavailable},
		{name: "not found", err: repository.ErrNotFound, wantStatus: http.StatusNotFound, wantCode: CodeNotFound},
		{name: "conflict", err: repository.ErrConflict, wantStatus: http.StatusConflict, wantCode: CodeDuplicate},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := &fakeImportService{err: test.err}
			router := NewRouter(RouterConfig{
				Auth:           &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
				Imports:        service,
				ImportMaxBytes: 1 << 20,
			})
			request := multipartImportRequest(t, "provider_report", providerID.String(), "report.csv", "x")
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
		})
	}
}

func TestImportListAndErrorsResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	importID := uuid.New()
	service := &fakeImportService{
		imports: []domain.ImportBatch{{
			ID:          importID,
			SourceType:  domain.ImportSourceTypeProviderReport,
			Filename:    "report.csv",
			Checksum:    "abc",
			Status:      domain.ImportStatusCompletedWithErrors,
			TotalRows:   100,
			ValidRows:   97,
			InvalidRows: 3,
			ReceivedAt:  time.Now().UTC(),
		}},
		batch: domain.ImportBatch{
			ID:         importID,
			SourceType: domain.ImportSourceTypeProviderReport,
			Filename:   "report.csv",
			Checksum:   "abc",
			Status:     domain.ImportStatusCompletedWithErrors,
			ReceivedAt: time.Now().UTC(),
		},
		rowErrors: []domain.ImportRowError{{
			ID:            uuid.New(),
			ImportBatchID: importID,
			RowNumber:     3,
			Field:         "amount_minor",
			ErrorCode:     "INVALID_AMOUNT",
			ErrorMessage:  "must be greater than 0",
			RowHash:       "hash",
		}},
	}
	router := NewRouter(RouterConfig{
		Auth:    &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Imports: service,
	})

	request := authenticatedRequest(http.MethodGet, "/v1/imports", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("list status = %d", response.Code)
	}
	var listBody struct {
		Data []importResponse `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody.Data) != 1 || listBody.Data[0].ValidRows != 97 {
		t.Errorf("list data = %+v", listBody.Data)
	}

	request = authenticatedRequest(http.MethodGet, "/v1/imports/"+importID.String(), "")
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("detail status = %d", response.Code)
	}

	request = authenticatedRequest(http.MethodGet, "/v1/imports/"+importID.String()+"/errors", "")
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("errors status = %d", response.Code)
	}
	var errorsBody struct {
		Data []importRowErrorResponse `json:"data"`
	}
	if err := json.NewDecoder(response.Body).Decode(&errorsBody); err != nil {
		t.Fatalf("decode errors: %v", err)
	}
	if len(errorsBody.Data) != 1 || errorsBody.Data[0].ErrorCode != "INVALID_AMOUNT" {
		t.Errorf("errors data = %+v", errorsBody.Data)
	}
}
