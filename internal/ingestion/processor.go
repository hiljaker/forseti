package ingestion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type importLocker interface {
	WithImportLock(ctx context.Context, importID uuid.UUID, fn func() error) (bool, error)
}

type ProcessorStore interface {
	GetImport(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) (domain.ImportBatch, error)
	GetRawSource(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.RawSource, error)
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	UpdateImportStatus(ctx context.Context, params repository.UpdateImportStatusParams) (domain.ImportBatch, error)
	CreateImportRowError(ctx context.Context, params repository.CreateImportRowErrorParams) error
	CreateProviderTransaction(ctx context.Context, params repository.CreateProviderTransactionParams) (domain.ProviderTransaction, error)
	GetProviderTransactionByExternalID(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, externalID string) (domain.ProviderTransaction, error)
	GetProviderTransactionByRawRow(ctx context.Context, tenant repository.Tenant, rawSourceID uuid.UUID, rawRowID string) (domain.ProviderTransaction, error)
	GetBankStatementByImport(ctx context.Context, tenant repository.Tenant, importBatchID uuid.UUID) (domain.BankStatement, error)
	CreateBankStatementIfAbsent(ctx context.Context, params repository.CreateBankStatementParams) (domain.BankStatement, bool, error)
	UpdateBankStatementStatus(ctx context.Context, tenant repository.Tenant, id uuid.UUID, status domain.ImportStatus) (domain.BankStatement, error)
	CheckBankStatementBalances(ctx context.Context, tenant repository.Tenant, bankStatementID uuid.UUID) (*domain.ExceptionCase, error)
	CreateBankStatementEntryIfAbsent(ctx context.Context, params repository.CreateBankStatementEntryParams) (domain.BankStatementEntry, bool, error)
	CreateBankEntryIfAbsent(ctx context.Context, params repository.CreateBankEntryParams) (domain.BankEntry, bool, error)
}

const (
	defaultMaxImportErrors   = 10000
	defaultMaxXLSXUnzipBytes = 256 << 20
)

var ErrRawSourceChecksum = errors.New("ingestion: raw source checksum mismatch")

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

	switch batch.SourceType {
	case domain.ImportSourceTypeProviderReport:
		return p.processProviderReport(ctx, tenant, batch)
	case domain.ImportSourceTypeBankStatement:
		return p.processBankStatement(ctx, tenant, batch)
	default:
		return p.failImport(ctx, tenant, batch, "UNSUPPORTED_SOURCE_TYPE", "source type is not supported")
	}
}

func (p *Processor) processProviderReport(ctx context.Context, tenant repository.Tenant, batch domain.ImportBatch) error {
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

	tempFile, err := p.readRawSource(ctx, tenant, rawSource)
	if err != nil {
		return p.failRawSource(ctx, tenant, batch, err)
	}
	defer cleanupTempFile(tempFile)

	result, err := ParseProviderReportWithLimits(tempFile, account.ProviderCode, p.maxRows, defaultMaxImportErrors)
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

	return p.finishImport(ctx, tenant, batch, result.TotalRows, validRows, invalidRows)
}

func (p *Processor) processBankStatement(ctx context.Context, tenant repository.Tenant, batch domain.ImportBatch) error {
	if batch.BankAccountID == nil {
		return p.failImport(ctx, tenant, batch, "BANK_ACCOUNT_MISSING", "bank account is required for bank statement")
	}

	rawSource, err := p.store.GetRawSource(ctx, tenant, batch.RawSourceID)
	if err != nil {
		return err
	}
	bankAccount, err := p.store.GetBankAccount(ctx, tenant, *batch.BankAccountID)
	if err != nil {
		return p.failImport(ctx, tenant, batch, "BANK_ACCOUNT_NOT_FOUND", "bank account does not exist")
	}
	if bankAccount.Status != domain.BankAccountStatusActive {
		return p.failImport(ctx, tenant, batch, "BANK_ACCOUNT_INACTIVE", "bank account is inactive")
	}

	if _, err := p.store.UpdateImportStatus(ctx, repository.UpdateImportStatusParams{
		Tenant: tenant,
		ID:     batch.ID,
		Status: domain.ImportStatusParsing,
	}); err != nil {
		return err
	}

	tempFile, err := p.readRawSource(ctx, tenant, rawSource)
	if err != nil {
		return p.failRawSource(ctx, tenant, batch, err)
	}
	defer cleanupTempFile(tempFile)

	var result BankParseResult
	switch strings.ToLower(filepath.Ext(batch.Filename)) {
	case ".xlsx":
		unzipLimit := maxInt64(p.maxRows * 1024)
		if unzipLimit > defaultMaxXLSXUnzipBytes {
			unzipLimit = defaultMaxXLSXUnzipBytes
		}
		result, err = ParseBankStatementXLSXWithLimits(tempFile, unzipLimit, p.maxRows, defaultMaxImportErrors)
	default:
		result, err = ParseBankStatementCSVWithLimits(tempFile, p.maxRows, defaultMaxImportErrors)
	}
	if errors.Is(err, ErrTooManyRows) {
		return p.failImport(ctx, tenant, batch, "TOO_MANY_ROWS", "file exceeds maximum row count")
	}
	if errors.Is(err, ErrTooManyErrors) {
		return p.failImport(ctx, tenant, batch, "TOO_MANY_ERRORS", "file exceeds maximum row error count")
	}
	if err != nil {
		return p.failImport(ctx, tenant, batch, "PARSE_FAILED", err.Error())
	}
	if len(result.Rows) == 0 {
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
		return p.failImport(ctx, tenant, batch, "NO_VALID_ROWS", "bank statement has no valid rows")
	}

	periodStart := result.Rows[0].EffectiveDate
	periodEnd := result.Rows[0].EffectiveDate
	for _, row := range result.Rows[1:] {
		if row.EffectiveDate.Before(periodStart) {
			periodStart = row.EffectiveDate
		}
		if row.EffectiveDate.After(periodEnd) {
			periodEnd = row.EffectiveDate
		}
	}

	statement, _, err := p.store.CreateBankStatementIfAbsent(ctx, repository.CreateBankStatementParams{
		Tenant:        tenant,
		BankAccountID: bankAccount.ID,
		StatementRef:  statementRef(batch.Filename),
		PeriodStart:   periodStart,
		PeriodEnd:     periodEnd,
		Checksum:      batch.Checksum,
		RawSourceID:   rawSource.ID,
		ImportBatchID: batch.ID,
		Status:        domain.ImportStatusParsing,
	})
	if err != nil {
		return err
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
		entry, _, err := p.store.CreateBankStatementEntryIfAbsent(ctx, repository.CreateBankStatementEntryParams{
			Tenant:          tenant,
			BankStatementID: statement.ID,
			RowNumber:       row.RowNumber,
			ValueDate:       row.ValueDate,
			BookingDate:     row.BookingDate,
			EffectiveDate:   row.EffectiveDate,
			Direction:       row.Direction,
			AmountMinor:     row.AmountMinor,
			Currency:        row.Currency,
			Reference:       row.Reference,
			Description:     row.Description,
			BalanceMinor:    row.BalanceMinor,
			RowHash:         row.RowHash,
			RawSourceID:     rawSource.ID,
			ImportBatchID:   batch.ID,
			RawRowID:        row.RawRowID,
			Status:          "unmatched",
		})
		if err != nil {
			return err
		}

		entryType := domain.BankEntryTypeAdjustmentDebit
		if row.Direction == domain.BankDirectionIn {
			entryType = domain.BankEntryTypeCredit
		}
		provenance, err := json.Marshal(map[string]string{
			"raw_source_id":   rawSource.ID.String(),
			"import_batch_id": batch.ID.String(),
			"raw_row_id":      row.RawRowID,
		})
		if err != nil {
			return fmt.Errorf("marshal bank entry provenance: %w", err)
		}
		if _, _, err := p.store.CreateBankEntryIfAbsent(ctx, repository.CreateBankEntryParams{
			Tenant:           tenant,
			BankAccountID:    bankAccount.ID,
			StatementEntryID: &entry.ID,
			EntryType:        entryType,
			Direction:        row.Direction,
			AmountMinor:      row.AmountMinor,
			Currency:         row.Currency,
			EffectiveDate:    row.EffectiveDate,
			Reference:        row.Reference,
			RawSourceID:      &rawSource.ID,
			ImportBatchID:    &batch.ID,
			RawRowID:         &row.RawRowID,
			Provenance:       provenance,
			Status:           "active",
		}); err != nil {
			return err
		}
		validRows++
	}

	status := domain.ImportStatusCompleted
	if invalidRows > 0 {
		status = domain.ImportStatusCompletedWithErrors
	}
	if _, err := p.store.CheckBankStatementBalances(ctx, tenant, statement.ID); err != nil {
		return err
	}
	if _, err := p.store.UpdateBankStatementStatus(ctx, tenant, statement.ID, status); err != nil {
		return err
	}
	return p.finishImport(ctx, tenant, batch, result.TotalRows, validRows, invalidRows)
}

func (p *Processor) finishImport(ctx context.Context, tenant repository.Tenant, batch domain.ImportBatch, totalRows, validRows, invalidRows int) error {
	status := domain.ImportStatusCompleted
	if invalidRows > 0 {
		status = domain.ImportStatusCompletedWithErrors
	}
	completedAt := time.Now().UTC()
	_, err := p.store.UpdateImportStatus(ctx, repository.UpdateImportStatusParams{
		Tenant:      tenant,
		ID:          batch.ID,
		Status:      status,
		TotalRows:   totalRows,
		ValidRows:   validRows,
		InvalidRows: invalidRows,
		CompletedAt: &completedAt,
	})
	return err
}

func (p *Processor) readRawSource(ctx context.Context, tenant repository.Tenant, rawSource domain.RawSource) (*os.File, error) {
	if p.storage == nil {
		return nil, ErrStorageUnavailable
	}
	reader, err := p.storage.Get(ctx, storageKey(rawSource.StorageURI))
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = reader.Close()
	}()

	tempFile, err := os.CreateTemp("", "forsetti-raw-*")
	if err != nil {
		return nil, fmt.Errorf("create raw source temp file: %w", err)
	}
	if err := tempFile.Chmod(0o600); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return nil, fmt.Errorf("chmod raw source temp file: %w", err)
	}

	hasher := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tempFile, hasher), reader); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return nil, fmt.Errorf("read raw source: %w", err)
	}
	if rawSource.Checksum != "" {
		actualChecksum := hex.EncodeToString(hasher.Sum(nil))
		if !strings.EqualFold(actualChecksum, rawSource.Checksum) {
			_ = tempFile.Close()
			_ = os.Remove(tempFile.Name())
			return nil, ErrRawSourceChecksum
		}
	}
	if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return nil, fmt.Errorf("rewind raw source: %w", err)
	}
	return tempFile, nil
}

func cleanupTempFile(file *os.File) {
	if file == nil {
		return
	}
	_ = file.Close()
	_ = os.Remove(file.Name())
}

func (p *Processor) failRawSource(ctx context.Context, tenant repository.Tenant, batch domain.ImportBatch, err error) error {
	switch {
	case errors.Is(err, ErrStorageUnavailable):
		return p.failImport(ctx, tenant, batch, "STORAGE_UNAVAILABLE", "raw storage is not configured")
	case errors.Is(err, ErrRawSourceChecksum):
		return p.failImport(ctx, tenant, batch, "CHECKSUM_MISMATCH", "raw source checksum does not match stored metadata")
	default:
		return p.failImport(ctx, tenant, batch, "STORAGE_READ_FAILED", err.Error())
	}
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

func statementRef(filename string) string {
	base := filepath.Base(strings.TrimSpace(filename))
	extension := filepath.Ext(base)
	return strings.TrimSuffix(base, extension)
}

func maxInt64(value int) int64 {
	if value < 0 {
		return 0
	}
	return int64(value)
}
