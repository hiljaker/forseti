package httpserver

import (
	"encoding/json"
	stdhttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func decodeError(t *testing.T, res *httptest.ResponseRecorder) ErrorResponse {
	t.Helper()

	var body ErrorResponse
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	return body
}

func TestNoRouteJSON(t *testing.T) {
	router := NewRouter(RouterConfig{})
	req := httptest.NewRequest(stdhttp.MethodGet, "/missing", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != stdhttp.StatusNotFound {
		t.Fatalf("status = %d, want %d", res.Code, stdhttp.StatusNotFound)
	}

	body := decodeError(t, res)
	if body.Error.Code != CodeNotFound {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeNotFound)
	}
	if body.Error.RequestID == "" {
		t.Error("request_id is empty")
	}
	if got := res.Header().Get(requestIDHeader); got != body.Error.RequestID {
		t.Errorf("header request id = %q, body request id = %q", got, body.Error.RequestID)
	}
}

func TestNoMethodJSON(t *testing.T) {
	router := NewRouter(RouterConfig{})
	req := httptest.NewRequest(stdhttp.MethodPost, "/healthz", nil)
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != stdhttp.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", res.Code, stdhttp.StatusMethodNotAllowed)
	}

	body := decodeError(t, res)
	if body.Error.Code != CodeMethodNotAllowed {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeMethodNotAllowed)
	}
}

func TestAbortValidation(t *testing.T) {
	router := gin.New()
	router.Use(requestIDMiddleware())
	router.GET("/validate", func(c *gin.Context) {
		AbortValidation(c, []FieldError{{Field: "amount_minor", Message: "must be greater than 0"}})
	})

	req := httptest.NewRequest(stdhttp.MethodGet, "/validate", nil)
	req.Header.Set(requestIDHeader, "test-validation")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != stdhttp.StatusBadRequest {
		t.Fatalf("status = %d, want %d", res.Code, stdhttp.StatusBadRequest)
	}

	body := decodeError(t, res)
	if body.Error.Code != CodeValidation {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeValidation)
	}
	if len(body.Error.FieldErrors) != 1 {
		t.Fatalf("field_errors length = %d, want 1", len(body.Error.FieldErrors))
	}
	if body.Error.FieldErrors[0].Field != "amount_minor" {
		t.Errorf("field = %q, want amount_minor", body.Error.FieldErrors[0].Field)
	}
	if body.Error.RequestID != "test-validation" {
		t.Errorf("request_id = %q, want test-validation", body.Error.RequestID)
	}
}

func TestRecoveryJSON(t *testing.T) {
	router := gin.New()
	router.Use(requestIDMiddleware(), recoveryMiddleware(defaultLogger()))
	router.GET("/panic", func(c *gin.Context) {
		panic("boom")
	})

	req := httptest.NewRequest(stdhttp.MethodGet, "/panic", nil)
	req.Header.Set(requestIDHeader, "test-panic")
	res := httptest.NewRecorder()

	router.ServeHTTP(res, req)

	if res.Code != stdhttp.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", res.Code, stdhttp.StatusInternalServerError)
	}

	body := decodeError(t, res)
	if body.Error.Code != CodeInternal {
		t.Errorf("code = %q, want %q", body.Error.Code, CodeInternal)
	}
	if body.Error.RequestID != "test-panic" {
		t.Errorf("request_id = %q, want test-panic", body.Error.RequestID)
	}
}
