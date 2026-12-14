package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// ReserveMovementType adalah pergerakan ledger reserve. Hold menahan uang,
// release mengembalikannya ke saldo tersedia, application memakainya untuk
// menutup chargeback/refund, dan adjustment adalah koreksi manual.
type ReserveMovementType string

const (
	ReserveMovementHold        ReserveMovementType = "hold"
	ReserveMovementRelease     ReserveMovementType = "release"
	ReserveMovementApplication ReserveMovementType = "application"
	ReserveMovementAdjustment  ReserveMovementType = "adjustment"
)

type ReserveMovementStatus string

const (
	ReserveMovementStatusPending  ReserveMovementStatus = "pending"
	ReserveMovementStatusSettled  ReserveMovementStatus = "settled"
	ReserveMovementStatusReversed ReserveMovementStatus = "reversed"
)

// ReserveMovement adalah satu baris ledger reserve. Amount selalu positif;
// direction mengikuti arus kas sisi saldo tersedia.
type ReserveMovement struct {
	ID                     uuid.UUID
	OrganizationID         uuid.UUID
	ProviderAccountID      uuid.UUID
	ReservePolicyID        uuid.UUID
	MovementType           ReserveMovementType
	Direction              FinancialDirection
	AmountMinor            int64
	Currency               string
	EffectiveDate          time.Time
	ReleaseEligibleAt      *time.Time
	Status                 ReserveMovementStatus
	PayoutID               *uuid.UUID
	FinancialEntryID       uuid.UUID
	SourceFinancialEntryID *uuid.UUID
	SourceMovementID       *uuid.UUID
	SourceKey              string
	ActorType              AuditActorType
	ActorID                *uuid.UUID
	Evidence               json.RawMessage
	CreatedAt              time.Time
}

// ReserveBalance adalah saldo reserve kumulatif per provider account dan
// currency sampai tanggal tertentu. AdjustmentsMinor sudah bertanda: positif
// menambah reserve, negatif mengurangi reserve.
type ReserveBalance struct {
	ProviderAccountID uuid.UUID
	Currency          string
	HoldsMinor        int64
	ReleasesMinor     int64
	ApplicationsMinor int64
	AdjustmentsMinor  int64
	BalanceMinor      int64
	CarryForwardMinor int64
}

// ReserveMovementEntryType memetakan tipe movement ke tipe financial entry.
func ReserveMovementEntryType(movementType ReserveMovementType) (FinancialEntryType, bool) {
	switch movementType {
	case ReserveMovementHold:
		return FinancialEntryReserveHold, true
	case ReserveMovementRelease:
		return FinancialEntryReserveRelease, true
	case ReserveMovementApplication:
		return FinancialEntryReserveApplication, true
	case ReserveMovementAdjustment:
		return FinancialEntryReserveAdjustment, true
	default:
		return "", false
	}
}

// ReserveMovementDirectionValid melaporkan apakah arah movement sesuai tipe.
func ReserveMovementDirectionValid(movementType ReserveMovementType, direction FinancialDirection) bool {
	switch movementType {
	case ReserveMovementHold:
		return direction == FinancialDirectionOut
	case ReserveMovementRelease, ReserveMovementApplication:
		return direction == FinancialDirectionIn
	case ReserveMovementAdjustment:
		return direction == FinancialDirectionIn || direction == FinancialDirectionOut
	default:
		return false
	}
}
