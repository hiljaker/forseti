package httpserver

import (
	"io"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hiljaker/forsetti/internal/platform/observability"
)

func defaultLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{}))
}

func accessLogMiddleware(logger *slog.Logger, metrics *observability.Metrics) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		if route == "/metrics" {
			return
		}

		duration := time.Since(start)
		status := c.Writer.Status()
		logger.Info("http request",
			"request_id", RequestID(c),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"route", route,
			"status", status,
			"duration_ms", float64(duration.Microseconds())/1000.0,
		)
		metrics.ObserveHTTPRequest(c.Request.Method, route, status, duration)
	}
}
