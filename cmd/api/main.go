package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/hiljaker/forsetti/internal/accounts"
	"github.com/hiljaker/forsetti/internal/app"
	"github.com/hiljaker/forsetti/internal/approval"
	"github.com/hiljaker/forsetti/internal/audit"
	"github.com/hiljaker/forsetti/internal/auth"
	"github.com/hiljaker/forsetti/internal/bank"
	"github.com/hiljaker/forsetti/internal/configuration"
	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/exception"
	"github.com/hiljaker/forsetti/internal/ingestion"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/organization"
	"github.com/hiljaker/forsetti/internal/payment"
	"github.com/hiljaker/forsetti/internal/payout"
	"github.com/hiljaker/forsetti/internal/period"
	"github.com/hiljaker/forsetti/internal/platform/config"
	"github.com/hiljaker/forsetti/internal/platform/database"
	"github.com/hiljaker/forsetti/internal/platform/health"
	"github.com/hiljaker/forsetti/internal/platform/observability"
	"github.com/hiljaker/forsetti/internal/platform/storage"
	"github.com/hiljaker/forsetti/internal/registration"
	"github.com/hiljaker/forsetti/internal/reporting"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/reserve"
	"github.com/hiljaker/forsetti/internal/seed"
)

const tracingShutdownTimeout = 5 * time.Second

func main() {
	bootstrap := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(); err != nil {
		bootstrap.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	logger := observability.NewLogger(os.Stdout, cfg.LogLevel.SlogLevel(), observability.ServiceAPI, string(cfg.AppEnv))
	slog.SetDefault(logger)

	if cfg.AppEnv == config.AppEnvProduction {
		gin.SetMode(gin.ReleaseMode)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := observability.SetupTracing(
		ctx,
		cfg.OTELExporterEndpoint,
		cfg.OTELExporterHeaders,
		observability.ServiceAPI,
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

	storageChecker, err := health.NewS3(
		cfg.S3Endpoint,
		cfg.S3Bucket,
		cfg.S3Region,
		cfg.S3AccessKey,
		cfg.S3SecretKey,
	)
	if err != nil {
		return fmt.Errorf("storage checker: %w", err)
	}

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

	checkers := []health.Checker{
		health.NewDB(pool),
		health.NewAMQP(cfg.RabbitMQURL),
		storageChecker,
	}

	repo := repository.New(pool)
	paymentService := payment.NewService(repo)
	runService := matching.NewRunService(repo)
	manualMatchService := matching.NewManualService(repo, cfg.ManualMatchApprovalThresholdMinor)
	candidateService := matching.NewCandidateService(repo, manualMatchService)
	authService := auth.NewService(repo, cfg.SessionTTL)
	ingestionService := ingestion.NewService(repo, objectStore, cfg.ImportMaxBytes)
	eventService := ingestion.NewEventService(repo, paymentService)
	webhookService := ingestion.NewWebhookService(repo, eventService, cfg.WebhookSecrets, cfg.WebhookMaxBytes)
	providerSyncService := ingestion.NewProviderSyncService(repo)
	reserveService := reserve.NewService(repo)
	payoutService := payout.NewService(repo)
	bankService := bank.NewService(repo)
	exceptionService := exception.NewService(repo, exception.Config{
		VarianceToleranceMinor:            cfg.ExceptionVarianceToleranceMinor,
		ManualMatchApprovalThresholdMinor: cfg.ManualMatchApprovalThresholdMinor,
	})
	periodService := period.NewService(repo, period.Config{
		MaterialityAmountMinor: cfg.LateDataMaterialAmountMinor,
		MaterialityPercentBps:  cfg.LateDataMaterialPercentBps,
		MaterialityRecordCount: cfg.LateDataMaterialRecordCount,
	})
	approvalService := approval.NewService(repo)
	reportingService := reporting.NewService(repo)
	registrationService := registration.NewService(repo, func(ctx context.Context, organization domain.Organization, requestID string) error {
		_, err := seed.RunDemoForOrganization(ctx, repo, organization, requestID)
		return err
	})

	addr := cfg.HTTPAddr()
	server := app.NewAPI(addr, app.APIDependencies{
		Logger:                logger,
		Metrics:               observability.NewMetrics(),
		Checkers:              checkers,
		Auth:                  authService,
		APIKeys:               authService,
		Audit:                 audit.NewService(repo),
		Configuration:         configuration.NewService(repo),
		Imports:               ingestionService,
		ImportMaxBytes:        cfg.ImportMaxBytes,
		Webhook:               webhookService,
		ProviderSync:          providerSyncService,
		ExpectedPayments:      ingestionService,
		Accounts:              accounts.NewService(repo),
		Organizations:         organization.NewService(repo),
		Runs:                  runService,
		ManualMatch:           manualMatchService,
		Approvals:             approvalService,
		Candidates:            candidateService,
		Exception:             exceptionService,
		Period:                periodService,
		Report:                reportingService,
		Reserve:               reserveService,
		Payout:                payoutService,
		Bank:                  bankService,
		Registration:          registrationService,
		RegistrationEnabled:   cfg.RegistrationEnabled,
		SessionCookieSecure:   cfg.AppEnv == config.AppEnvProduction,
		AllowedOrigins:        cfg.AllowedOrigins,
		TrustedProxies:        cfg.TrustedProxies,
		APIRateLimitPerMinute: cfg.APIRateLimitPerMinute,
	})

	workerCtx, cancelWorker := context.WithCancel(ctx)
	defer cancelWorker()

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", addr)
		serverErr <- server.ListenAndServe()
	}()

	var workerErr <-chan error
	if cfg.RunWorker {
		embeddedErrors := make(chan error, 1)
		workerErr = embeddedErrors
		go func() {
			logger.Info("embedded worker starting")
			runErr := app.RunWorkerRuntime(workerCtx, cfg, pool, objectStore, logger)
			switch {
			case runErr != nil:
				embeddedErrors <- fmt.Errorf("worker: %w", runErr)
			case workerCtx.Err() == nil:
				embeddedErrors <- errors.New("worker: stopped unexpectedly")
			}
		}()
	}

	var runErr error
	select {
	case <-ctx.Done():
		logger.Info("api shutting down")
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			runErr = fmt.Errorf("api server: %w", err)
		}
	case err := <-workerErr:
		runErr = err
	}
	cancelWorker()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("api shutdown failed", "error", err)
	}

	return runErr
}

func shutdownTraces(logger *slog.Logger, shutdown func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.Background(), tracingShutdownTimeout)
	defer cancel()

	if err := shutdown(ctx); err != nil {
		logger.Error("tracing shutdown failed", "error", err)
	}
}
