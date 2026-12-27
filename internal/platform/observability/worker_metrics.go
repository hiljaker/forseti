package observability

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// WorkerMetrics berisi sinyal operasional worker ingestion.
type WorkerMetrics struct {
	registry        *prometheus.Registry
	up              prometheus.Gauge
	outboxPending   prometheus.Gauge
	outboxPublished prometheus.Counter
	outboxErrors    prometheus.Counter
	importProcessed *prometheus.CounterVec
	importDuration  prometheus.Histogram
	queueErrors     prometheus.Counter
}

func NewWorkerMetrics() *WorkerMetrics {
	metrics := &WorkerMetrics{
		registry: prometheus.NewRegistry(),
		up: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "forsetti",
			Subsystem: "worker",
			Name:      "up",
			Help:      "Whether the worker process is running.",
		}),
		outboxPending: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "forsetti",
			Subsystem: "outbox",
			Name:      "pending_events",
			Help:      "Number of pending outbox events.",
		}),
		outboxPublished: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "forsetti",
			Subsystem: "outbox",
			Name:      "published_total",
			Help:      "Total outbox events published.",
		}),
		outboxErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "forsetti",
			Subsystem: "outbox",
			Name:      "errors_total",
			Help:      "Total outbox publish loop errors.",
		}),
		importProcessed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "forsetti",
			Subsystem: "ingestion",
			Name:      "import_processed_total",
			Help:      "Total import jobs processed by result.",
		}, []string{"result"}),
		importDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: "forsetti",
			Subsystem: "ingestion",
			Name:      "import_duration_seconds",
			Help:      "Import processing duration in seconds.",
			Buckets:   []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
		}),
		queueErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "forsetti",
			Subsystem: "worker",
			Name:      "queue_errors_total",
			Help:      "Total queue message handling errors.",
		}),
	}
	metrics.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		metrics.up,
		metrics.outboxPending,
		metrics.outboxPublished,
		metrics.outboxErrors,
		metrics.importProcessed,
		metrics.importDuration,
		metrics.queueErrors,
	)
	return metrics
}

func (m *WorkerMetrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *WorkerMetrics) SetUp(up bool) {
	if m == nil {
		return
	}
	if up {
		m.up.Set(1)
		return
	}
	m.up.Set(0)
}

func (m *WorkerMetrics) SetOutboxPending(count int) {
	if m == nil {
		return
	}
	m.outboxPending.Set(float64(count))
}

func (m *WorkerMetrics) AddOutboxPublished(count int) {
	if m == nil || count <= 0 {
		return
	}
	m.outboxPublished.Add(float64(count))
}

func (m *WorkerMetrics) IncOutboxError() {
	if m == nil {
		return
	}
	m.outboxErrors.Inc()
}

func (m *WorkerMetrics) ObserveImport(result string, duration time.Duration) {
	if m == nil {
		return
	}
	m.importProcessed.WithLabelValues(result).Inc()
	m.importDuration.Observe(duration.Seconds())
}

func (m *WorkerMetrics) IncQueueError() {
	if m == nil {
		return
	}
	m.queueErrors.Inc()
}
