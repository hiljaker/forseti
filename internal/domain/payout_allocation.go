package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type PayoutAllocationTargetType string

const (
	PayoutAllocationTargetTransaction PayoutAllocationTargetType = "provider_transaction"
	PayoutAllocationTargetBatch       PayoutAllocationTargetType = "settlement_batch"
)

type PayoutAllocationState string

const (
	PayoutAllocationStateActive   PayoutAllocationState = "active"
	PayoutAllocationStateReversed PayoutAllocationState = "reversed"
)

type PayoutAllocation struct {
	ID                    uuid.UUID
	OrganizationID        uuid.UUID
	PayoutID              uuid.UUID
	ProviderTransactionID *uuid.UUID
	SettlementBatchID     *uuid.UUID
	AmountMinor           int64
	RunID                 *uuid.UUID
	MatchGroupID          *uuid.UUID
	RuleID                *uuid.UUID
	RuleVersion           *int
	Evidence              json.RawMessage
	ActorType             ActorType
	ActorID               *uuid.UUID
	Status                PayoutAllocationState
	CreatedAt             time.Time
}

func (a PayoutAllocation) TargetType() (PayoutAllocationTargetType, bool) {
	switch {
	case a.ProviderTransactionID != nil && a.SettlementBatchID == nil:
		return PayoutAllocationTargetTransaction, true
	case a.SettlementBatchID != nil && a.ProviderTransactionID == nil:
		return PayoutAllocationTargetBatch, true
	default:
		return "", false
	}
}
