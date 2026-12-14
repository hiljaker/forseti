package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type FinancialEntryType string

const (
	FinancialEntryPaymentCredit            FinancialEntryType = "payment_credit"
	FinancialEntryFeeDebit                 FinancialEntryType = "fee_debit"
	FinancialEntryTaxDebit                 FinancialEntryType = "tax_debit"
	FinancialEntryRefundDebit              FinancialEntryType = "refund_debit"
	FinancialEntryChargebackDebit          FinancialEntryType = "chargeback_debit"
	FinancialEntryChargebackReversalCredit FinancialEntryType = "chargeback_reversal_credit"
	FinancialEntryAdjustmentDebit          FinancialEntryType = "adjustment_debit"
	FinancialEntryAdjustmentCredit         FinancialEntryType = "adjustment_credit"
	FinancialEntryReserveHold              FinancialEntryType = "reserve_hold"
	FinancialEntryReserveRelease           FinancialEntryType = "reserve_release"
	FinancialEntryReserveApplication       FinancialEntryType = "reserve_application"
	FinancialEntryReserveAdjustment        FinancialEntryType = "reserve_adjustment"
	FinancialEntryPayoutDebit              FinancialEntryType = "payout_debit"
	FinancialEntryRoundingAdjustment       FinancialEntryType = "rounding_adjustment"
)

type FinancialDirection string

const (
	FinancialDirectionIn  FinancialDirection = "in"
	FinancialDirectionOut FinancialDirection = "out"
)

type FinancialEntrySource string

const (
	FinancialEntrySourceProvider FinancialEntrySource = "provider"
	FinancialEntrySourceReport   FinancialEntrySource = "report"
	FinancialEntrySourceManual   FinancialEntrySource = "manual"
)

type FinancialEntryStatus string

const (
	FinancialEntryStatusActive   FinancialEntryStatus = "active"
	FinancialEntryStatusReversed FinancialEntryStatus = "reversed"
)

type FinancialEntry struct {
	ID                    uuid.UUID
	OrganizationID        uuid.UUID
	ProviderAccountID     uuid.UUID
	ProviderTransactionID *uuid.UUID
	ModificationID        *uuid.UUID
	EntryType             FinancialEntryType
	Direction             FinancialDirection
	AmountMinor           int64
	Currency              string
	OccurredAt            time.Time
	EffectiveDate         time.Time
	Source                FinancialEntrySource
	Provenance            json.RawMessage
	Status                FinancialEntryStatus
	SourceKey             string
	CreatedAt             time.Time
}

// FinancialEntryDirectionValid melaporkan apakah arah entry sesuai tipe.
// Reserve dan rounding adjustment boleh dua arah karena merupakan koreksi.
func FinancialEntryDirectionValid(entryType FinancialEntryType, direction FinancialDirection) bool {
	if direction != FinancialDirectionIn && direction != FinancialDirectionOut {
		return false
	}
	switch entryType {
	case FinancialEntryPaymentCredit,
		FinancialEntryChargebackReversalCredit,
		FinancialEntryAdjustmentCredit,
		FinancialEntryReserveRelease,
		FinancialEntryReserveApplication:
		return direction == FinancialDirectionIn
	case FinancialEntryFeeDebit,
		FinancialEntryTaxDebit,
		FinancialEntryRefundDebit,
		FinancialEntryChargebackDebit,
		FinancialEntryAdjustmentDebit,
		FinancialEntryReserveHold,
		FinancialEntryPayoutDebit:
		return direction == FinancialDirectionOut
	case FinancialEntryReserveAdjustment, FinancialEntryRoundingAdjustment:
		return true
	default:
		return false
	}
}

// FinancialEntryAffectsNetSettlement melaporkan apakah entry masuk formula net
// settlement. Reserve dan payout mengubah komposisi payout, bukan net.
func FinancialEntryAffectsNetSettlement(entryType FinancialEntryType) bool {
	switch entryType {
	case FinancialEntryReserveHold,
		FinancialEntryReserveRelease,
		FinancialEntryReserveApplication,
		FinancialEntryReserveAdjustment,
		FinancialEntryPayoutDebit:
		return false
	default:
		return true
	}
}
