package observability

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWorkerMetricsHandler(t *testing.T) {
	metrics := NewWorkerMetrics()
	metrics.SetUp(true)
	metrics.SetOutboxPending(3)
	metrics.AddOutboxPublished(2)
	metrics.IncOutboxError()
	metrics.ObserveImport("success", 250*time.Millisecond)
	metrics.IncQueueError()

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	body := response.Body.String()
	for _, want := range []string{
		"forsetti_worker_up 1",
		"forsetti_outbox_pending_events 3",
		"forsetti_outbox_published_total 2",
		"forsetti_outbox_errors_total 1",
		`forsetti_ingestion_import_processed_total{result="success"} 1`,
		"forsetti_ingestion_import_duration_seconds_count 1",
		"forsetti_worker_queue_errors_total 1",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics body missing %q", want)
		}
	}

	metrics.SetUp(false)
}
