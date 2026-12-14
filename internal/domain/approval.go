package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ApprovalEntityType string

const (
	ApprovalEntityException    ApprovalEntityType = "exception"
	ApprovalEntityManualMatch  ApprovalEntityType = "manual_match"
	ApprovalEntityPeriodReopen ApprovalEntityType = "period_reopen"
)

type ApprovalStatus string

const (
	ApprovalStatusPending  ApprovalStatus = "pending"
	ApprovalStatusApproved ApprovalStatus = "approved"
	ApprovalStatusRejected ApprovalStatus = "rejected"
)

type Approval struct {
	ID              uuid.UUID
	OrganizationID  uuid.UUID
	EntityType      ApprovalEntityType
	EntityID        uuid.UUID
	RequestedByType AuditActorType
	RequestedBy     *uuid.UUID
	ApprovedByType  *AuditActorType
	ApprovedBy      *uuid.UUID
	Payload         json.RawMessage
	Status          ApprovalStatus
	Note            string
	CreatedAt       time.Time
	DecidedAt       *time.Time
}
