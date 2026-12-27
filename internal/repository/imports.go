package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type CreateImportParams struct {
	Tenant             Tenant
	RawSourceID        uuid.UUID
	SourceType         domain.ImportSourceType
	ProviderAccountID  *uuid.UUID
	BankAccountID      *uuid.UUID
	Filename           string
	Checksum           string
	StorageURI         string
	ContentType        string
	SizeBytes          int64
	SupersedesImportID *uuid.UUID
	Audit              AuditInfo
}

func (r *Repository) CreateImport(ctx context.Context, params CreateImportParams) (domain.ImportBatch, error) {
	importID, err := newID()
	if err != nil {
		return domain.ImportBatch{}, err
	}
	outboxID, err := newID()
	if err != nil {
		return domain.ImportBatch{}, err
	}
	receivedAt := time.Now().UTC()

	var batch domain.ImportBatch
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		if _, err := queries.CreateRawSource(ctx, sqlcgen.CreateRawSourceParams{
			ID:             params.RawSourceID,
			OrganizationID: params.Tenant.OrganizationID(),
			SourceType:     string(domain.RawSourceTypeFile),
			SourceID:       params.Filename,
			StorageUri:     params.StorageURI,
			Checksum:       params.Checksum,
			SizeBytes:      params.SizeBytes,
			ContentType:    params.ContentType,
			ReceivedAt:     nullableTimestamptz(&receivedAt),
		}); err != nil {
			return mapError(err)
		}

		row, err := queries.CreateImportBatch(ctx, sqlcgen.CreateImportBatchParams{
			ID:                 importID,
			OrganizationID:     params.Tenant.OrganizationID(),
			SourceType:         string(params.SourceType),
			ProviderAccountID:  nullableUUID(params.ProviderAccountID),
			BankAccountID:      nullableUUID(params.BankAccountID),
			Filename:           params.Filename,
			Checksum:           params.Checksum,
			Status:             string(domain.ImportStatusReceived),
			TotalRows:          0,
			ValidRows:          0,
			InvalidRows:        0,
			SupersedesImportID: nullableUUID(params.SupersedesImportID),
			RawSourceID:        params.RawSourceID,
			ReceivedAt:         nullableTimestamptz(&receivedAt),
		})
		if err != nil {
			return mapError(err)
		}
		batch = importBatchFromRow(row)

		payload, err := json.Marshal(map[string]string{
			"import_id":       batch.ID.String(),
			"organization_id": params.Tenant.OrganizationID().String(),
		})
		if err != nil {
			return fmt.Errorf("marshal import outbox payload: %w", err)
		}
		if _, err := queries.CreateOutboxEvent(ctx, sqlcgen.CreateOutboxEventParams{
			ID:            outboxID,
			AggregateType: "import_batch",
			AggregateID:   batch.ID,
			EventType:     "import.received",
			Payload:       payload,
			Status:        string(domain.OutboxStatusPending),
		}); err != nil {
			return mapError(err)
		}

		after, err := json.Marshal(importAuditPayload(batch))
		if err != nil {
			return fmt.Errorf("marshal import audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionImportCreate,
			EntityType: auditEntityImportBatch,
			EntityID:   batch.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.ImportBatch{}, err
	}
	return batch, nil
}

// WithImportLock runs fn while holding a PostgreSQL advisory lock scoped to a
// single import. It returns false when another worker already owns the lock.
// Holding the lock on a dedicated pool connection prevents two consumers from
// parsing and writing the same import concurrently. The lock is released when
// the connection is returned to the pool, including after a worker crash.
func (r *Repository) WithImportLock(ctx context.Context, importID uuid.UUID, fn func() error) (bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return false, fmt.Errorf("acquire import lock connection: %w", err)
	}
	defer conn.Release()

	var acquired bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1, 0))", importID.String()).Scan(&acquired); err != nil {
		return false, mapError(err)
	}
	if !acquired {
		return false, nil
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock(hashtextextended($1, 0))", importID.String())
	}()

	if err := fn(); err != nil {
		return true, err
	}
	return true, nil
}

func (r *Repository) GetImport(ctx context.Context, tenant Tenant, importID uuid.UUID) (domain.ImportBatch, error) {
	row, err := r.queries.GetImportBatch(ctx, sqlcgen.GetImportBatchParams{
		ID:             importID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ImportBatch{}, mapError(err)
	}
	return importBatchFromRow(row), nil
}

func (r *Repository) GetImportByChecksum(ctx context.Context, tenant Tenant, sourceType domain.ImportSourceType, checksum string) (domain.ImportBatch, error) {
	row, err := r.queries.GetImportBatchByChecksum(ctx, sqlcgen.GetImportBatchByChecksumParams{
		OrganizationID: tenant.OrganizationID(),
		SourceType:     string(sourceType),
		Checksum:       checksum,
	})
	if err != nil {
		return domain.ImportBatch{}, mapError(err)
	}
	return importBatchFromRow(row), nil
}

func (r *Repository) ListImports(ctx context.Context, tenant Tenant, status, sourceType string) ([]domain.ImportBatch, error) {
	rows, err := r.queries.ListImportBatches(ctx, sqlcgen.ListImportBatchesParams{
		OrganizationID: tenant.OrganizationID(),
		Status:         nullableText(status),
		SourceType:     nullableText(sourceType),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.ImportBatch, 0, len(rows))
	for _, row := range rows {
		items = append(items, importBatchFromRow(row))
	}
	return items, nil
}

func (r *Repository) ListImportErrors(ctx context.Context, tenant Tenant, importID uuid.UUID) ([]domain.ImportRowError, error) {
	rows, err := r.queries.ListImportRowErrors(ctx, sqlcgen.ListImportRowErrorsParams{
		OrganizationID: tenant.OrganizationID(),
		ImportBatchID:  importID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.ImportRowError, 0, len(rows))
	for _, row := range rows {
		items = append(items, importRowErrorFromRow(row))
	}
	return items, nil
}

type UpdateImportStatusParams struct {
	Tenant      Tenant
	ID          uuid.UUID
	Status      domain.ImportStatus
	TotalRows   int
	ValidRows   int
	InvalidRows int
	CompletedAt *time.Time
}

func (r *Repository) UpdateImportStatus(ctx context.Context, params UpdateImportStatusParams) (domain.ImportBatch, error) {
	row, err := r.queries.UpdateImportBatchStatus(ctx, sqlcgen.UpdateImportBatchStatusParams{
		ID:             params.ID,
		OrganizationID: params.Tenant.OrganizationID(),
		Status:         string(params.Status),
		TotalRows:      params.TotalRows,
		ValidRows:      params.ValidRows,
		InvalidRows:    params.InvalidRows,
		CompletedAt:    nullableTimestamptz(params.CompletedAt),
	})
	if err != nil {
		return domain.ImportBatch{}, mapError(err)
	}
	return importBatchFromRow(row), nil
}

type CreateImportRowErrorParams struct {
	Tenant        Tenant
	ImportBatchID uuid.UUID
	RowNumber     int
	Field         string
	RawValue      string
	ErrorCode     string
	ErrorMessage  string
	RowHash       string
}

func (r *Repository) CreateImportRowError(ctx context.Context, params CreateImportRowErrorParams) error {
	id, err := newID()
	if err != nil {
		return err
	}
	return mapError(r.queries.CreateImportRowError(ctx, sqlcgen.CreateImportRowErrorParams{
		ID:             id,
		OrganizationID: params.Tenant.OrganizationID(),
		ImportBatchID:  params.ImportBatchID,
		RowNumber:      params.RowNumber,
		Field:          params.Field,
		RawValue:       params.RawValue,
		ErrorCode:      params.ErrorCode,
		ErrorMessage:   params.ErrorMessage,
		RowHash:        params.RowHash,
	}))
}

type CreateOutboxEventParams struct {
	Tenant        Tenant
	AggregateType string
	AggregateID   uuid.UUID
	EventType     string
	Payload       json.RawMessage
}

func (r *Repository) CreateOutboxEvent(ctx context.Context, params CreateOutboxEventParams) (domain.OutboxEvent, error) {
	id, err := newID()
	if err != nil {
		return domain.OutboxEvent{}, err
	}
	payload := params.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	row, err := r.queries.CreateOutboxEvent(ctx, sqlcgen.CreateOutboxEventParams{
		ID:            id,
		AggregateType: params.AggregateType,
		AggregateID:   params.AggregateID,
		EventType:     params.EventType,
		Payload:       payload,
		Status:        string(domain.OutboxStatusPending),
	})
	if err != nil {
		return domain.OutboxEvent{}, mapError(err)
	}
	return outboxEventFromRow(row), nil
}

func (r *Repository) GetRawSource(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.RawSource, error) {
	row, err := r.queries.GetRawSource(ctx, sqlcgen.GetRawSourceParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.RawSource{}, mapError(err)
	}
	return rawSourceFromRow(row), nil
}

func (r *Repository) ProcessPendingOutbox(ctx context.Context, limit int, publish func(domain.OutboxEvent) error) (int, error) {
	published := 0
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		rows, err := queries.ListPendingOutboxEvents(ctx, int32FromInt(limit))
		if err != nil {
			return mapError(err)
		}
		for _, row := range rows {
			event := outboxEventFromRow(row)
			if err := publish(event); err != nil {
				if retryErr := queries.IncrementOutboxRetry(ctx, event.ID); retryErr != nil {
					return mapError(retryErr)
				}
				continue
			}
			if err := queries.MarkOutboxPublished(ctx, event.ID); err != nil {
				return mapError(err)
			}
			published++
		}
		return nil
	})
	return published, err
}

func importBatchFromRow(row sqlcgen.ImportBatch) domain.ImportBatch {
	batch := domain.ImportBatch{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		SourceType:     domain.ImportSourceType(row.SourceType),
		Filename:       row.Filename,
		Checksum:       row.Checksum,
		Status:         domain.ImportStatus(row.Status),
		TotalRows:      int(row.TotalRows),
		ValidRows:      int(row.ValidRows),
		InvalidRows:    int(row.InvalidRows),
		RawSourceID:    row.RawSourceID,
		ReceivedAt:     row.ReceivedAt.Time.UTC(),
	}
	batch.ProviderAccountID = uuidPtr(row.ProviderAccountID)
	batch.BankAccountID = uuidPtr(row.BankAccountID)
	batch.SupersedesImportID = uuidPtr(row.SupersedesImportID)
	batch.CompletedAt = timePtr(row.CompletedAt)
	return batch
}

func importRowErrorFromRow(row sqlcgen.ImportRowError) domain.ImportRowError {
	return domain.ImportRowError{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		ImportBatchID:  row.ImportBatchID,
		RowNumber:      int(row.RowNumber),
		Field:          row.Field,
		RawValue:       row.RawValue,
		ErrorCode:      row.ErrorCode,
		ErrorMessage:   row.ErrorMessage,
		RowHash:        row.RowHash,
	}
}

func rawSourceFromRow(row sqlcgen.RawSource) domain.RawSource {
	return domain.RawSource{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		SourceType:     domain.RawSourceType(row.SourceType),
		SourceID:       row.SourceID,
		StorageURI:     row.StorageUri,
		Checksum:       row.Checksum,
		SizeBytes:      row.SizeBytes,
		ContentType:    row.ContentType,
		ReceivedAt:     row.ReceivedAt.Time.UTC(),
	}
}

func outboxEventFromRow(row sqlcgen.OutboxEvent) domain.OutboxEvent {
	event := domain.OutboxEvent{
		ID:            row.ID,
		AggregateType: row.AggregateType,
		AggregateID:   row.AggregateID,
		EventType:     row.EventType,
		Payload:       json.RawMessage(row.Payload),
		Status:        domain.OutboxStatus(row.Status),
		CreatedAt:     row.CreatedAt.Time.UTC(),
		RetryCount:    int(row.RetryCount),
	}
	event.PublishedAt = timePtr(row.PublishedAt)
	return event
}

type importAudit struct {
	ID                uuid.UUID  `json:"id"`
	SourceType        string     `json:"source_type"`
	ProviderAccountID *uuid.UUID `json:"provider_account_id,omitempty"`
	BankAccountID     *uuid.UUID `json:"bank_account_id,omitempty"`
	Filename          string     `json:"filename"`
	Checksum          string     `json:"checksum"`
	Status            string     `json:"status"`
	RawSourceID       uuid.UUID  `json:"raw_source_id"`
}

func importAuditPayload(batch domain.ImportBatch) importAudit {
	return importAudit{
		ID:                batch.ID,
		SourceType:        string(batch.SourceType),
		ProviderAccountID: batch.ProviderAccountID,
		BankAccountID:     batch.BankAccountID,
		Filename:          batch.Filename,
		Checksum:          batch.Checksum,
		Status:            string(batch.Status),
		RawSourceID:       batch.RawSourceID,
	}
}

func (r *Repository) CountPendingOutbox(ctx context.Context) (int, error) {
	count, err := r.queries.CountPendingOutbox(ctx)
	if err != nil {
		return 0, mapError(err)
	}
	return int(count), nil
}
