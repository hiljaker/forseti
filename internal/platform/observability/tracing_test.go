package observability

import (
	"testing"
)

func TestTracePath(t *testing.T) {
	tests := map[string]string{
		"":                "/v1/traces",
		"/":               "/v1/traces",
		"/otlp":           "/otlp/v1/traces",
		"/otlp/":          "/otlp/v1/traces",
		"/otlp/v1/traces": "/otlp/v1/traces",
		"/v1/traces":      "/v1/traces",
	}

	for input, want := range tests {
		if got := tracePath(input); got != want {
			t.Errorf("tracePath(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestParseHeaders(t *testing.T) {
	headers := parseHeaders("Authorization=Bearer token, X-Scope-OrgID=tenant-1, invalid")

	if headers["Authorization"] != "Bearer token" {
		t.Errorf("Authorization = %q", headers["Authorization"])
	}
	if headers["X-Scope-OrgID"] != "tenant-1" {
		t.Errorf("X-Scope-OrgID = %q", headers["X-Scope-OrgID"])
	}
	if len(headers) != 2 {
		t.Errorf("headers length = %d, want 2", len(headers))
	}
}
