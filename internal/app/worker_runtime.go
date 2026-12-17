package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hiljaker/forseti/internal/ingestion"
	"github.com/hiljaker/forseti/internal/matching"
	"github.com/hiljaker/forseti/internal/payment"
	"github.com/hiljaker/forseti/internal/platform/config"
	"github.com/hiljaker/forseti/internal/platform/observability"
	"github.com/hiljaker/forseti/internal/platform/queue"
	"github.com/hiljaker/forseti/internal/repository"
	"github.com/hiljaker/forseti/internal/reserve"
	"github.com/hiljaker/forseti/internal/settlement"
)

// RunWorkerRuntime menyiapkan dependency worker dari config dan pool yang
// diberikan. Dipakai oleh cmd/worker (proses terpisah) dan cmd/api saat
// RUN_WORKER=true (combined free profile).
func RunWorkerRuntime(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, objectStore ingestion.ObjectStore, logger *slog.Logger) error {
	rabbit, err := queue.NewRabbit(cfg.RabbitMQURL)
	if err != nil {
		return fmt.Errorf("queue: %w", err)
	}
	defer func() {
		_ = rabbit.Close()
	}()

	repo := repository.New(pool)
	paymentService := payment.NewService(repo)
	processor := ingestion.NewProcessor(repo, objectStore, 1000000)
	eventService := ingestion.NewEventService(repo, paymentService)
	eventService.SetSettlementFeeApplier(settlement.NewService(repo))
	providerSyncProcessor := ingestion.NewProviderSyncProcessor(repo, eventService)
	matchingRunService := matching.NewRunService(repo)
	workerMetrics := observability.NewWorkerMetrics()
	reserveService := reserve.NewService(repo)

	return RunWorker(ctx, WorkerDependencies{
		Logger:          logger,
		Outbox:          repo,
		Publisher:       rabbit,
		Consumer:        rabbit,
		Processor:       processor,
		EventProcessor:  WorkerEventProcessorFunc(eventService.ProcessAcceptedEventID),
		ProviderSync:    providerSyncProcessor,
		MatchingRun:     matchingRunService,
		ReserveReleaser: reserveService,
		Metrics:         workerMetrics,
		MetricsAddr:     cfg.WorkerMetricsAddr,
	})
}
