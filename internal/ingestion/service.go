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

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/storage"
	"github.com/hiljaker/forsetti/internal/repository"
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

type PresignObjectStore interface {
	PresignPut(ctx context.Context, key string, expires time.Duration) (string, error)
}

type Service struct {
	store    Store
	storage  ObjectStore
	maxBytes int64
}

const presignedUploadTTL = 15 * time.Minute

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

type PresignUploadInput struct {
	SourceType         string
	ProviderAccountID  *uuid.UUID
	BankAccountID      *uuid.UUID
	SupersedesImportID *uuid.UUID
	Filename           string
	Size               int64
	Audit              AuditInfo
}

type PresignUploadResult struct {
	UploadURL   string
	ObjectKey   string
	ContentType string
	ExpiresAt   time.Time
}

type CompletePresignedUploadInput struct {
	SourceType         string
	ProviderAccountID  *uuid.UUID
	BankAccountID      *uuid.UUID
	SupersedesImportID *uuid.UUID
	Filename           string
	Size               int64
	ObjectKey          string
	Audit              AuditInfo
}

type createImportInput struct {
	RawSourceID        uuid.UUID
	SourceType         domain.ImportSourceType
	ProviderAccountID  *uuid.UUID
	BankAccountID      *uuid.UUID
	SupersedesImportID *uuid.UUID
	Filename           string
	Checksum           string
	StorageURI         string
	ContentType        string
	SizeBytes          int64
	Audit              AuditInfo
}

func (s *Service) Upload(ctx context.Context, tenant repository.Tenant, input UploadInput) (UploadResult, error) {
	sourceType, filename, contentType, err := s.validateUpload(
		ctx,
		tenant,
		input.SourceType,
		input.ProviderAccountID,
		input.BankAccountID,
		input.Filename,
	)
	if err != nil {
		return UploadResult{}, err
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
	if err := s.storage.Put(ctx, key, tempFile, size, contentType); err != nil {
		if errors.Is(err, storage.ErrNotConfigured) {
			return UploadResult{}, ErrStorageUnavailable
		}
		return UploadResult{}, fmt.Errorf("store raw source: %w", err)
	}

	return s.createImport(ctx, tenant, createImportInput{
		RawSourceID:        rawSourceID,
		SourceType:         sourceType,
		ProviderAccountID:  input.ProviderAccountID,
		BankAccountID:      input.BankAccountID,
		SupersedesImportID: input.SupersedesImportID,
		Filename:           filename,
		Checksum:           checksum,
		StorageURI:         s.storage.URI(key),
		ContentType:        contentType,
		SizeBytes:          size,
		Audit:              input.Audit,
	})
}

func (s *Service) PresignUpload(ctx context.Context, tenant repository.Tenant, input PresignUploadInput) (PresignUploadResult, error) {
	sourceType, _, contentType, err := s.validateUpload(
		ctx,
		tenant,
		input.SourceType,
		input.ProviderAccountID,
		input.BankAccountID,
		input.Filename,
	)
	if err != nil {
		return PresignUploadResult{}, err
	}
	if input.Size <= 0 {
		return PresignUploadResult{}, &ValidationError{Fields: []FieldError{{Field: "size_bytes", Message: "must be greater than 0"}}}
	}
	if input.Size > s.maxBytes {
		return PresignUploadResult{}, ErrFileTooLarge
	}
	if s.storage == nil {
		return PresignUploadResult{}, ErrStorageUnavailable
	}
	presigner, ok := s.storage.(PresignObjectStore)
	if !ok {
		return PresignUploadResult{}, ErrStorageUnavailable
	}

	rawSourceID, err := uuid.NewV7()
	if err != nil {
		return PresignUploadResult{}, fmt.Errorf("generate raw source id: %w", err)
	}
	receivedAt := time.Now().UTC()
	key := objectKey(tenant.OrganizationID(), sourceType, receivedAt, rawSourceID)
	uploadURL, err := presigner.PresignPut(ctx, key, presignedUploadTTL)
	if errors.Is(err, storage.ErrNotConfigured) {
		return PresignUploadResult{}, ErrStorageUnavailable
	}
	if err != nil {
		return PresignUploadResult{}, fmt.Errorf("presign upload: %w", err)
	}
	return PresignUploadResult{
		UploadURL:   uploadURL,
		ObjectKey:   key,
		ContentType: contentType,
		ExpiresAt:   receivedAt.Add(presignedUploadTTL),
	}, nil
}

func (s *Service) CompletePresignedUpload(ctx context.Context, tenant repository.Tenant, input CompletePresignedUploadInput) (UploadResult, error) {
	sourceType, filename, contentType, err := s.validateUpload(
		ctx,
		tenant,
		input.SourceType,
		input.ProviderAccountID,
		input.BankAccountID,
		input.Filename,
	)
	if err != nil {
		return UploadResult{}, err
	}
	if input.Size <= 0 {
		return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "size_bytes", Message: "must be greater than 0"}}}
	}
	if input.Size > s.maxBytes {
		return UploadResult{}, ErrFileTooLarge
	}
	rawSourceID, err := parsePresignedObjectKey(tenant.OrganizationID(), sourceType, input.ObjectKey)
	if err != nil {
		return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "object_key", Message: "must be a valid upload key for this organization and source type"}}}
	}
	if s.storage == nil {
		return UploadResult{}, ErrStorageUnavailable
	}

	reader, err := s.storage.Get(ctx, input.ObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrNotConfigured) {
			return UploadResult{}, ErrStorageUnavailable
		}
		if storage.IsNotFound(err) {
			return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "object_key", Message: "uploaded object was not found"}}}
		}
		return UploadResult{}, fmt.Errorf("read uploaded object: %w", err)
	}
	defer func() {
		_ = reader.Close()
	}()

	tempFile, size, checksum, err := s.receive(reader)
	if err != nil {
		if storage.IsNotFound(err) {
			return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "object_key", Message: "uploaded object was not found"}}}
		}
		return UploadResult{}, err
	}
	defer func() {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
	}()

	if size != input.Size {
		return UploadResult{}, &ValidationError{Fields: []FieldError{{Field: "size_bytes", Message: "does not match uploaded object"}}}
	}

	existing, err := s.store.GetImportByChecksum(ctx, tenant, sourceType, checksum)
	if err == nil {
		return UploadResult{Batch: existing, Duplicate: true}, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return UploadResult{}, err
	}

	return s.createImport(ctx, tenant, createImportInput{
		RawSourceID:        rawSourceID,
		SourceType:         sourceType,
		ProviderAccountID:  input.ProviderAccountID,
		BankAccountID:      input.BankAccountID,
		SupersedesImportID: input.SupersedesImportID,
		Filename:           filename,
		Checksum:           checksum,
		StorageURI:         s.storage.URI(input.ObjectKey),
		ContentType:        contentType,
		SizeBytes:          size,
		Audit:              input.Audit,
	})
}

func (s *Service) validateUpload(
	ctx context.Context,
	tenant repository.Tenant,
	rawSourceType string,
	providerAccountID *uuid.UUID,
	bankAccountID *uuid.UUID,
	rawFilename string,
) (domain.ImportSourceType, string, string, error) {
	sourceType, fieldErr := parseSourceType(rawSourceType)
	fields := make([]FieldError, 0, 5)
	if fieldErr != nil {
		fields = append(fields, *fieldErr)
	}

	filename := filepath.Base(strings.TrimSpace(rawFilename))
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
		if providerAccountID == nil || *providerAccountID == uuid.Nil {
			fields = append(fields, FieldError{Field: "provider_account_id", Message: "is required"})
		}
		if bankAccountID != nil {
			fields = append(fields, FieldError{Field: "bank_account_id", Message: "is not supported for provider_report"})
		}
	case domain.ImportSourceTypeBankStatement:
		if extension != ".csv" && extension != ".xlsx" {
			fields = append(fields, FieldError{Field: "file", Message: "must be a .csv or .xlsx file for bank_statement"})
		}
		if bankAccountID == nil || *bankAccountID == uuid.Nil {
			fields = append(fields, FieldError{Field: "bank_account_id", Message: "is required"})
		}
		if providerAccountID != nil {
			fields = append(fields, FieldError{Field: "provider_account_id", Message: "is not supported for bank_statement"})
		}
	case domain.ImportSourceTypeExpectedPayment:
		fields = append(fields, FieldError{Field: "source_type", Message: "expected_payment import is not supported"})
	}
	if len(fields) > 0 {
		return "", "", "", &ValidationError{Fields: fields}
	}

	if sourceType == domain.ImportSourceTypeProviderReport {
		providerAccount, err := s.store.GetProviderAccount(ctx, tenant, *providerAccountID)
		if errors.Is(err, repository.ErrNotFound) {
			return "", "", "", &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "does not exist in this organization"}}}
		}
		if err != nil {
			return "", "", "", err
		}
		if providerAccount.Status != domain.ProviderAccountStatusActive {
			return "", "", "", &ValidationError{Fields: []FieldError{{Field: "provider_account_id", Message: "must be active"}}}
		}
	}
	if sourceType == domain.ImportSourceTypeBankStatement {
		bankAccount, err := s.store.GetBankAccount(ctx, tenant, *bankAccountID)
		if errors.Is(err, repository.ErrNotFound) {
			return "", "", "", &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "does not exist in this organization"}}}
		}
		if err != nil {
			return "", "", "", err
		}
		if bankAccount.Status != domain.BankAccountStatusActive {
			return "", "", "", &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "must be active"}}}
		}
		if !strings.EqualFold(bankAccount.Currency, "IDR") {
			return "", "", "", &ValidationError{Fields: []FieldError{{Field: "bank_account_id", Message: "must use IDR currency"}}}
		}
	}

	return sourceType, filename, importContentType(filename), nil
}

func (s *Service) createImport(ctx context.Context, tenant repository.Tenant, input createImportInput) (UploadResult, error) {
	batch, err := s.store.CreateImport(ctx, repository.CreateImportParams{
		Tenant:             tenant,
		RawSourceID:        input.RawSourceID,
		SourceType:         input.SourceType,
		ProviderAccountID:  input.ProviderAccountID,
		BankAccountID:      input.BankAccountID,
		Filename:           input.Filename,
		Checksum:           input.Checksum,
		StorageURI:         input.StorageURI,
		ContentType:        input.ContentType,
		SizeBytes:          input.SizeBytes,
		SupersedesImportID: input.SupersedesImportID,
		Audit: repository.AuditInfo{
			ActorType: input.Audit.ActorType,
			ActorID:   input.Audit.ActorID,
			RequestID: input.Audit.RequestID,
		},
	})
	if errors.Is(err, repository.ErrConflict) {
		existing, getErr := s.store.GetImportByChecksum(ctx, tenant, input.SourceType, input.Checksum)
		if getErr == nil {
			return UploadResult{Batch: existing, Duplicate: true}, nil
		}
	}
	if err != nil {
		return UploadResult{}, err
	}
	return UploadResult{Batch: batch}, nil
}

func parsePresignedObjectKey(
	organizationID uuid.UUID,
	sourceType domain.ImportSourceType,
	key string,
) (uuid.UUID, error) {
	parts := strings.Split(key, "/")
	if len(parts) != 6 || parts[0] != "org" || parts[1] != organizationID.String() || parts[2] != string(sourceType) {
		return uuid.Nil, errors.New("ingestion: invalid upload object key")
	}
	if !isDigits(parts[3], 4) || !isDigits(parts[4], 2) {
		return uuid.Nil, errors.New("ingestion: invalid upload object key")
	}
	rawSourceID, err := uuid.Parse(parts[5])
	if err != nil {
		return uuid.Nil, fmt.Errorf("ingestion: invalid upload object key: %w", err)
	}
	return rawSourceID, nil
}

func isDigits(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, character := range value {
		if character < '0' || character > '9' {
			return false
		}
	}
	return true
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
	tempFile, err := os.CreateTemp("", "forsetti-import-*")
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
