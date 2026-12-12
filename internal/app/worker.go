package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/platform/queue"
	"github.com/hiljaker/forseti/internal/repository"
)

type WorkerOutbox interface {
	ProcessPendingOutbox(ctx context.Context, limit int, publish func(domain.OutboxEvent) error) (int, error)
}

type WorkerProcessor interface {
	ProcessImport(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) error
}

type WorkerConsumer interface {
	Consume(ctx context.Context, handler func([]byte) error) error
}

type WorkerDependencies struct {
	Logger       *slog.Logger
	Outbox       WorkerOutbox
	Publisher    queue.Publisher
	Consumer     WorkerConsumer
	Processor    WorkerProcessor
	PollInterval time.Duration
}

// RunWorker menjalankan outbox publisher dan consumer import.
func RunWorker(ctx context.Context, deps WorkerDependencies) error {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if deps.Consumer == nil || deps.Processor == nil {
		return errors.New("worker: consumer and processor are required")
	}
	if deps.Outbox != nil && deps.Publisher != nil {
		go runOutboxPublisher(ctx, logger, deps)
	}
	return deps.Consumer.Consume(ctx, func(body []byte) error {
		return handleImportMessage(ctx, logger, deps.Processor, body)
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
				logger.Error("outbox publish failed", "error", err)
				continue
			}
			if published > 0 {
				logger.Info("outbox published", "count", published)
			}
		}
	}
}

func handleImportMessage(ctx context.Context, logger *slog.Logger, processor WorkerProcessor, body []byte) error {
	if logger == nil {
		logger = slog.Default()
	}
	var payload struct {
		ImportID       uuid.UUID `json:"import_id"`
		OrganizationID uuid.UUID `json:"organization_id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		logger.Error("invalid import message", "error", err)
		return nil
	}
	tenant, err := repository.NewTenant(payload.OrganizationID)
	if err != nil {
		logger.Error("invalid import tenant", "error", err)
		return nil
	}
	if err := processor.ProcessImport(ctx, tenant, payload.ImportID); err != nil {
		logger.Error("process import failed", "import_id", payload.ImportID, "error", err)
		return err
	}
	return nil
}
