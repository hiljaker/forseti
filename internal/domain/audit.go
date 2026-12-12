package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AuditActorType string

const (
	AuditActorUser   AuditActorType = "user"
	AuditActorSystem AuditActorType = "system"
)

type AuditEvent struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	ActorType      AuditActorType
	ActorID        *uuid.UUID
	Action         string
	EntityType     string
	EntityID       uuid.UUID
	Before         json.RawMessage
	After          json.RawMessage
	Reason         string
	RequestID      string
	CreatedAt      time.Time
}
