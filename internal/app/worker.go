package app

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel"
)

// RunWorker menjalankan loop worker. Untuk scaffold, worker hanya menunggu
// cancellation; consumer queue ditambahkan pada task ingestion/async berikutnya.
func RunWorker(ctx context.Context, logger *slog.Logger) error {
	tracer := otel.Tracer("forseti/worker")

	_, startSpan := tracer.Start(ctx, "worker.start")
	startSpan.End()
	logger.Info("worker started")

	<-ctx.Done()

	_, stopSpan := tracer.Start(context.Background(), "worker.stop")
	stopSpan.End()
	logger.Info("worker stopped")
	return nil
}
