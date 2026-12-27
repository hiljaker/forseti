package observability

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestNewLoggerJSON(t *testing.T) {
	var output bytes.Buffer
	logger := NewLogger(&output, slog.LevelInfo, ServiceAPI, "test")
	logger.Info("http request", "request_id", "req_123")

	var record map[string]any
	if err := json.Unmarshal(output.Bytes(), &record); err != nil {
		t.Fatalf("decode log: %v", err)
	}

	for key, want := range map[string]string{
		"msg":        "http request",
		"service":    ServiceAPI,
		"env":        "test",
		"request_id": "req_123",
	} {
		if got, _ := record[key].(string); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestMetricsObserveHTTPRequest(t *testing.T) {
	metrics := NewMetrics()
	metrics.ObserveHTTPRequest("GET", "/healthz", 200, 10*time.Millisecond)

	if got := testutil.ToFloat64(metrics.httpRequests.WithLabelValues("GET", "/healthz", "200")); got != 1 {
		t.Errorf("request counter = %v, want 1", got)
	}
	if got := testutil.CollectAndCount(metrics.httpDuration); got != 1 {
		t.Errorf("duration metric count = %d, want 1", got)
	}

	req := newMetricsRequest(t, metrics)
	if !strings.Contains(req, "forsetti_http_requests_total") {
		t.Error("metrics output does not contain forsetti_http_requests_total")
	}
}

func TestMetricsObserveReconciliationRun(t *testing.T) {
	metrics := NewMetrics()
	metrics.ObserveReconciliationRun("completed", 2*time.Second)

	if got := testutil.ToFloat64(metrics.runs.WithLabelValues("completed")); got != 1 {
		t.Errorf("run counter = %v, want 1", got)
	}
	if got := testutil.CollectAndCount(metrics.runDuration); got != 1 {
		t.Errorf("run duration metric count = %d, want 1", got)
	}
}

func newMetricsRequest(t *testing.T, metrics *Metrics) string {
	t.Helper()

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metrics.Handler().ServeHTTP(recorder, request)
	return recorder.Body.String()
}
