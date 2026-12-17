package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type PayoutCarryForwardSourceType string

const (
	PayoutCarryForwardSourceBatch   PayoutCarryForwardSourceType = "settlement_batch"
	PayoutCarryForwardSourceRequest PayoutCarryForwardSourceType = "payout_request"
	PayoutCarryForwardSourceReturn  PayoutCarryForwardSourceType = "payout_return"
	PayoutCarryForwardSourcePayout  PayoutCarryForwardSourceType = "payout"
	PayoutCarryForwardSourceManual  PayoutCarryForwardSourceType = "manual"
)

// PayoutCarryForward adalah movement signed. Positif berarti provider masih
// berutang kepada merchant dan menambah payout berikutnya; negatif berarti
// merchant berutang kepada provider dan mengurangi payout berikutnya.
type PayoutCarryForward struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	ProviderAccountID uuid.UUID
	Currency          string
	AmountMinor       int64
	SourceType        PayoutCarryForwardSourceType
	SourceRef         string
	Evidence          json.RawMessage
	ActorType         ActorType
	ActorID           *uuid.UUID
	CreatedAt         time.Time
}

type PayoutReturnStatus string

const (
	PayoutReturnStatusActive   PayoutReturnStatus = "active"
	PayoutReturnStatusReversed PayoutReturnStatus = "reversed"
)

type PayoutReturn struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	PayoutID       uuid.UUID
	BankEntryID    uuid.UUID
	AmountMinor    int64
	Currency       string
	EffectiveDate  time.Time
	Status         PayoutReturnStatus
	Evidence       json.RawMessage
	ActorType      ActorType
	ActorID        *uuid.UUID
	CreatedAt      time.Time
}
