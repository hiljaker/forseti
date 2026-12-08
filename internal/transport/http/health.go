package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hiljaker/forseti/internal/platform/health"
)

const readinessTimeout = 2 * time.Second

type readinessResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

func handleHealth(c *gin.Context) {
	c.JSON(stdhttp.StatusOK, gin.H{"status": "ok"})
}

func handleReady(checkers []health.Checker, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
		defer cancel()

		report := health.CheckAll(ctx, checkers)
		if !report.OK {
			for name, err := range report.Errors {
				if err == nil || errors.Is(err, health.ErrNotConfigured) {
					continue
				}
				logger.Warn("readiness check failed", "check", name, "error", err, "request_id", RequestID(c))
			}

			c.JSON(stdhttp.StatusServiceUnavailable, readinessResponse{
				Status: "unavailable",
				Checks: report.Checks,
			})
			return
		}

		c.JSON(stdhttp.StatusOK, readinessResponse{
			Status: "ok",
			Checks: report.Checks,
		})
	}
}
