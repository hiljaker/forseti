package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type RawSourceType string

const (
	RawSourceTypeFile    RawSourceType = "file"
	RawSourceTypeWebhook RawSourceType = "webhook"
	RawSourceTypeAPI     RawSourceType = "api"
)

type RawSource struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	SourceType     RawSourceType
	SourceID       string
	StorageURI     string
	Checksum       string
	SizeBytes      int64
	ContentType    string
	ReceivedAt     time.Time
}

type ImportSourceType string

const (
	ImportSourceTypeProviderReport  ImportSourceType = "provider_report"
	ImportSourceTypeBankStatement   ImportSourceType = "bank_statement"
	ImportSourceTypeExpectedPayment ImportSourceType = "expected_payment"
)

type ImportStatus string

const (
	ImportStatusReceived            ImportStatus = "received"
	ImportStatusParsing             ImportStatus = "parsing"
	ImportStatusValidating          ImportStatus = "validating"
	ImportStatusCompleted           ImportStatus = "completed"
	ImportStatusCompletedWithErrors ImportStatus = "completed_with_errors"
	ImportStatusFailed              ImportStatus = "failed"
)

type ImportBatch struct {
	ID                 uuid.UUID
	OrganizationID     uuid.UUID
	SourceType         ImportSourceType
	ProviderAccountID  *uuid.UUID
	BankAccountID      *uuid.UUID
	Filename           string
	Checksum           string
	Status             ImportStatus
	TotalRows          int
	ValidRows          int
	InvalidRows        int
	SupersedesImportID *uuid.UUID
	RawSourceID        uuid.UUID
	ReceivedAt         time.Time
	CompletedAt        *time.Time
}

type ImportRowError struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ImportBatchID  uuid.UUID
	RowNumber      int
	Field          string
	RawValue       string
	ErrorCode      string
	ErrorMessage   string
	RowHash        string
}

type OutboxStatus string

const (
	OutboxStatusPending   OutboxStatus = "pending"
	OutboxStatusPublished OutboxStatus = "published"
	OutboxStatusFailed    OutboxStatus = "failed"
)

type OutboxEvent struct {
	ID            uuid.UUID
	AggregateType string
	AggregateID   uuid.UUID
	EventType     string
	Payload       json.RawMessage
	Status        OutboxStatus
	CreatedAt     time.Time
	PublishedAt   *time.Time
	RetryCount    int
}
