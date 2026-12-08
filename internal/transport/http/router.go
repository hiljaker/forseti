package httpserver

import (
	"io"
	"log/slog"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/hiljaker/forseti/internal/platform/health"
	"github.com/hiljaker/forseti/internal/platform/observability"
)

type RouterConfig struct {
	Logger   *slog.Logger
	Metrics  *observability.Metrics
	Checkers []health.Checker
}

// NewRouter menyiapkan router HTTP. Handler bisnis akan ditambahkan bertahap
// setelah module identity/config/ingestion tersedia.
func NewRouter(cfg RouterConfig) *gin.Engine {
	logger := cfg.Logger
	if logger == nil {
		logger = defaultLogger()
	}

	metrics := cfg.Metrics
	if metrics == nil {
		metrics = observability.NewMetrics()
	}

	gin.DefaultWriter = io.Discard

	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(
		requestIDMiddleware(),
		otelgin.Middleware(observability.ServiceAPI),
		accessLogMiddleware(logger, metrics),
		recoveryMiddleware(logger),
	)

	router.NoRoute(handleNoRoute)
	router.NoMethod(handleNoMethod)

	router.GET("/healthz", handleHealth)
	router.GET("/readyz", handleReady(cfg.Checkers, logger))
	router.GET("/metrics", gin.WrapH(metrics.Handler()))

	return router
}
