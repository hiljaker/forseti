package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hiljaker/forsetti/internal/app"
	"github.com/hiljaker/forsetti/internal/platform/config"
	"github.com/hiljaker/forsetti/internal/platform/database"
	"github.com/hiljaker/forsetti/internal/platform/observability"
	"github.com/hiljaker/forsetti/internal/platform/storage"
)

const tracingShutdownTimeout = 5 * time.Second

func main() {
	bootstrap := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(); err != nil {
		bootstrap.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	logger := observability.NewLogger(os.Stdout, cfg.LogLevel.SlogLevel(), observability.ServiceWorker, string(cfg.AppEnv))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := observability.SetupTracing(
		ctx,
		cfg.OTELExporterEndpoint,
		cfg.OTELExporterHeaders,
		observability.ServiceWorker,
		string(cfg.AppEnv),
	)
	if err != nil {
		logger.Warn("tracing disabled", "error", err)
		shutdownTracing = func(context.Context) error { return nil }
	}
	defer shutdownTraces(logger, shutdownTracing)

	pool, err := database.Open(ctx, cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer pool.Close()

	objectStore, err := storage.NewS3(
		cfg.S3Endpoint,
		cfg.S3Bucket,
		cfg.S3Region,
		cfg.S3AccessKey,
		cfg.S3SecretKey,
	)
	if err != nil {
		return fmt.Errorf("storage client: %w", err)
	}

	if err := app.RunWorkerRuntime(ctx, cfg, pool, objectStore, logger); err != nil {
		return fmt.Errorf("worker: %w", err)
	}
	return nil
}

func shutdownTraces(logger *slog.Logger, shutdown func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), tracingShutdownTimeout)
	defer cancel()

	if err := shutdown(ctx); err != nil {
		logger.Error("tracing shutdown failed", "error", err)
	}
}
