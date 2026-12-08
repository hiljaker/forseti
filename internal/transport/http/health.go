package httpserver

import (
	"context"
	"log"
	stdhttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
)

const readinessTimeout = 2 * time.Second

type DBPinger interface {
	Ping(ctx context.Context) error
}

type readinessResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks"`
}

func handleHealth(c *gin.Context) {
	c.JSON(stdhttp.StatusOK, gin.H{"status": "ok"})
}

func handleReady(db DBPinger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if db == nil {
			c.JSON(stdhttp.StatusServiceUnavailable, readinessResponse{
				Status: "unavailable",
				Checks: map[string]string{"database": "not configured"},
			})
			return
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			log.Printf("readyz: database ping failed: %v request_id=%s", err, RequestID(c))
			c.JSON(stdhttp.StatusServiceUnavailable, readinessResponse{
				Status: "unavailable",
				Checks: map[string]string{"database": "unavailable"},
			})
			return
		}

		c.JSON(stdhttp.StatusOK, readinessResponse{
			Status: "ok",
			Checks: map[string]string{"database": "ok"},
		})
	}
}
