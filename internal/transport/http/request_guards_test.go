package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/platform/health"
	"golang.org/x/time/rate"
)

func TestRequestGuardsRejectOversizedJSON(t *testing.T) {
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{}})

	body := strings.Repeat("a", maxJSONBodyBytes+1)
	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
	if body := decodeError(t, response); body.Error.Code != CodePayloadTooLarge {
		t.Errorf("code = %q, want %q", body.Error.Code, CodePayloadTooLarge)
	}
}

func TestRequestGuardsRequireJSONForBodies(t *testing.T) {
	router := NewRouter(RouterConfig{Auth: &fakeAuthService{}})

	request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(
		`{"organization_slug":"nus","email":"analyst@example.test","password":"demo-password"}`,
	))
	request.Header.Set("Content-Type", "text/plain")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnsupportedMediaType)
	}
	if body := decodeError(t, response); body.Error.Code != CodeUnsupportedMedia {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeUnsupportedMedia)
	}
}

func TestSecurityHeaders(t *testing.T) {
	router := NewRouter(RouterConfig{})

	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	headers := map[string]string{
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Referrer-Policy":           "no-referrer",
		"Cache-Control":             "no-store",
		"Strict-Transport-Security": "max-age=31536000",
	}
	for name, want := range headers {
		if got := response.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestLoginRateLimit(t *testing.T) {
	service := &fakeAuthService{loginErr: auth.ErrInvalidCredentials}
	router := NewRouter(RouterConfig{
		Auth:             service,
		loginRateLimiter: newRateLimiter(rate.Every(time.Hour), 1),
	})

	for attempt := 1; attempt <= 2; attempt++ {
		request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(
			`{"organization_slug":"nus","email":"analyst@example.test","password":"wrong"}`,
		))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)

		if attempt == 1 && response.Code != http.StatusUnauthorized {
			t.Fatalf("attempt 1 status = %d, want %d", response.Code, http.StatusUnauthorized)
		}
		if attempt == 2 {
			if response.Code != http.StatusTooManyRequests {
				t.Fatalf("attempt 2 status = %d, want %d", response.Code, http.StatusTooManyRequests)
			}
			if body := decodeError(t, response); body.Error.Code != CodeRateLimited {
				t.Errorf("code = %q, want %q", body.Error.Code, CodeRateLimited)
			}
			if response.Header().Get("Retry-After") == "" {
				t.Error("Retry-After header is empty")
			}
		}
	}
}

type countingChecker struct {
	calls *atomic.Int32
}

func (c countingChecker) Name() string { return "database" }

func (c countingChecker) Check(context.Context) error {
	c.calls.Add(1)
	return nil
}

func TestReadinessIsCached(t *testing.T) {
	var calls atomic.Int32
	router := NewRouter(RouterConfig{
		Checkers: []health.Checker{countingChecker{calls: &calls}},
	})

	for i := 0; i < 2; i++ {
		request := httptest.NewRequest(http.MethodGet, "/readyz", nil)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, want %d", i+1, response.Code, http.StatusOK)
		}
	}

	if got := calls.Load(); got != 1 {
		t.Errorf("checker calls = %d, want 1", got)
	}
}
