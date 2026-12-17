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
	ID                   uuid.UUID
	OrganizationID       uuid.UUID
	Layer                ExceptionLayer
	Type                 string
	ReasonCode           string
	Severity             ExceptionSeverity
	Status               ExceptionStatus
	EntityType           string
	EntityID             uuid.UUID
	AmountMinor          *int64
	Currency             string
	AssigneeID           *uuid.UUID
	RunID                *uuid.UUID
	OpenedAt             time.Time
	DueAt                *time.Time
	ResolvedAt           *time.Time
	ClosedAt             *time.Time
	ResolutionType       *string
	ResolutionNote       *string
	ResolutionReasonCode *string
	ResolutionEvidence   json.RawMessage
	Evidence             json.RawMessage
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

type ExceptionAgingBucket string

const (
	ExceptionAgingBucket0To1  ExceptionAgingBucket = "0-1d"
	ExceptionAgingBucket1To3  ExceptionAgingBucket = "1-3d"
	ExceptionAgingBucket3To7  ExceptionAgingBucket = "3-7d"
	ExceptionAgingBucketOver7 ExceptionAgingBucket = ">7d"
)

// ExceptionAge menghitung umur exception sampai resolved/closed, atau sampai
// now bila exception masih aktif.
func ExceptionAge(exception ExceptionCase, now time.Time) time.Duration {
	end := now
	switch {
	case exception.ResolvedAt != nil:
		end = *exception.ResolvedAt
	case exception.ClosedAt != nil:
		end = *exception.ClosedAt
	}
	if exception.OpenedAt.IsZero() || end.Before(exception.OpenedAt) {
		return 0
	}
	return end.Sub(exception.OpenedAt)
}

// ExceptionAgingBucketFor memetakan umur ke bucket 0-1/1-3/3-7/>7 hari.
// Batas atas tiap bucket inklusif sesuai label.
func ExceptionAgingBucketFor(age time.Duration) ExceptionAgingBucket {
	if age < 0 {
		age = 0
	}
	switch {
	case age <= 24*time.Hour:
		return ExceptionAgingBucket0To1
	case age <= 3*24*time.Hour:
		return ExceptionAgingBucket1To3
	case age <= 7*24*time.Hour:
		return ExceptionAgingBucket3To7
	default:
		return ExceptionAgingBucketOver7
	}
}

// ExceptionIsOverdue melaporkan apakah SLA exception sudah terlewati.
// Exception terminal dinilai terhadap waktu penyelesaiannya.
func ExceptionIsOverdue(exception ExceptionCase, now time.Time) bool {
	if exception.DueAt == nil {
		return false
	}
	end := now
	switch {
	case exception.ResolvedAt != nil:
		end = *exception.ResolvedAt
	case exception.ClosedAt != nil:
		end = *exception.ClosedAt
	}
	return end.After(*exception.DueAt)
}

// ExceptionIsEscalated menandai exception aktif yang melewati SLA atau
// critical. Exception resolved/closed tidak lagi dieskalasi.
func ExceptionIsEscalated(exception ExceptionCase, now time.Time) bool {
	if exception.Status == ExceptionStatusResolved || exception.Status == ExceptionStatusClosed {
		return false
	}
	return ExceptionIsOverdue(exception, now) || exception.Severity == ExceptionSeverityCritical
}
