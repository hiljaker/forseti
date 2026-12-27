package httpserver

import (
	"context"
	"errors"
	"log/slog"
	stdhttp "net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/ingestion"
	"github.com/hiljaker/forsetti/internal/repository"
)

type ImportService interface {
	Upload(ctx context.Context, tenant repository.Tenant, input ingestion.UploadInput) (ingestion.UploadResult, error)
	PresignUpload(ctx context.Context, tenant repository.Tenant, input ingestion.PresignUploadInput) (ingestion.PresignUploadResult, error)
	CompletePresignedUpload(ctx context.Context, tenant repository.Tenant, input ingestion.CompletePresignedUploadInput) (ingestion.UploadResult, error)
	List(ctx context.Context, tenant repository.Tenant, status, sourceType string) ([]domain.ImportBatch, error)
	Get(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) (domain.ImportBatch, error)
	Errors(ctx context.Context, tenant repository.Tenant, importID uuid.UUID) ([]domain.ImportRowError, error)
}

type importUploadResponse struct {
	ImportID  uuid.UUID `json:"import_id"`
	Status    string    `json:"status"`
	Duplicate bool      `json:"duplicate"`
	Checksum  string    `json:"checksum"`
}

type importPresignRequest struct {
	SourceType         string     `json:"source_type"`
	ProviderAccountID  *uuid.UUID `json:"provider_account_id"`
	BankAccountID      *uuid.UUID `json:"bank_account_id"`
	SupersedesImportID *uuid.UUID `json:"supersedes_import_id"`
	Filename           string     `json:"filename"`
	SizeBytes          int64      `json:"size_bytes"`
}

type importPresignCompleteRequest struct {
	importPresignRequest
	ObjectKey string `json:"object_key"`
}

type importPresignResponse struct {
	UploadURL string            `json:"upload_url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers"`
	ObjectKey string            `json:"object_key"`
	ExpiresAt time.Time         `json:"expires_at"`
}

type importResponse struct {
	ID                 uuid.UUID  `json:"id"`
	SourceType         string     `json:"source_type"`
	ProviderAccountID  *uuid.UUID `json:"provider_account_id,omitempty"`
	BankAccountID      *uuid.UUID `json:"bank_account_id,omitempty"`
	Filename           string     `json:"filename"`
	Checksum           string     `json:"checksum"`
	Status             string     `json:"status"`
	TotalRows          int        `json:"total_rows"`
	ValidRows          int        `json:"valid_rows"`
	InvalidRows        int        `json:"invalid_rows"`
	SupersedesImportID *uuid.UUID `json:"supersedes_import_id,omitempty"`
	RawSourceID        uuid.UUID  `json:"raw_source_id"`
	ReceivedAt         time.Time  `json:"received_at"`
	CompletedAt        *time.Time `json:"completed_at,omitempty"`
}

type importRowErrorResponse struct {
	ID           uuid.UUID `json:"id"`
	ImportID     uuid.UUID `json:"import_id"`
	RowNumber    int       `json:"row_number"`
	Field        string    `json:"field"`
	RawValue     string    `json:"raw_value"`
	ErrorCode    string    `json:"error_code"`
	ErrorMessage string    `json:"error_message"`
	RowHash      string    `json:"row_hash"`
}

func handleUploadImport(service ImportService, maxBytes int64, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := importRequestContext(c)
		if !ok {
			return
		}

		if maxBytes < 1 {
			maxBytes = 100 << 20
		}
		c.Request.Body = stdhttp.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+(1<<20))
		file, header, err := c.Request.FormFile("file")
		if err != nil {
			AbortValidation(c, []FieldError{{Field: "file", Message: "is required"}})
			return
		}
		defer func() {
			_ = file.Close()
		}()

		providerAccountID, ok := optionalUUIDForm(c, "provider_account_id")
		if !ok {
			return
		}
		bankAccountID, ok := optionalUUIDForm(c, "bank_account_id")
		if !ok {
			return
		}
		supersedesImportID, ok := optionalUUIDForm(c, "supersedes_import_id")
		if !ok {
			return
		}

		result, err := service.Upload(c.Request.Context(), tenant, ingestion.UploadInput{
			SourceType:         c.PostForm("source_type"),
			ProviderAccountID:  providerAccountID,
			BankAccountID:      bankAccountID,
			SupersedesImportID: supersedesImportID,
			Filename:           header.Filename,
			ContentType:        header.Header.Get("Content-Type"),
			Size:               header.Size,
			Reader:             file,
			Audit: ingestion.AuditInfo{
				ActorType: audit.ActorType,
				ActorID:   audit.ActorID,
				RequestID: audit.RequestID,
			},
		})
		if err != nil {
			handleImportError(c, logger, "upload import failed", err)
			return
		}
		c.JSON(stdhttp.StatusAccepted, importUploadResponse{
			ImportID:  result.Batch.ID,
			Status:    string(result.Batch.Status),
			Duplicate: result.Duplicate,
			Checksum:  result.Batch.Checksum,
		})
	}
}

func handlePresignImportUpload(service ImportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := importRequestContext(c)
		if !ok {
			return
		}
		var request importPresignRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		result, err := service.PresignUpload(c.Request.Context(), tenant, ingestion.PresignUploadInput{
			SourceType:         request.SourceType,
			ProviderAccountID:  request.ProviderAccountID,
			BankAccountID:      request.BankAccountID,
			SupersedesImportID: request.SupersedesImportID,
			Filename:           request.Filename,
			Size:               request.SizeBytes,
			Audit: ingestion.AuditInfo{
				ActorType: audit.ActorType,
				ActorID:   audit.ActorID,
				RequestID: audit.RequestID,
			},
		})
		if err != nil {
			handleImportError(c, logger, "presign import upload failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, importPresignResponse{
			UploadURL: result.UploadURL,
			Method:    stdhttp.MethodPut,
			Headers:   map[string]string{"Content-Type": result.ContentType},
			ObjectKey: result.ObjectKey,
			ExpiresAt: result.ExpiresAt,
		})
	}
}

func handleCompletePresignedImport(service ImportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := importRequestContext(c)
		if !ok {
			return
		}
		var request importPresignCompleteRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}
		result, err := service.CompletePresignedUpload(c.Request.Context(), tenant, ingestion.CompletePresignedUploadInput{
			SourceType:         request.SourceType,
			ProviderAccountID:  request.ProviderAccountID,
			BankAccountID:      request.BankAccountID,
			SupersedesImportID: request.SupersedesImportID,
			Filename:           request.Filename,
			Size:               request.SizeBytes,
			ObjectKey:          request.ObjectKey,
			Audit: ingestion.AuditInfo{
				ActorType: audit.ActorType,
				ActorID:   audit.ActorID,
				RequestID: audit.RequestID,
			},
		})
		if err != nil {
			handleImportError(c, logger, "complete presigned import failed", err)
			return
		}
		c.JSON(stdhttp.StatusAccepted, importUploadResponse{
			ImportID:  result.Batch.ID,
			Status:    string(result.Batch.Status),
			Duplicate: result.Duplicate,
			Checksum:  result.Batch.Checksum,
		})
	}
}

func handleListImports(service ImportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}

		imports, err := service.List(c.Request.Context(), tenant, c.Query("status"), c.Query("source_type"))
		if err != nil {
			handleImportError(c, logger, "list imports failed", err)
			return
		}
		items := make([]importResponse, 0, len(imports))
		for _, batch := range imports {
			items = append(items, importResponseFrom(batch))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleGetImport(service ImportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		importID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		batch, err := service.Get(c.Request.Context(), tenant, importID)
		if err != nil {
			handleImportError(c, logger, "get import failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, importResponseFrom(batch))
	}
}

func handleListImportErrors(service ImportService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}
		importID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		rowErrors, err := service.Errors(c.Request.Context(), tenant, importID)
		if err != nil {
			handleImportError(c, logger, "list import errors failed", err)
			return
		}
		items := make([]importRowErrorResponse, 0, len(rowErrors))
		for _, rowError := range rowErrors {
			items = append(items, importRowErrorResponse{
				ID:           rowError.ID,
				ImportID:     rowError.ImportBatchID,
				RowNumber:    rowError.RowNumber,
				Field:        rowError.Field,
				RawValue:     rowError.RawValue,
				ErrorCode:    rowError.ErrorCode,
				ErrorMessage: rowError.ErrorMessage,
				RowHash:      rowError.RowHash,
			})
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func importRequestContext(c *gin.Context) (repository.Tenant, ingestion.AuditInfo, bool) {
	principal, ok := principalFrom(c)
	if !ok {
		AbortUnauthorized(c)
		return repository.Tenant{}, ingestion.AuditInfo{}, false
	}
	tenant, err := repository.NewTenant(principal.Organization.ID)
	if err != nil {
		AbortInternal(c)
		return repository.Tenant{}, ingestion.AuditInfo{}, false
	}
	actorType, actorID, ok := requestAuditActor(c)
	if !ok {
		return repository.Tenant{}, ingestion.AuditInfo{}, false
	}
	return tenant, ingestion.AuditInfo{
		ActorType: actorType,
		ActorID:   actorID,
		RequestID: RequestID(c),
	}, true
}

func optionalUUIDForm(c *gin.Context, name string) (*uuid.UUID, bool) {
	raw := strings.TrimSpace(c.PostForm(name))
	if raw == "" {
		return nil, true
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		AbortValidation(c, []FieldError{{Field: name, Message: "must be a valid UUID"}})
		return nil, false
	}
	return &parsed, true
}

func handleImportError(c *gin.Context, logger *slog.Logger, action string, err error) {
	var validation *ingestion.ValidationError
	switch {
	case errors.As(err, &validation):
		fields := make([]FieldError, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			fields = append(fields, FieldError{Field: field.Field, Message: field.Message})
		}
		AbortValidation(c, fields)
	case errors.Is(err, ingestion.ErrUnsupportedSource):
		AbortUnprocessable(c, "unsupported source type")
	case errors.Is(err, ingestion.ErrFileTooLarge):
		AbortPayloadTooLarge(c)
	case errors.Is(err, ingestion.ErrEmptyFile):
		AbortValidation(c, []FieldError{{Field: "file", Message: "must not be empty"}})
	case errors.Is(err, ingestion.ErrStorageUnavailable):
		AbortUnavailable(c, "raw storage is not configured")
	case errors.Is(err, repository.ErrNotFound):
		AbortNotFound(c)
	case errors.Is(err, repository.ErrConflict):
		AbortDuplicate(c)
	default:
		if logger != nil {
			logger.Error(action, "error", err, "request_id", RequestID(c))
		}
		AbortInternal(c)
	}
}

func importResponseFrom(batch domain.ImportBatch) importResponse {
	return importResponse{
		ID:                 batch.ID,
		SourceType:         string(batch.SourceType),
		ProviderAccountID:  batch.ProviderAccountID,
		BankAccountID:      batch.BankAccountID,
		Filename:           batch.Filename,
		Checksum:           batch.Checksum,
		Status:             string(batch.Status),
		TotalRows:          batch.TotalRows,
		ValidRows:          batch.ValidRows,
		InvalidRows:        batch.InvalidRows,
		SupersedesImportID: batch.SupersedesImportID,
		RawSourceID:        batch.RawSourceID,
		ReceivedAt:         batch.ReceivedAt,
		CompletedAt:        batch.CompletedAt,
	}
}
