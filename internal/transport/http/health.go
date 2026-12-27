package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/hiljaker/forsetti/internal/platform/health"
)

const (
	readinessTimeout = 2 * time.Second
	readinessTTL     = 5 * time.Second
)

type readinessResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

type readinessCache struct {
	mu        sync.Mutex
	ttl       time.Duration
	checkedAt time.Time
	report    health.Report
}

func newReadinessCache(ttl time.Duration) *readinessCache {
	if ttl <= 0 {
		ttl = readinessTTL
	}
	return &readinessCache{ttl: ttl}
}

func (c *readinessCache) check(ctx context.Context, checkers []health.Checker) health.Report {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	if !c.checkedAt.IsZero() && now.Sub(c.checkedAt) < c.ttl {
		return c.report
	}

	c.report = health.CheckAll(ctx, checkers)
	c.checkedAt = now
	return c.report
}

func handleHealth(c *gin.Context) {
	c.JSON(stdhttp.StatusOK, gin.H{"status": "ok"})
}

func handleReady(checkers []health.Checker, logger *slog.Logger, cache *readinessCache) gin.HandlerFunc {
	if cache == nil {
		cache = newReadinessCache(readinessTTL)
	}
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
		defer cancel()

		report := cache.check(ctx, checkers)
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
