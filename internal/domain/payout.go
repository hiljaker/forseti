package domain

import (
	"time"

	"github.com/google/uuid"
)

// PayoutStatus mengikuti kamus status Domain A.12. Payout kembali ke bank
// memakai cabang returned; mismatch menandai selisih yang butuh tindakan.
type PayoutStatus string

const (
	PayoutStatusExpected           PayoutStatus = "expected"
	PayoutStatusInitiated          PayoutStatus = "initiated"
	PayoutStatusPaidOut            PayoutStatus = "paid_out"
	PayoutStatusAwaitingBankCredit PayoutStatus = "awaiting_bank_credit"
	PayoutStatusBankCredited       PayoutStatus = "bank_credited"
	PayoutStatusReturned           PayoutStatus = "returned"
	PayoutStatusMismatch           PayoutStatus = "mismatch"
)

// PayoutAllocationStatus menunjukkan seberapa banyak nominal payout yang sudah
// dialokasikan ke transaksi atau batch.
type PayoutAllocationStatus string

const (
	PayoutAllocationUnallocated        PayoutAllocationStatus = "unallocated"
	PayoutAllocationPartiallyAllocated PayoutAllocationStatus = "partially_allocated"
	PayoutAllocationAllocated          PayoutAllocationStatus = "allocated"
)

type Payout struct {
	ID                     uuid.UUID
	OrganizationID         uuid.UUID
	ProviderAccountID      uuid.UUID
	BankAccountID          uuid.UUID
	SettlementBatchID      *uuid.UUID
	FinancialEntryID       uuid.UUID
	PayoutRef              string
	AmountMinor            int64
	CarryForwardMinor      int64
	Currency               string
	Status                 PayoutStatus
	AllocationStatus       PayoutAllocationStatus
	PaidAt                 *time.Time
	AllocatedAmountMinor   int64
	UnallocatedAmountMinor int64
	RawSourceID            *uuid.UUID
	CreatedAt              time.Time
}

// PayoutStatusTransitionAllowed melaporkan apakah perpindahan status payout
// valid. Status yang sama dianggap idempotent.
func PayoutStatusTransitionAllowed(from, to PayoutStatus) bool {
	if from == to {
		return from != ""
	}
	switch from {
	case PayoutStatusExpected:
		return to == PayoutStatusInitiated || to == PayoutStatusMismatch
	case PayoutStatusInitiated:
		return to == PayoutStatusPaidOut || to == PayoutStatusMismatch
	case PayoutStatusPaidOut:
		return to == PayoutStatusAwaitingBankCredit ||
			to == PayoutStatusMismatch ||
			to == PayoutStatusReturned
	case PayoutStatusAwaitingBankCredit:
		return to == PayoutStatusBankCredited ||
			to == PayoutStatusMismatch ||
			to == PayoutStatusReturned
	case PayoutStatusBankCredited:
		return to == PayoutStatusReturned || to == PayoutStatusMismatch
	case PayoutStatusMismatch:
		return to == PayoutStatusAwaitingBankCredit || to == PayoutStatusReturned
	default:
		return false
	}
}
