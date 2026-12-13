package ingestion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository"
)

type importLocker interface {
	WithImportLock(ctx context.Context, importID uuid.UUID, fn func() error) (bool, error)
}

type ProcessorStore interface {
	GetImport(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) (domain.ImportBatch, error)
	GetRawSource(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.RawSource, error)
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	UpdateImportStatus(ctx context.Context, params repository.UpdateImportStatusParams) (domain.ImportBatch, error)
	CreateImportRowError(ctx context.Context, params repository.CreateImportRowErrorParams) error
	CreateProviderTransaction(ctx context.Context, params repository.CreateProviderTransactionParams) (domain.ProviderTransaction, error)
	GetProviderTransactionByExternalID(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, externalID string) (domain.ProviderTransaction, error)
	GetProviderTransactionByRawRow(ctx context.Context, tenant repository.Tenant, rawSourceID uuid.UUID, rawRowID string) (domain.ProviderTransaction, error)
}

const defaultMaxImportErrors = 10000

type Processor struct {
	store   ProcessorStore
	storage ObjectStore
	maxRows int
}

func NewProcessor(store ProcessorStore, objectStore ObjectStore, maxRows int) *Processor {
	if maxRows < 1 {
		maxRows = 1000000
	}
	return &Processor{store: store, storage: objectStore, maxRows: maxRows}
}

func (p *Processor) ProcessImport(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) error {
	if locker, ok := p.store.(importLocker); ok {
		locked, err := locker.WithImportLock(ctx, importID, func() error {
			return p.processImport(ctx, tenant, importID)
		})
		if err != nil {
			return err
		}
		if !locked {
			return nil
		}
		return nil
	}
	return p.processImport(ctx, tenant, importID)
}

func (p *Processor) processImport(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) error {
	batch, err := p.store.GetImport(ctx, tenant, importID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if batch.Status == domain.ImportStatusCompleted || batch.Status == domain.ImportStatusCompletedWithErrors {
		return nil
	}
	if batch.ProviderAccountID == nil {
		return p.failImport(ctx, tenant, batch, "PROVIDER_ACCOUNT_MISSING", "provider account is required for provider report")
	}

	rawSource, err := p.store.GetRawSource(ctx, tenant, batch.RawSourceID)
	if err != nil {
		return err
	}
	account, err := p.store.GetProviderAccount(ctx, tenant, *batch.ProviderAccountID)
	if err != nil {
		return p.failImport(ctx, tenant, batch, "PROVIDER_ACCOUNT_NOT_FOUND", "provider account does not exist")
	}
	if account.Status != domain.ProviderAccountStatusActive {
		return p.failImport(ctx, tenant, batch, "PROVIDER_ACCOUNT_INACTIVE", "provider account is inactive")
	}

	if _, err := p.store.UpdateImportStatus(ctx, repository.UpdateImportStatusParams{
		Tenant: tenant,
		ID:     batch.ID,
		Status: domain.ImportStatusParsing,
	}); err != nil {
		return err
	}

	if p.storage == nil {
		return p.failImport(ctx, tenant, batch, "STORAGE_UNAVAILABLE", "raw storage is not configured")
	}
	reader, err := p.storage.Get(ctx, storageKey(rawSource.StorageURI))
	if err != nil {
		return p.failImport(ctx, tenant, batch, "STORAGE_READ_FAILED", err.Error())
	}
	defer func() {
		_ = reader.Close()
	}()

	hasher := sha256.New()
	result, err := ParseProviderReportWithLimits(io.TeeReader(reader, hasher), account.ProviderCode, p.maxRows, defaultMaxImportErrors)
	if errors.Is(err, ErrTooManyRows) {
		return p.failImport(ctx, tenant, batch, "TOO_MANY_ROWS", "file exceeds maximum row count")
	}
	if errors.Is(err, ErrTooManyErrors) {
		return p.failImport(ctx, tenant, batch, "TOO_MANY_ERRORS", "file exceeds maximum row error count")
	}
	if err != nil {
		return p.failImport(ctx, tenant, batch, "PARSE_FAILED", err.Error())
	}
	if result.TotalRows > p.maxRows {
		return p.failImport(ctx, tenant, batch, "TOO_MANY_ROWS", "file exceeds maximum row count")
	}
	if rawSource.Checksum != "" {
		actualChecksum := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(actualChecksum, rawSource.Checksum) {
			return p.failImport(ctx, tenant, batch, "CHECKSUM_MISMATCH", "raw source checksum does not match stored metadata")
		}
	}

	validRows := 0
	invalidRows := len(result.Errors)
	for _, rowError := range result.Errors {
		if err := p.store.CreateImportRowError(ctx, repository.CreateImportRowErrorParams{
			Tenant:        tenant,
			ImportBatchID: batch.ID,
			RowNumber:     rowError.RowNumber,
			Field:         rowError.Field,
			RawValue:      rowError.RawValue,
			ErrorCode:     rowError.ErrorCode,
			ErrorMessage:  rowError.ErrorMessage,
			RowHash:       rowError.RowHash,
		}); err != nil {
			return err
		}
	}

	for _, row := range result.Rows {
		if _, err := p.store.GetProviderTransactionByRawRow(ctx, tenant, rawSource.ID, row.RawRowID); err == nil {
			validRows++
			continue
		} else if !errors.Is(err, repository.ErrNotFound) {
			return err
		}

		_, err := p.store.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
			Tenant:                      tenant,
			ProviderAccountID:           account.ID,
			ProviderTransactionID:       row.ProviderTransactionID,
			AmountMinor:                 row.AmountMinor,
			Currency:                    row.Currency,
			StatusRaw:                   row.StatusRaw,
			AuthorizationStatus:         row.Axes.Authorization,
			CaptureStatus:               row.Axes.Capture,
			SettlementStatus:            row.Axes.Settlement,
			OccurredAt:                  row.OccurredAt,
			SettledAt:                   row.SettledAt,
			ParentProviderTransactionID: row.ParentProviderTransactionID,
			RawSourceID:                 &rawSource.ID,
			RawRowID:                    row.RawRowID,
		})
		if errors.Is(err, repository.ErrConflict) {
			existing, getErr := p.store.GetProviderTransactionByExternalID(ctx, tenant, account.ID, row.ProviderTransactionID)
			if getErr == nil && existing.RawSourceID != nil && *existing.RawSourceID == rawSource.ID && existing.RawRowID != nil && *existing.RawRowID == row.RawRowID {
				validRows++
				continue
			}
			invalidRows++
			if createErr := p.store.CreateImportRowError(ctx, repository.CreateImportRowErrorParams{
				Tenant:        tenant,
				ImportBatchID: batch.ID,
				RowNumber:     row.RowNumber,
				Field:         "provider_transaction_id",
				RawValue:      row.ProviderTransactionID,
				ErrorCode:     "DUPLICATE_TRANSACTION",
				ErrorMessage:  "provider transaction already exists",
				RowHash:       row.RawRowID,
			}); createErr != nil {
				return createErr
			}
			continue
		}
		if err != nil {
			return err
		}
		validRows++
	}

	status := domain.ImportStatusCompleted
	if invalidRows > 0 {
		status = domain.ImportStatusCompletedWithErrors
	}
	completedAt := time.Now().UTC()
	_, err = p.store.UpdateImportStatus(ctx, repository.UpdateImportStatusParams{
		Tenant:      tenant,
		ID:          batch.ID,
		Status:      status,
		TotalRows:   result.TotalRows,
		ValidRows:   validRows,
		InvalidRows: invalidRows,
		CompletedAt: &completedAt,
	})
	return err
}

func (p *Processor) failImport(ctx context.Context, tenant repository.Tenant, batch domain.ImportBatch, code, message string) error {
	if err := p.store.CreateImportRowError(ctx, repository.CreateImportRowErrorParams{
		Tenant:        tenant,
		ImportBatchID: batch.ID,
		RowNumber:     0,
		Field:         "file",
		ErrorCode:     code,
		ErrorMessage:  message,
	}); err != nil {
		return err
	}
	completedAt := time.Now().UTC()
	_, err := p.store.UpdateImportStatus(ctx, repository.UpdateImportStatusParams{
		Tenant:      tenant,
		ID:          batch.ID,
		Status:      domain.ImportStatusFailed,
		CompletedAt: &completedAt,
	})
	return err
}

func storageKey(uri string) string {
	if !strings.HasPrefix(uri, "s3://") {
		return uri
	}
	trimmed := strings.TrimPrefix(uri, "s3://")
	parts := strings.SplitN(trimmed, "/", 2)
	if len(parts) == 2 {
		return parts[1]
	}
	return uri
}
