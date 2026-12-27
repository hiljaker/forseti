package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/ingestion"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeImportService struct {
	result    ingestion.UploadResult
	imports   []domain.ImportBatch
	batch     domain.ImportBatch
	rowErrors []domain.ImportRowError
	err       error

	lastInput         ingestion.UploadInput
	lastTenant        repository.Tenant
	presignResult     ingestion.PresignUploadResult
	lastPresignInput  ingestion.PresignUploadInput
	lastCompleteInput ingestion.CompletePresignedUploadInput
}

func (f *fakeImportService) Upload(_ context.Context, tenant repository.Tenant, input ingestion.UploadInput) (ingestion.UploadResult, error) {
	f.lastTenant = tenant
	f.lastInput = input
	return f.result, f.err
}

func (f *fakeImportService) PresignUpload(_ context.Context, tenant repository.Tenant, input ingestion.PresignUploadInput) (ingestion.PresignUploadResult, error) {
	f.lastTenant = tenant
	f.lastPresignInput = input
	return f.presignResult, f.err
}

func (f *fakeImportService) CompletePresignedUpload(_ context.Context, tenant repository.Tenant, input ingestion.CompletePresignedUploadInput) (ingestion.UploadResult, error) {
	f.lastTenant = tenant
	f.lastCompleteInput = input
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

func jsonImportRequest(t *testing.T, path, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "session-token"})
	return request
}

func TestImportPresignPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	service := &fakeImportService{
		presignResult: ingestion.PresignUploadResult{
			UploadURL:   "https://r2.example/upload",
			ObjectKey:   "org/1/provider_report/2026/12/abc",
			ContentType: "text/csv",
			ExpiresAt:   time.Now().UTC().Add(15 * time.Minute),
		},
		result: ingestion.UploadResult{Batch: domain.ImportBatch{ID: uuid.New(), Status: domain.ImportStatusReceived}},
	}
	body := `{"source_type":"provider_report","provider_account_id":"` + providerID.String() + `","filename":"report.csv","size_bytes":128}`
	completeBody := `{"source_type":"provider_report","provider_account_id":"` + providerID.String() + `","filename":"report.csv","size_bytes":128,"object_key":"org/1/provider_report/2026/12/abc"}`
	tests := []struct {
		name       string
		role       domain.RoleName
		path       string
		body       string
		wantStatus int
	}{
		{name: "analyst can presign", role: domain.RoleAnalyst, path: "/v1/import-uploads", body: body, wantStatus: http.StatusCreated},
		{name: "supervisor can presign", role: domain.RoleSupervisor, path: "/v1/import-uploads", body: body, wantStatus: http.StatusCreated},
		{name: "admin cannot presign", role: domain.RoleAdmin, path: "/v1/import-uploads", body: body, wantStatus: http.StatusForbidden},
		{name: "analyst can complete", role: domain.RoleAnalyst, path: "/v1/import-uploads/complete", body: completeBody, wantStatus: http.StatusAccepted},
		{name: "admin cannot complete", role: domain.RoleAdmin, path: "/v1/import-uploads/complete", body: completeBody, wantStatus: http.StatusForbidden},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:           &fakeAuthService{principal: principalWithRoles(test.role)},
				Imports:        service,
				ImportMaxBytes: 1 << 20,
			})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, jsonImportRequest(t, test.path, test.body))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestPresignImportUploadResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	providerID := uuid.New()
	expiresAt := time.Date(2026, 12, 20, 4, 0, 0, 0, time.UTC)
	service := &fakeImportService{
		presignResult: ingestion.PresignUploadResult{
			UploadURL:   "https://account.r2.cloudflarestorage.com/forsetti-raw/key?X-Amz-Signature=abc",
			ObjectKey:   "org/11111111-1111-4111-8111-111111111111/provider_report/2026/12/raw",
			ContentType: "text/csv",
			ExpiresAt:   expiresAt,
		},
	}
	router := NewRouter(RouterConfig{
		Auth:           &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		Imports:        service,
		ImportMaxBytes: 1 << 20,
	})
	body := `{"source_type":"provider_report","provider_account_id":"` + providerID.String() + `","filename":"report.csv","size_bytes":128}`
	response := httptest.NewRecorder()
	router.ServeHTTP(response, jsonImportRequest(t, "/v1/import-uploads", body))
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	var responseBody importPresignResponse
	if err := json.NewDecoder(response.Body).Decode(&responseBody); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if responseBody.Method != "PUT" || responseBody.UploadURL != service.presignResult.UploadURL || responseBody.ObjectKey != service.presignResult.ObjectKey {
		t.Errorf("response = %+v", responseBody)
	}
	if responseBody.Headers["Content-Type"] != "text/csv" {
		t.Errorf("headers = %+v", responseBody.Headers)
	}
	if !responseBody.ExpiresAt.Equal(expiresAt) {
		t.Errorf("expires_at = %v, want %v", responseBody.ExpiresAt, expiresAt)
	}
	if service.lastPresignInput.Filename != "report.csv" || service.lastPresignInput.Size != 128 {
		t.Errorf("input = %+v", service.lastPresignInput)
	}
	if service.lastPresignInput.ProviderAccountID == nil || *service.lastPresignInput.ProviderAccountID != providerID {
		t.Errorf("provider id = %v", service.lastPresignInput.ProviderAccountID)
	}
	if service.lastPresignInput.Audit.ActorType != domain.AuditActorUser {
		t.Errorf("audit actor = %q", service.lastPresignInput.Audit.ActorType)
	}
}

func TestCompletePresignedImportResponse(t *testing.T) {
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
	objectKey := "org/11111111-1111-4111-8111-111111111111/provider_report/2026/12/abc"
	body := `{"source_type":"provider_report","provider_account_id":"` + providerID.String() + `","filename":"report.csv","size_bytes":128,"object_key":"` + objectKey + `"}`
	response := httptest.NewRecorder()
	router.ServeHTTP(response, jsonImportRequest(t, "/v1/import-uploads/complete", body))
	if response.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusAccepted, response.Body.String())
	}
	var responseBody importUploadResponse
	if err := json.NewDecoder(response.Body).Decode(&responseBody); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if responseBody.ImportID != importID || responseBody.Checksum != "abc123" {
		t.Errorf("response = %+v", responseBody)
	}
	if service.lastCompleteInput.ObjectKey != objectKey || service.lastCompleteInput.Size != 128 {
		t.Errorf("input = %+v", service.lastCompleteInput)
	}
	if service.lastCompleteInput.Audit.ActorType != domain.AuditActorUser {
		t.Errorf("audit actor = %q", service.lastCompleteInput.Audit.ActorType)
	}
}
