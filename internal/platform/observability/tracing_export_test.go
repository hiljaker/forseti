package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
)

func TestSetupTracingExportsSpan(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	shutdown, err := SetupTracing(context.Background(), server.URL, "", "test-service", "test")
	if err != nil {
		t.Fatalf("SetupTracing() error = %v", err)
	}
	previous := otel.GetTracerProvider()
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
	})

	_, span := otel.Tracer("test").Start(context.Background(), "test-span")
	span.End()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		t.Fatalf("shutdown() error = %v", err)
	}

	if len(paths) == 0 {
		t.Fatal("no OTLP request received")
	}
	if paths[0] != "/v1/traces" {
		t.Errorf("path = %q, want /v1/traces", paths[0])
	}
}
