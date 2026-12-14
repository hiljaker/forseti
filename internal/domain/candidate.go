package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type CandidateEntityType string

const (
	CandidateEntityExpectedPayment     CandidateEntityType = "expected_payment"
	CandidateEntityProviderTransaction CandidateEntityType = "provider_transaction"
	CandidateEntityPayout              CandidateEntityType = "payout"
	CandidateEntityBankEntry           CandidateEntityType = "bank_entry"
)

type CandidateStatus string

const (
	CandidateStatusOpen     CandidateStatus = "open"
	CandidateStatusAccepted CandidateStatus = "accepted"
	CandidateStatusRejected CandidateStatus = "rejected"
	CandidateStatusExpired  CandidateStatus = "expired"
)

type CandidateMatch struct {
	ID                 uuid.UUID
	OrganizationID     uuid.UUID
	RunID              uuid.UUID
	Layer              RuleLayer
	LeftEntityType     CandidateEntityType
	LeftEntityID       uuid.UUID
	RightEntityType    CandidateEntityType
	RightEntityID      uuid.UUID
	Score              float64
	Evidence           json.RawMessage
	RuleID             *uuid.UUID
	RuleVersion        *int
	ResultMatchGroupID *uuid.UUID
	ResultAllocationID *uuid.UUID
	Status             CandidateStatus
	CreatedAt          time.Time
}
