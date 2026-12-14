package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type SettlementBatchStatus string

const (
	SettlementBatchStatusOpen     SettlementBatchStatus = "open"
	SettlementBatchStatusSettled  SettlementBatchStatus = "settled"
	SettlementBatchStatusReversed SettlementBatchStatus = "reversed"
)

type SettlementLineType string

const (
	SettlementLinePaymentCredit      SettlementLineType = "payment_credit"
	SettlementLineFeeDebit           SettlementLineType = "fee_debit"
	SettlementLineTaxDebit           SettlementLineType = "tax_debit"
	SettlementLineAdjustment         SettlementLineType = "adjustment"
	SettlementLineRoundingAdjustment SettlementLineType = "rounding_adjustment"
)

type SettlementBatch struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	ProviderAccountID uuid.UUID
	BatchRef          *string
	PeriodStart       time.Time
	PeriodEnd         time.Time
	Currency          string
	GrossMinor        int64
	FeeMinor          int64
	TaxMinor          int64
	NetMinor          int64
	CarryForwardMinor int64
	Status            SettlementBatchStatus
	OccurredAt        time.Time
	CreatedAt         time.Time
}

type SettlementLine struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	SettlementBatchID uuid.UUID
	FinancialEntryID  uuid.UUID
	AmountMinor       int64
	Type              SettlementLineType
	Direction         FinancialDirection
	CreatedAt         time.Time
}

type SettlementBatchDetail struct {
	Batch SettlementBatch
	Lines []SettlementLine
}

type SettlementBatchVariance struct {
	BatchID      uuid.UUID       `json:"batch_id"`
	GrossMinor   int64           `json:"gross_minor"`
	FeeMinor     int64           `json:"fee_minor"`
	TaxMinor     int64           `json:"tax_minor"`
	NetMinor     int64           `json:"net_minor"`
	LineEvidence json.RawMessage `json:"line_evidence"`
}
