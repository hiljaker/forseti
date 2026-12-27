package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/observability"
	"github.com/hiljaker/forsetti/internal/platform/queue"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/reserve"
)

type WorkerOutbox interface {
	ProcessPendingOutbox(ctx context.Context, limit int, publish func(domain.OutboxEvent) error) (int, error)
	CountPendingOutbox(ctx context.Context) (int, error)
}

type WorkerProcessor interface {
	ProcessImport(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) error
}

type WorkerEventProcessor interface {
	ProcessAcceptedEvent(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID) error
}

type WorkerEventProcessorFunc func(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID) error

func (f WorkerEventProcessorFunc) ProcessAcceptedEvent(ctx context.Context, tenant repository.Tenant, eventID uuid.UUID) error {
	return f(ctx, tenant, eventID)
}

type WorkerProviderSyncProcessor interface {
	Process(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) error
}

type WorkerMatchingRunProcessor interface {
	ProcessRun(ctx context.Context, tenant repository.Tenant, runID uuid.UUID) error
}

type WorkerReserveReleaser interface {
	ReleaseDue(ctx context.Context, asOf time.Time, limit int) (reserve.ReleaseSummary, error)
}

type WorkerConsumer interface {
	Consume(ctx context.Context, handler func(routingKey string, body []byte) error) error
}

type WorkerDependencies struct {
	Logger                 *slog.Logger
	Outbox                 WorkerOutbox
	Publisher              queue.Publisher
	Consumer               WorkerConsumer
	Processor              WorkerProcessor
	EventProcessor         WorkerEventProcessor
	ProviderSync           WorkerProviderSyncProcessor
	MatchingRun            WorkerMatchingRunProcessor
	ReserveReleaser        WorkerReserveReleaser
	ReserveReleaseInterval time.Duration
	Metrics                *observability.WorkerMetrics
	MetricsAddr            string
	PollInterval           time.Duration
}

// RunWorker menjalankan outbox publisher dan consumer import.
func RunWorker(ctx context.Context, deps WorkerDependencies) error {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if deps.Consumer == nil || deps.Processor == nil || deps.EventProcessor == nil || deps.ProviderSync == nil || deps.MatchingRun == nil {
		return errors.New("worker: consumer, import processor, event processor, provider sync processor, and matching run processor are required")
	}
	if deps.Metrics != nil {
		deps.Metrics.SetUp(true)
		defer deps.Metrics.SetUp(false)
	}
	startMetricsServer(ctx, logger, deps.Metrics, deps.MetricsAddr)
	if deps.Outbox != nil && deps.Publisher != nil {
		go runOutboxPublisher(ctx, logger, deps)
	}
	if deps.ReserveReleaser != nil {
		go runReserveReleaser(ctx, logger, deps)
	}
	return deps.Consumer.Consume(ctx, func(routingKey string, body []byte) error {
		switch routingKey {
		case queue.RouteImportReceived:
			return handleImportMessage(ctx, logger, deps.Metrics, deps.Processor, body)
		case queue.RouteWebhookReceived:
			return handleWebhookMessage(ctx, logger, deps.Metrics, deps.EventProcessor, body)
		case queue.RouteProviderSyncRequested:
			return handleProviderSyncMessage(ctx, logger, deps.Metrics, deps.ProviderSync, body)
		case queue.RouteMatchingRunRequested:
			return handleMatchingRunMessage(ctx, logger, deps.Metrics, deps.MatchingRun, body)
		default:
			logger.Error("unknown worker routing key", "routing_key", routingKey)
			return nil
		}
	})
}

func runOutboxPublisher(ctx context.Context, logger *slog.Logger, deps WorkerDependencies) {
	interval := deps.PollInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			published, err := deps.Outbox.ProcessPendingOutbox(ctx, 10, func(event domain.OutboxEvent) error {
				return deps.Publisher.Publish(ctx, event.EventType, event.Payload)
			})
			if err != nil {
				deps.Metrics.IncOutboxError()
				logger.Error("outbox publish failed", "error", err)
				continue
			}
			deps.Metrics.AddOutboxPublished(published)
			if pending, err := deps.Outbox.CountPendingOutbox(ctx); err == nil {
				deps.Metrics.SetOutboxPending(pending)
			}
			if published > 0 {
				logger.Info("outbox published", "count", published)
			}
		}
	}
}

func runReserveReleaser(ctx context.Context, logger *slog.Logger, deps WorkerDependencies) {
	interval := deps.ReserveReleaseInterval
	if interval <= 0 {
		interval = time.Hour
	}
	run := func() {
		summary, err := deps.ReserveReleaser.ReleaseDue(ctx, time.Now().UTC(), 100)
		if err != nil {
			logger.Error("reserve release failed", "error", err, "eligible", summary.Eligible, "released", summary.Released, "failed", summary.Failed)
			return
		}
		if summary.Released > 0 || summary.Failed > 0 {
			logger.Info("reserve release completed", "eligible", summary.Eligible, "released", summary.Released, "skipped", summary.Skipped, "failed", summary.Failed)
		}
	}
	run()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

func handleImportMessage(ctx context.Context, logger *slog.Logger, metrics *observability.WorkerMetrics, processor WorkerProcessor, body []byte) error {
	started := time.Now()
	if logger == nil {
		logger = slog.Default()
	}
	var payload struct {
		ImportID       uuid.UUID `json:"import_id"`
		OrganizationID uuid.UUID `json:"organization_id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		metrics.IncQueueError()
		logger.Error("invalid import message", "error", err)
		return nil
	}
	tenant, err := repository.NewTenant(payload.OrganizationID)
	if err != nil {
		metrics.IncQueueError()
		logger.Error("invalid import tenant", "error", err)
		return nil
	}
	if err := processor.ProcessImport(ctx, tenant, payload.ImportID); err != nil {
		metrics.ObserveImport("error", time.Since(started))
		metrics.IncQueueError()
		logger.Error("process import failed", "import_id", payload.ImportID, "error", err)
		return err
	}
	metrics.ObserveImport("success", time.Since(started))
	return nil
}

func handleWebhookMessage(ctx context.Context, logger *slog.Logger, metrics *observability.WorkerMetrics, processor WorkerEventProcessor, body []byte) error {
	if logger == nil {
		logger = slog.Default()
	}
	var payload struct {
		EventID        uuid.UUID `json:"event_id"`
		OrganizationID uuid.UUID `json:"organization_id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		metrics.IncQueueError()
		logger.Error("invalid webhook message", "error", err)
		return nil
	}
	tenant, err := repository.NewTenant(payload.OrganizationID)
	if err != nil {
		metrics.IncQueueError()
		logger.Error("invalid webhook tenant", "error", err)
		return nil
	}
	if err := processor.ProcessAcceptedEvent(ctx, tenant, payload.EventID); err != nil {
		metrics.IncQueueError()
		logger.Error("process webhook event failed", "event_id", payload.EventID, "error", err)
		return err
	}
	return nil
}

func handleProviderSyncMessage(ctx context.Context, logger *slog.Logger, metrics *observability.WorkerMetrics, processor WorkerProviderSyncProcessor, body []byte) error {
	if logger == nil {
		logger = slog.Default()
	}
	var payload struct {
		OrganizationID    uuid.UUID `json:"organization_id"`
		ProviderAccountID uuid.UUID `json:"provider_account_id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		metrics.IncQueueError()
		logger.Error("invalid provider sync message", "error", err)
		return nil
	}
	tenant, err := repository.NewTenant(payload.OrganizationID)
	if err != nil {
		metrics.IncQueueError()
		logger.Error("invalid provider sync tenant", "error", err)
		return nil
	}
	if err := processor.Process(ctx, tenant, payload.ProviderAccountID); err != nil {
		metrics.IncQueueError()
		logger.Error("process provider sync failed", "provider_account_id", payload.ProviderAccountID, "error", err)
		return err
	}
	return nil
}

func handleMatchingRunMessage(ctx context.Context, logger *slog.Logger, metrics *observability.WorkerMetrics, processor WorkerMatchingRunProcessor, body []byte) error {
	if logger == nil {
		logger = slog.Default()
	}
	var payload struct {
		RunID          uuid.UUID `json:"run_id"`
		OrganizationID uuid.UUID `json:"organization_id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		metrics.IncQueueError()
		logger.Error("invalid matching run message", "error", err)
		return nil
	}
	tenant, err := repository.NewTenant(payload.OrganizationID)
	if err != nil {
		metrics.IncQueueError()
		logger.Error("invalid matching run tenant", "error", err)
		return nil
	}
	if err := processor.ProcessRun(ctx, tenant, payload.RunID); err != nil {
		metrics.IncQueueError()
		logger.Error("process matching run failed", "run_id", payload.RunID, "error", err)
		return err
	}
	return nil
}

func startMetricsServer(ctx context.Context, logger *slog.Logger, metrics *observability.WorkerMetrics, addr string) {
	if metrics == nil || addr == "" {
		return
	}
	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	server := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("worker metrics server failed", "error", err)
		}
	}()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
	}()
}
