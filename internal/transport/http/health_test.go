package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/hiljaker/forsetti/internal/platform/health"
)

type stubChecker struct {
	name string
	err  error
}

func (s stubChecker) Name() string {
	return s.name
}

func (s stubChecker) Check(context.Context) error {
	return s.err
}

func TestHealthEndpoint(t *testing.T) {
	router := NewRouter(RouterConfig{})

	req := httptest.NewRequest(stdhttp.MethodGet, "/healthz", nil)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != stdhttp.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, stdhttp.StatusOK)
	}
}

func TestReadinessEndpoint(t *testing.T) {
	tests := []struct {
		name       string
		checkers   []health.Checker
		wantCode   int
		wantChecks map[string]string
	}{
		{
			name: "all ready",
			checkers: []health.Checker{
				stubChecker{name: "database"},
				stubChecker{name: "queue"},
				stubChecker{name: "storage"},
			},
			wantCode: stdhttp.StatusOK,
			wantChecks: map[string]string{
				"database": "ok",
				"queue":    "ok",
				"storage":  "ok",
			},
		},
		{
			name: "database unavailable",
			checkers: []health.Checker{
				stubChecker{name: "database", err: errors.New("connection refused")},
				stubChecker{name: "queue"},
				stubChecker{name: "storage"},
			},
			wantCode: stdhttp.StatusServiceUnavailable,
			wantChecks: map[string]string{
				"database": "unavailable",
				"queue":    "ok",
				"storage":  "ok",
			},
		},
		{
			name: "queue not configured",
			checkers: []health.Checker{
				stubChecker{name: "database"},
				stubChecker{name: "queue", err: health.ErrNotConfigured},
				stubChecker{name: "storage"},
			},
			wantCode: stdhttp.StatusServiceUnavailable,
			wantChecks: map[string]string{
				"database": "ok",
				"queue":    "not configured",
				"storage":  "ok",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := NewRouter(RouterConfig{Checkers: tt.checkers})

			req := httptest.NewRequest(stdhttp.MethodGet, "/readyz", nil)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			if res.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", res.Code, tt.wantCode)
			}

			body := decodeReadiness(t, res)
			for name, want := range tt.wantChecks {
				if body.Checks[name] != want {
					t.Errorf("check %q = %q, want %q", name, body.Checks[name], want)
				}
			}
		})
	}
}

func decodeReadiness(t *testing.T, res *httptest.ResponseRecorder) readinessResponse {
	t.Helper()

	var body readinessResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode readiness response: %v", err)
	}
	return body
}
