package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ExceptionLayer string

const (
	ExceptionLayerPayment    ExceptionLayer = "payment"
	ExceptionLayerSettlement ExceptionLayer = "settlement"
	ExceptionLayerBank       ExceptionLayer = "bank"
)

type ExceptionSeverity string

const (
	ExceptionSeverityCritical ExceptionSeverity = "critical"
	ExceptionSeverityHigh     ExceptionSeverity = "high"
	ExceptionSeverityMedium   ExceptionSeverity = "medium"
	ExceptionSeverityLow      ExceptionSeverity = "low"
)

func (l ExceptionLayer) Valid() bool {
	switch l {
	case ExceptionLayerPayment, ExceptionLayerSettlement, ExceptionLayerBank:
		return true
	default:
		return false
	}
}

type ExceptionStatus string

const (
	ExceptionStatusOpen            ExceptionStatus = "open"
	ExceptionStatusAssigned        ExceptionStatus = "assigned"
	ExceptionStatusInReview        ExceptionStatus = "in_review"
	ExceptionStatusPendingApproval ExceptionStatus = "pending_approval"
	ExceptionStatusResolved        ExceptionStatus = "resolved"
	ExceptionStatusClosed          ExceptionStatus = "closed"
	ExceptionStatusReopened        ExceptionStatus = "reopened"
)

func (s ExceptionSeverity) Valid() bool {
	switch s {
	case ExceptionSeverityCritical, ExceptionSeverityHigh, ExceptionSeverityMedium, ExceptionSeverityLow:
		return true
	default:
		return false
	}
}

func (s ExceptionStatus) Valid() bool {
	switch s {
	case ExceptionStatusOpen,
		ExceptionStatusAssigned,
		ExceptionStatusInReview,
		ExceptionStatusPendingApproval,
		ExceptionStatusResolved,
		ExceptionStatusClosed,
		ExceptionStatusReopened:
		return true
	default:
		return false
	}
}

type ExceptionCase struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Layer          ExceptionLayer
	Type           string
	ReasonCode     string
	Severity       ExceptionSeverity
	Status         ExceptionStatus
	EntityType     string
	EntityID       uuid.UUID
	AmountMinor    *int64
	Currency       string
	AssigneeID     *uuid.UUID
	RunID          *uuid.UUID
	OpenedAt       time.Time
	DueAt          *time.Time
	ResolvedAt     *time.Time
	ClosedAt       *time.Time
	ResolutionType *string
	ResolutionNote *string
	Evidence       json.RawMessage
}

type ExceptionAction struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ExceptionID    uuid.UUID
	Action         string
	ActorType      AuditActorType
	ActorID        *uuid.UUID
	Note           string
	Before         json.RawMessage
	After          json.RawMessage
	CreatedAt      time.Time
}

// ExceptionStatusOpenForDedupe melaporkan apakah exception masih terbuka dan
// boleh mencegah pembuatan exception duplikat untuk reason + entity yang sama.
func ExceptionStatusOpenForDedupe(status ExceptionStatus) bool {
	switch status {
	case ExceptionStatusOpen,
		ExceptionStatusAssigned,
		ExceptionStatusInReview,
		ExceptionStatusPendingApproval,
		ExceptionStatusReopened:
		return true
	default:
		return false
	}
}
