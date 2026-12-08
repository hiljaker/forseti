package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error {
	return s.err
}

func TestHealthEndpoint(t *testing.T) {
	router := NewRouter(stubPinger{})

	req := httptest.NewRequest(stdhttp.MethodGet, "/healthz", nil)
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)

	if res.Code != stdhttp.StatusOK {
		t.Fatalf("status = %d, want %d", res.Code, stdhttp.StatusOK)
	}
}

func TestReadinessEndpoint(t *testing.T) {
	tests := []struct {
		name     string
		db       DBPinger
		wantCode int
		wantDB   string
	}{
		{
			name:     "database ready",
			db:       stubPinger{},
			wantCode: stdhttp.StatusOK,
			wantDB:   "ok",
		},
		{
			name:     "database unavailable",
			db:       stubPinger{err: errors.New("connection refused")},
			wantCode: stdhttp.StatusServiceUnavailable,
			wantDB:   "unavailable",
		},
		{
			name:     "database not configured",
			db:       nil,
			wantCode: stdhttp.StatusServiceUnavailable,
			wantDB:   "not configured",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router := NewRouter(tt.db)

			req := httptest.NewRequest(stdhttp.MethodGet, "/readyz", nil)
			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			if res.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", res.Code, tt.wantCode)
			}

			body := decodeReadiness(t, res)
			if body.Checks["database"] != tt.wantDB {
				t.Errorf("database check = %q, want %q", body.Checks["database"], tt.wantDB)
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
