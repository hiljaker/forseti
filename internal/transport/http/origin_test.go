package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/domain"
	"golang.org/x/time/rate"
)

func TestOriginProtectionAllowlistAndCORS(t *testing.T) {
	service := &fakeAuthService{
		loginResult: auth.LoginResult{
			Token:     "session-token",
			ExpiresAt: time.Now().Add(time.Hour),
		},
	}
	router := NewRouter(RouterConfig{
		Auth:           service,
		AllowedOrigins: []string{"https://dashboard.example.test"},
	})
	loginBody := `{"organization_slug":"nus","email":"analyst@example.test","password":"demo-password"}`

	allowed := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(loginBody))
	allowed.Header.Set("Content-Type", "application/json")
	allowed.Header.Set("Origin", "https://dashboard.example.test")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, allowed)
	if response.Code != http.StatusOK {
		t.Fatalf("allowed origin status = %d, want 200; body=%s", response.Code, response.Body.String())
	}
	if got := response.Header().Get("Access-Control-Allow-Origin"); got != "https://dashboard.example.test" {
		t.Errorf("ACAO = %q, want allowed origin", got)
	}
	if got := response.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Errorf("ACAC = %q, want true", got)
	}
	if !strings.Contains(response.Header().Get("Vary"), "Origin") {
		t.Errorf("Vary = %q, want Origin", response.Header().Get("Vary"))
	}

	preflight := httptest.NewRequest(http.MethodOptions, "/v1/auth/login", nil)
	preflight.Header.Set("Origin", "https://dashboard.example.test")
	preflight.Header.Set("Access-Control-Request-Method", "POST")
	preflightResponse := httptest.NewRecorder()
	router.ServeHTTP(preflightResponse, preflight)
	if preflightResponse.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", preflightResponse.Code)
	}
	if !strings.Contains(preflightResponse.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Errorf("allow methods = %q", preflightResponse.Header().Get("Access-Control-Allow-Methods"))
	}

	disallowed := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(loginBody))
	disallowed.Header.Set("Content-Type", "application/json")
	disallowed.Header.Set("Origin", "https://evil.example.test")
	disallowedResponse := httptest.NewRecorder()
	router.ServeHTTP(disallowedResponse, disallowed)
	if disallowedResponse.Code != http.StatusForbidden {
		t.Fatalf("disallowed origin mutation status = %d, want 403; body=%s", disallowedResponse.Code, disallowedResponse.Body.String())
	}
	if disallowedResponse.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("disallowed origin received ACAO header")
	}

	getRequest := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	getRequest.Header.Set("Origin", "https://evil.example.test")
	getResponse := httptest.NewRecorder()
	router.ServeHTTP(getResponse, getRequest)
	if getResponse.Code != http.StatusOK {
		t.Fatalf("disallowed origin GET status = %d, want 200", getResponse.Code)
	}
	if getResponse.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("disallowed origin GET received ACAO header")
	}
}

func TestOriginProtectionRejectsSessionMutationWithoutOrigin(t *testing.T) {
	router := NewRouter(RouterConfig{
		Auth:           &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		AllowedOrigins: []string{"https://dashboard.example.test"},
	})

	withoutOrigin := authenticatedRequest(http.MethodPost, "/v1/auth/logout", "")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, withoutOrigin)
	if response.Code != http.StatusForbidden {
		t.Fatalf("session mutation without Origin status = %d, want 403; body=%s", response.Code, response.Body.String())
	}
	if body := decodeError(t, response); body.Error.Code != CodeForbidden {
		t.Errorf("error code = %q, want %q", body.Error.Code, CodeForbidden)
	}

	withOrigin := authenticatedRequest(http.MethodPost, "/v1/auth/logout", "")
	withOrigin.Header.Set("Origin", "https://dashboard.example.test")
	allowedResponse := httptest.NewRecorder()
	router.ServeHTTP(allowedResponse, withOrigin)
	if allowedResponse.Code != http.StatusNoContent {
		t.Fatalf("session mutation with allowed Origin status = %d, want 204; body=%s", allowedResponse.Code, allowedResponse.Body.String())
	}
}

func TestTrustedProxiesControlClientIP(t *testing.T) {
	login := func(router http.Handler, email, forwardedFor string) int {
		t.Helper()
		body, err := json.Marshal(map[string]string{
			"organization_slug": "nus",
			"email":             email,
			"password":          "wrong",
		})
		if err != nil {
			t.Fatalf("marshal login: %v", err)
		}
		request := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(string(body)))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Forwarded-For", forwardedFor)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response.Code
	}

	untrusted := NewRouter(RouterConfig{
		Auth:             &fakeAuthService{loginErr: auth.ErrInvalidCredentials},
		loginRateLimiter: newRateLimiter(rate.Every(time.Hour), 1),
	})
	if code := login(untrusted, "one@example.test", "203.0.113.1"); code != http.StatusUnauthorized {
		t.Fatalf("untrusted first status = %d, want 401", code)
	}
	if code := login(untrusted, "two@example.test", "203.0.113.2"); code != http.StatusTooManyRequests {
		t.Fatalf("untrusted spoofed forwarded-for status = %d, want 429 (headers ignored)", code)
	}

	trusted := NewRouter(RouterConfig{
		Auth:             &fakeAuthService{loginErr: auth.ErrInvalidCredentials},
		TrustedProxies:   []string{"192.0.2.1"},
		loginRateLimiter: newRateLimiter(rate.Every(time.Hour), 1),
	})
	if code := login(trusted, "one@example.test", "203.0.113.1"); code != http.StatusUnauthorized {
		t.Fatalf("trusted first status = %d, want 401", code)
	}
	if code := login(trusted, "two@example.test", "203.0.113.2"); code != http.StatusUnauthorized {
		t.Fatalf("trusted different client IP status = %d, want 401", code)
	}
	if code := login(trusted, "three@example.test", "203.0.113.1"); code != http.StatusTooManyRequests {
		t.Fatalf("trusted repeated client IP status = %d, want 429", code)
	}
}

func TestAPIRateLimit(t *testing.T) {
	router := NewRouter(RouterConfig{
		Auth:           &fakeAuthService{principal: principalWithRoles(domain.RoleAnalyst)},
		apiRateLimiter: newRateLimiter(rate.Every(time.Hour), 1),
	})

	first := httptest.NewRecorder()
	router.ServeHTTP(first, authenticatedRequest(http.MethodGet, "/v1/me", ""))
	if first.Code != http.StatusOK {
		t.Fatalf("first request status = %d, want 200; body=%s", first.Code, first.Body.String())
	}
	second := httptest.NewRecorder()
	router.ServeHTTP(second, authenticatedRequest(http.MethodGet, "/v1/me", ""))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second request status = %d, want 429; body=%s", second.Code, second.Body.String())
	}
	if second.Header().Get("Retry-After") == "" {
		t.Error("Retry-After header is empty")
	}
	if body := decodeError(t, second); body.Error.Code != CodeRateLimited {
		t.Errorf("error code = %q, want %q", body.Error.Code, CodeRateLimited)
	}
}
