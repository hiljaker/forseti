package httpserver

import (
	stdhttp "net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoints(t *testing.T) {
	router := NewRouter()

	for _, path := range []string{"/healthz", "/readyz"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(stdhttp.MethodGet, path, nil)
			res := httptest.NewRecorder()

			router.ServeHTTP(res, req)

			if res.Code != stdhttp.StatusOK {
				t.Fatalf("status = %d, want %d", res.Code, stdhttp.StatusOK)
			}
		})
	}
}
