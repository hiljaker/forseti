// Package ingestion menangani penerimaan file/API, dedup, dan orkestrasi
// penyimpanan raw source.
package ingestion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/platform/storage"
	"github.com/hiljaker/forseti/internal/repository"
)

var (
	ErrUnsupportedSource   = errors.New("ingestion: unsupported source type")
	ErrFileTooLarge        = errors.New("ingestion: file too large")
	ErrEmptyFile           = errors.New("ingestion: empty file")
	ErrStorageUnavailable  = errors.New("ingestion: storage unavailable")
	ErrIdempotencyConflict = errors.New("ingestion: idempotency conflict")
)

type AuditInfo struct {
	ActorType domain.AuditActorType
	ActorID   *uuid.UUID
	RequestID string
}

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "ingestion: validation failed"
}

type Store interface {
	GetProviderAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.ProviderAccount, error)
	GetBankAccount(ctx context.Context, tenant repository.Tenant, accountID uuid.UUID) (domain.BankAccount, error)
	GetImportByChecksum(ctx context.Context, tenant repository.Tenant, sourceType domain.ImportSourceType, checksum string) (domain.ImportBatch, error)
	CreateImport(ctx context.Context, params repository.CreateImportParams) (domain.ImportBatch, error)
	GetImport(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) (domain.ImportBatch, error)
	ListImports(ctx context.Context, tenant repository.Tenant, status, sourceType string) ([]domain.ImportBatch, error)
	ListImportErrors(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) ([]domain.ImportRowError, error)
	CreateExpectedPaymentIdempotent(ctx context.Context, params repository.CreateExpectedPaymentIdempotentParams) (repository.ExpectedPaymentIdempotentResult, error)
}

type ObjectStore interface {
	Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	URI(key string) string
}

type Service struct {
	store    Store
	storage  ObjectStore
	maxBytes int64
}

func NewService(store Store, objectStore ObjectStore, maxBytes int64) *Service {
	if maxBytes < 1 {
		maxBytes = 100 << 20
	}
	return &Service{store: store, storage: objectStore, maxBytes: maxBytes}
}

type UploadInput struct {
	SourceType         string
	ProviderAccountID  *uuid.UUID
	BankAccountID      *uuid.UUID
	SupersedesImportID *uuid.UUID
	Filename           string
	ContentType        string
	Size               int64
	Reader             io.Reader
	Audit              AuditInfo
}

type UploadResult struct {
	Batch     domain.ImportBatch
	Duplicate bool
}

func (s *Service) Upload(ctx context.Context, tenant repository.Tenant, input UploadInput) (UploadResult, error) {
	sourceType, fieldErr := parseSourceType(input.SourceType)
	fields := make([]FieldError, 0, 5)
	if fieldErr != nil {
		fields = append(fields, *fieldErr)
	}

	filename := filepath.Base(strings.TrimSpace(input.Filename))
	extension := strings.ToLower(filepath.Ext(filename))
	if filename == "" || filename == "." {
		fields = append(fields, FieldError{Field: "file", Message: "is required"})
	}
	if len(filename) > 255 {
		fields = append(fields, FieldError{Field: "file", Message: "filename is too long"})
	}

	switch sourceType {
	case domain.ImportSourceTypeProviderReport:
		if extension != ".csv" {
			fields = append(fields, FieldError{Field: "file", Message: "must be a .csv file for provider_report"})
		}
		if input.ProviderAccountID == nil || *input.ProviderAccountID == uuid.Nil {
			fields = append(fields, FieldError{Field: "provider_account_id", Message: "is required"})
		}
		if input.BankAccountID != nil {
			fields = append(fields, FieldError{Field: "bank_account_id", Message: "is not supported for provider_report"})
		}
	case domain.ImportSourceTypeBankStatement:
		if extension != ".csv" && extension != ".xlsx" {
			fields = append(fields, FieldError{Field: "file", Message: "must be a .csv or .xlsx file for bank_statement"})
		}
		if input.BankAccountID == nil || *input.BankAccountID == uuid.Nil {
			fields = append(fields, FieldError{Field: "bank_account_id", Message: "is required"})
		}
		if input.ProviderAccountID != nil {
			fields = append(fields, FieldError{Field: "provider_account_id", Message: "is not supported for bank_statement"})
		}
	case domain.ImportSourceTypeExpectedPayment:
		fields = append(fields, FieldError{Field: "source_type", Message: "expected_payment import is not supported"})
	}
	if len(fields) > 0 {
		return UploadResult{}, &ValidationError{Fields: fields}
	}

	if sourceType == domain.ImportSourceTypeProviderReport {
		providerAccount, err := s.store.GetProviderAccount(ctx, tenant, *input.ProviderAccountID)
		if errors.Is(err, repository.ErrNotFound) {
			return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "does not exist in this organization"}}}
		}
		if err != nil {
			return UploadResult{}, err
		}
		if providerAccount.Status != domain.ProviderAccountStatusActive {
			return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "must be active"}}}
		}
	}
	if sourceType == domain.ImportSourceTypeBankStatement {
		bankAccount, err := s.store.GetBankAccount(ctx, tenant, *input.BankAccountID)
		if errors.Is(err, repository.ErrNotFound) {
			return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "does not exist in this organization"}}}
		}
		if err != nil {
			return UploadResult{}, err
		}
		if bankAccount.Status != domain.BankAccountStatusActive {
			return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "must be active"}}}
		}
		if !strings.EqualFold(bankAccount.Currency, "IDR") {
			return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "must use IDR currency"}}}
		}
	}

	tempFile, size, checksum, err := s.receive(input.Reader)
	if err != nil {
		return UploadResult{}, err
	}
	defer func() {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
	}()

	existing, err := s.store.GetImportByChecksum(ctx, tenant, sourceType, checksum)
	if err == nil {
		return UploadResult{Batch: existing, Duplicate: true}, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return UploadResult{}, err
	}

	if s.storage == nil {
		return UploadResult{}, ErrStorageUnavailable
	}
	rawSourceID, err := uuid.NewV7()
	if err != nil {
		return UploadResult{}, fmt.Errorf("generate raw source id: %w", err)
	}
	receivedAt := time.Now().UTC()
	key := objectKey(tenant.OrganizationID(), sourceType, receivedAt, rawSourceID)

	if _, err := tempFile.Seek(0, io.SeekStart); err != nil {
		return UploadResult{}, fmt.Errorf("rewind import file: %w", err)
	}
	if err := s.storage.Put(ctx, key, tempFile, size, importContentType(filename)); err != nil {
		if errors.Is(err, storage.ErrNotConfigured) {
			return UploadResult{}, ErrStorageUnavailable
		}
		return UploadResult{}, fmt.Errorf("store raw source: %w", err)
	}

	batch, err := s.store.CreateImport(ctx, repository.CreateImportParams{
		Tenant:             tenant,
		RawSourceID:        rawSourceID,
		SourceType:         sourceType,
		ProviderAccountID:  input.ProviderAccountID,
		BankAccountID:      input.BankAccountID,
		Filename:           filename,
		Checksum:           checksum,
		StorageURI:         s.storage.URI(key),
		ContentType:        importContentType(filename),
		SizeBytes:          size,
		SupersedesImportID: input.SupersedesImportID,
		Audit: repository.AuditInfo{
			ActorType: input.Audit.ActorType,
			ActorID:   input.Audit.ActorID,
			RequestID: input.Audit.RequestID,
		},
	})
	if errors.Is(err, repository.ErrConflict) {
		existing, getErr := s.store.GetImportByChecksum(ctx, tenant, sourceType, checksum)
		if getErr == nil {
			return UploadResult{Batch: existing, Duplicate: true}, nil
		}
	}
	if err != nil {
		return UploadResult{}, err
	}
	return UploadResult{Batch: batch}, nil
}

func (s *Service) List(ctx context.Context, tenant repository.Tenant, status, sourceType string) ([]domain.ImportBatch, error) {
	return s.store.ListImports(ctx, tenant, status, sourceType)
}

func (s *Service) Get(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) (domain.ImportBatch, error) {
	return s.store.GetImport(ctx, tenant, importID)
}

func (s *Service) Errors(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) ([]domain.ImportRowError, error) {
	return s.store.ListImportErrors(ctx, tenant, importID)
}

func (s *Service) receive(reader io.Reader) (*os.File, int64, string, error) {
	if reader == nil {
		return nil, 0, "", ErrEmptyFile
	}
	tempFile, err := os.CreateTemp("", "forseti-import-*")
	if err != nil {
		return nil, 0, "", fmt.Errorf("create temp file: %w", err)
	}
	if err := tempFile.Chmod(0o600); err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return nil, 0, "", fmt.Errorf("chmod temp file: %w", err)
	}

	hasher := sha256.New()
	limited := io.LimitReader(reader, s.maxBytes+1)
	size, err := io.Copy(io.MultiWriter(tempFile, hasher), limited)
	if err != nil {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return nil, 0, "", fmt.Errorf("read import file: %w", err)
	}
	if size == 0 {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return nil, 0, "", ErrEmptyFile
	}
	if size > s.maxBytes {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
		return nil, 0, "", ErrFileTooLarge
	}

	return tempFile, size, hex.EncodeToString(hasher.Sum(nil)), nil
}

func parseSourceType(raw string) (domain.ImportSourceType, *FieldError) {
	value := domain.ImportSourceType(strings.ToLower(strings.TrimSpace(raw)))
	if value == "" {
		return "", &FieldError{Field: "source_type", Message: "is required"}
	}
	switch value {
	case domain.ImportSourceTypeProviderReport, domain.ImportSourceTypeBankStatement, domain.ImportSourceTypeExpectedPayment:
		return value, nil
	default:
		return "", &FieldError{Field: "source_type", Message: "must be provider_report, bank_statement, or expected_payment"}
	}
}

func objectKey(organizationID uuid.UUID, sourceType domain.ImportSourceType, receivedAt time.Time, rawSourceID uuid.UUID) string {
	return fmt.Sprintf("org/%s/%s/%s/%s/%s", organizationID, sourceType, receivedAt.Format("2006"), receivedAt.Format("01"), rawSourceID)
}

func importContentType(filename string) string {
	if strings.EqualFold(filepath.Ext(filename), ".xlsx") {
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	}
	return "text/csv"
}
