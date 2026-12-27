package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/ingestion"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeWebhookService struct {
	result   ingestion.WebhookResult
	err      error
	maxBytes int64
	last     ingestion.WebhookInput
}

func (f *fakeWebhookService) MaxBytes() int64 {
	if f.maxBytes < 1 {
		return 1 << 20
	}
	return f.maxBytes
}

func (f *fakeWebhookService) Accept(_ context.Context, input ingestion.WebhookInput) (ingestion.WebhookResult, error) {
	f.last = input
	return f.result, f.err
}

type fakeProviderSyncService struct {
	syncID uuid.UUID
	err    error
}

func (f *fakeProviderSyncService) Queue(context.Context, repository.Tenant, uuid.UUID) (uuid.UUID, error) {
	return f.syncID, f.err
}

func TestWebhookHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accountID := uuid.New()
	tests := []struct {
		name       string
		service    *fakeWebhookService
		body       string
		wantStatus int
	}{
		{name: "accepted", service: &fakeWebhookService{result: ingestion.WebhookResult{EventID: uuid.New()}}, body: `{"event_id":"evt_1"}`, wantStatus: http.StatusAccepted},
		{name: "invalid signature", service: &fakeWebhookService{err: ingestion.ErrWebhookSignature}, body: `{"event_id":"evt_1"}`, wantStatus: http.StatusUnauthorized},
		{name: "secret missing", service: &fakeWebhookService{err: ingestion.ErrWebhookSecretMissing}, body: `{"event_id":"evt_1"}`, wantStatus: http.StatusServiceUnavailable},
		{name: "invalid payload", service: &fakeWebhookService{err: ingestion.ErrWebhookPayload}, body: `not-json`, wantStatus: http.StatusBadRequest},
		{name: "too large", service: &fakeWebhookService{err: ingestion.ErrWebhookPayloadTooLarge}, body: `{"event_id":"evt_1"}`, wantStatus: http.StatusRequestEntityTooLarge},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{Webhook: test.service})
			request := httptest.NewRequest(http.MethodPost, "/v1/webhooks/alpha/"+accountID.String(), bytes.NewBufferString(test.body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set(ingestion.WebhookTimestampHeader, "1700000000")
			request.Header.Set(ingestion.WebhookSignatureHeader, "sha256=test")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
}

func TestWebhookHandlerRejectsInvalidAccountID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(RouterConfig{Webhook: &fakeWebhookService{}})
	request := httptest.NewRequest(http.MethodPost, "/v1/webhooks/alpha/not-a-uuid", bytes.NewBufferString(`{}`))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", response.Code)
	}
}

func TestProviderSyncHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	accountID := uuid.New()
	syncID := uuid.New()
	tests := []struct {
		name       string
		role       domain.RoleName
		body       string
		service    *fakeProviderSyncService
		wantStatus int
	}{
		{name: "analyst can queue", role: domain.RoleAnalyst, body: `{"provider_account_id":"` + accountID.String() + `"}`, service: &fakeProviderSyncService{syncID: syncID}, wantStatus: http.StatusAccepted},
		{name: "admin cannot queue", role: domain.RoleAdmin, body: `{"provider_account_id":"` + accountID.String() + `"}`, service: &fakeProviderSyncService{syncID: syncID}, wantStatus: http.StatusForbidden},
		{name: "invalid account id", role: domain.RoleAnalyst, body: `{"provider_account_id":"bad"}`, service: &fakeProviderSyncService{}, wantStatus: http.StatusBadRequest},
		{name: "not found", role: domain.RoleAnalyst, body: `{"provider_account_id":"` + accountID.String() + `"}`, service: &fakeProviderSyncService{err: repository.ErrNotFound}, wantStatus: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{
				Auth:         &fakeAuthService{principal: principalWithRoles(test.role)},
				ProviderSync: test.service,
			})
			request := authenticatedRequest(http.MethodPost, "/v1/provider-sync", test.body)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			if test.wantStatus == http.StatusAccepted {
				var body struct {
					SyncID uuid.UUID `json:"sync_id"`
					Status string    `json:"status"`
				}
				if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if body.SyncID != syncID || body.Status != "queued" {
					t.Errorf("body = %+v", body)
				}
			}
		})
	}
}
