package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ExpectedPaymentStatus string

const (
	ExpectedPaymentStatusOpen          ExpectedPaymentStatus = "open"
	ExpectedPaymentStatusPartiallyPaid ExpectedPaymentStatus = "partially_paid"
	ExpectedPaymentStatusPaid          ExpectedPaymentStatus = "paid"
	ExpectedPaymentStatusOverpaid      ExpectedPaymentStatus = "overpaid"
	ExpectedPaymentStatusVoid          ExpectedPaymentStatus = "void"
)

type ReconciliationStatus string

const (
	ReconciliationStatusUnmatched        ReconciliationStatus = "unmatched"
	ReconciliationStatusPartiallyMatched ReconciliationStatus = "partially_matched"
	ReconciliationStatusMatched          ReconciliationStatus = "matched"
	ReconciliationStatusException        ReconciliationStatus = "exception"
)

type PaymentAttemptStatus string

const (
	PaymentAttemptStatusInitiated PaymentAttemptStatus = "initiated"
	PaymentAttemptStatusPending   PaymentAttemptStatus = "pending"
	PaymentAttemptStatusSucceeded PaymentAttemptStatus = "succeeded"
	PaymentAttemptStatusFailed    PaymentAttemptStatus = "failed"
	PaymentAttemptStatusCanceled  PaymentAttemptStatus = "canceled"
	PaymentAttemptStatusExpired   PaymentAttemptStatus = "expired"
)

type AuthorizationStatus string

const (
	AuthorizationStatusNotRequired         AuthorizationStatus = "not_required"
	AuthorizationStatusPending             AuthorizationStatus = "pending"
	AuthorizationStatusAuthorized          AuthorizationStatus = "authorized"
	AuthorizationStatusPartiallyAuthorized AuthorizationStatus = "partially_authorized"
	AuthorizationStatusFailed              AuthorizationStatus = "failed"
	AuthorizationStatusCanceled            AuthorizationStatus = "canceled"
	AuthorizationStatusExpired             AuthorizationStatus = "expired"
)

type CaptureStatus string

const (
	CaptureStatusNotCaptured       CaptureStatus = "not_captured"
	CaptureStatusPending           CaptureStatus = "pending"
	CaptureStatusPartiallyCaptured CaptureStatus = "partially_captured"
	CaptureStatusCaptured          CaptureStatus = "captured"
	CaptureStatusFailed            CaptureStatus = "failed"
	CaptureStatusReversed          CaptureStatus = "reversed"
)

type SettlementStatus string

const (
	SettlementStatusNotSettled SettlementStatus = "not_settled"
	SettlementStatusPending    SettlementStatus = "pending"
	SettlementStatusSettled    SettlementStatus = "settled"
	SettlementStatusReversed   SettlementStatus = "reversed"
)

type ProviderTransactionType string

const (
	ProviderTransactionTypePayment ProviderTransactionType = "payment"
)

type ModificationType string

const (
	ModificationTypeCapture    ModificationType = "capture"
	ModificationTypeRefund     ModificationType = "refund"
	ModificationTypeCancel     ModificationType = "cancel"
	ModificationTypeReversal   ModificationType = "reversal"
	ModificationTypeChargeback ModificationType = "chargeback"
)

type ModificationStatus string

const (
	ModificationStatusPending   ModificationStatus = "pending"
	ModificationStatusSucceeded ModificationStatus = "succeeded"
	ModificationStatusFailed    ModificationStatus = "failed"
	ModificationStatusReversed  ModificationStatus = "reversed"
)

type EventProcessingStatus string

const (
	EventProcessingStatusReceived    EventProcessingStatus = "received"
	EventProcessingStatusProcessed   EventProcessingStatus = "processed"
	EventProcessingStatusDuplicate   EventProcessingStatus = "duplicate"
	EventProcessingStatusFailed      EventProcessingStatus = "failed"
	EventProcessingStatusQuarantined EventProcessingStatus = "quarantined"
)

type AllocationStatus string

const (
	AllocationStatusPendingApproval AllocationStatus = "pending_approval"
	AllocationStatusActive          AllocationStatus = "active"
	AllocationStatusRejected        AllocationStatus = "rejected"
	AllocationStatusReversed        AllocationStatus = "reversed"
)

type ActorType string

const (
	ActorTypeUser   ActorType = "user"
	ActorTypeSystem ActorType = "system"
)

type ExpectedPayment struct {
	ID                     uuid.UUID
	OrganizationID         uuid.UUID
	ProviderAccountID      uuid.UUID
	MerchantOrderRef       *string
	MerchantInvoiceRef     *string
	MerchantExpectedRef    *string
	ExpectedAmountMinor    int64
	Currency               string
	Status                 ExpectedPaymentStatus
	ReconciliationStatus   ReconciliationStatus
	AmountAllocatedMinor   int64
	AmountUnallocatedMinor int64
	DueAt                  time.Time
	Version                int
	CreatedAt              time.Time
}

type PaymentAttempt struct {
	ID                   uuid.UUID
	OrganizationID       uuid.UUID
	ExpectedPaymentID    uuid.UUID
	AttemptRef           string
	ProviderIntentRef    *string
	PaymentMethod        string
	RequestedAmountMinor int64
	Currency             string
	Status               PaymentAttemptStatus
	RetryOfAttemptID     *uuid.UUID
	CreatedAt            time.Time
	CompletedAt          *time.Time
}

type ProviderTransaction struct {
	ID                          uuid.UUID
	OrganizationID              uuid.UUID
	ProviderAccountID           uuid.UUID
	PaymentAttemptID            *uuid.UUID
	ProviderTransactionID       string
	Type                        ProviderTransactionType
	AmountMinor                 int64
	Currency                    string
	StatusRaw                   string
	AuthorizationStatus         AuthorizationStatus
	CaptureStatus               CaptureStatus
	SettlementStatus            SettlementStatus
	ReconciliationStatus        ReconciliationStatus
	OccurredAt                  time.Time
	SettledAt                   *time.Time
	ParentProviderTransactionID *string
	RawSourceID                 *uuid.UUID
	RawRowID                    *string
	LastEventOccurredAt         *time.Time
	Version                     int
	CreatedAt                   time.Time
}

type Modification struct {
	ID                     uuid.UUID
	OrganizationID         uuid.UUID
	ProviderAccountID      uuid.UUID
	ProviderTransactionID  uuid.UUID
	ProviderModificationID string
	Type                   ModificationType
	AmountMinor            int64
	Currency               string
	Status                 ModificationStatus
	OccurredAt             time.Time
	OriginalReference      *string
	RawSourceID            *uuid.UUID
	CreatedAt              time.Time
}

type ProviderEvent struct {
	ID                    uuid.UUID
	OrganizationID        uuid.UUID
	ProviderAccountID     uuid.UUID
	ProviderEventID       *string
	EventType             string
	ProviderTransactionID *uuid.UUID
	Payload               json.RawMessage
	SignatureValid        bool
	OccurredAt            time.Time
	ReceivedAt            time.Time
	ProcessedAt           *time.Time
	ProcessingStatus      EventProcessingStatus
	ProcessingError       string
	DeliveryCount         int
	DedupKey              string
}

type Allocation struct {
	ID                    uuid.UUID
	OrganizationID        uuid.UUID
	ExpectedPaymentID     uuid.UUID
	ProviderTransactionID uuid.UUID
	MatchGroupID          *uuid.UUID
	AmountMinor           int64
	RuleID                *uuid.UUID
	RuleVersion           *int
	Evidence              json.RawMessage
	ActorType             ActorType
	ActorID               *uuid.UUID
	Status                AllocationStatus
	CreatedAt             time.Time
}
