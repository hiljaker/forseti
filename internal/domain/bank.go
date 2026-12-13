package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// BankDirection menunjukkan arah mutasi dari sudut pandang rekening bank.
type BankDirection string

const (
	BankDirectionIn  BankDirection = "in"
	BankDirectionOut BankDirection = "out"
)

// BankEntryType adalah tipe ledger bank-side.
type BankEntryType string

const (
	BankEntryTypeCredit           BankEntryType = "bank_credit"
	BankEntryTypeFeeDebit         BankEntryType = "bank_fee_debit"
	BankEntryTypeAdjustmentDebit  BankEntryType = "bank_adjustment_debit"
	BankEntryTypeAdjustmentCredit BankEntryType = "bank_adjustment_credit"
	BankEntryTypeReturnDebit      BankEntryType = "bank_return_debit"
)

type BankStatement struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	BankAccountID  uuid.UUID
	StatementRef   string
	PeriodStart    time.Time
	PeriodEnd      time.Time
	Checksum       string
	RawSourceID    uuid.UUID
	ImportBatchID  uuid.UUID
	Status         ImportStatus
	ImportedAt     time.Time
}

type BankStatementEntry struct {
	ID              uuid.UUID
	OrganizationID  uuid.UUID
	BankStatementID uuid.UUID
	RowNumber       int
	ValueDate       *time.Time
	BookingDate     *time.Time
	EffectiveDate   time.Time
	Direction       BankDirection
	AmountMinor     int64
	Currency        string
	Reference       string
	Description     string
	BalanceMinor    *int64
	RowHash         string
	RawSourceID     uuid.UUID
	ImportBatchID   uuid.UUID
	RawRowID        string
	Status          string
}

type BankEntry struct {
	ID               uuid.UUID
	OrganizationID   uuid.UUID
	BankAccountID    uuid.UUID
	StatementEntryID *uuid.UUID
	EntryType        BankEntryType
	Direction        BankDirection
	AmountMinor      int64
	Currency         string
	EffectiveDate    time.Time
	Reference        string
	RawSourceID      *uuid.UUID
	ImportBatchID    *uuid.UUID
	RawRowID         *string
	Provenance       json.RawMessage
	Status           string
	CreatedAt        time.Time
}
