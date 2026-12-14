package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type BankMatchStatus string

const (
	BankMatchStatusActive   BankMatchStatus = "active"
	BankMatchStatusReversed BankMatchStatus = "reversed"
)

type BankMatch struct {
	ID               uuid.UUID
	OrganizationID   uuid.UUID
	BankEntryID      uuid.UUID
	FinancialEntryID *uuid.UUID
	PayoutID         *uuid.UUID
	AmountMinor      int64
	RunID            *uuid.UUID
	MatchGroupID     *uuid.UUID
	RuleID           *uuid.UUID
	RuleVersion      *int
	ActorType        ActorType
	ActorID          *uuid.UUID
	Status           BankMatchStatus
	Evidence         json.RawMessage
	CreatedAt        time.Time
}
