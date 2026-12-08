package httpserver

import (
	stdhttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestIDProvided(t *testing.T) {
	router := NewRouter(RouterConfig{})
	req := httptest.NewRequest(stdhttp.MethodGet, "/healthz", nil)
	req.Header.Set(requestIDHeader, "test-123")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if got := res.Header().Get(requestIDHeader); got != "test-123" {
		t.Fatalf("X-Request-ID = %q, want %q", got, "test-123")
	}
}

func TestRequestIDGenerated(t *testing.T) {
	router := NewRouter(RouterConfig{})
	req := httptest.NewRequest(stdhttp.MethodGet, "/healthz", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	got := res.Header().Get(requestIDHeader)
	if !strings.HasPrefix(got, generatedRequestID) {
		t.Fatalf("X-Request-ID = %q, want prefix %q", got, generatedRequestID)
	}
	if len(got) <= len(generatedRequestID) {
		t.Fatalf("X-Request-ID = %q, want generated value", got)
	}
}

func TestRequestIDInvalidReplaced(t *testing.T) {
	router := NewRouter(RouterConfig{})
	req := httptest.NewRequest(stdhttp.MethodGet, "/healthz", nil)
	req.Header.Set(requestIDHeader, strings.Repeat("a", maxRequestIDLength+1))
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	got := res.Header().Get(requestIDHeader)
	if strings.HasPrefix(got, strings.Repeat("a", maxRequestIDLength+1)) {
		t.Fatalf("X-Request-ID = %q, want replaced value", got)
	}
	if !strings.HasPrefix(got, generatedRequestID) {
		t.Fatalf("X-Request-ID = %q, want prefix %q", got, generatedRequestID)
	}
}
