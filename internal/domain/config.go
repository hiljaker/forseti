package domain

import (
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Rate adalah nilai desimal 0..1 dengan maksimal 4 angka di belakang koma.
// Nilai disimpan sebagai string kanonik (contoh "0.0250") agar tidak memakai
// floating point untuk konfigurasi finansial.
type Rate string

func ParseRate(raw string) (Rate, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", false
	}
	if strings.HasPrefix(value, "+") {
		value = strings.TrimPrefix(value, "+")
	}
	if strings.HasPrefix(value, "-") {
		return "", false
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || parts[0] == "" {
		return "", false
	}
	for _, char := range parts[0] {
		if char < '0' || char > '9' {
			return "", false
		}
	}
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
		for _, char := range fraction {
			if char < '0' || char > '9' {
				return "", false
			}
		}
	}
	if len(fraction) > 4 {
		return "", false
	}
	whole, err := strconv.ParseUint(parts[0], 10, 64)
	if err != nil || whole > 1 {
		return "", false
	}
	fraction += strings.Repeat("0", 4-len(fraction))
	if whole == 1 && fraction != "0000" {
		return "", false
	}
	return Rate(strconv.FormatUint(whole, 10) + "." + fraction), true
}

func (r Rate) Valid() bool {
	parsed, ok := ParseRate(string(r))
	return ok && parsed == r
}

func (r Rate) String() string {
	return string(r)
}

type ConfigStatus string

const (
	ConfigStatusActive   ConfigStatus = "active"
	ConfigStatusInactive ConfigStatus = "inactive"
)

type WithholdingBasis string

const (
	WithholdingBasisGross WithholdingBasis = "gross"
	WithholdingBasisFee   WithholdingBasis = "fee"
)

type FeeSchedule struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	ProviderAccountID uuid.UUID
	Version           int
	Percentage        Rate
	FixedFeeMinor     int64
	VATRate           Rate
	WithholdingRate   Rate
	WithholdingBasis  WithholdingBasis
	EffectiveFrom     time.Time
	EffectiveTo       *time.Time
	Status            ConfigStatus
	CreatedAt         time.Time
}

type ReserveBasis string

const (
	ReserveBasisGross ReserveBasis = "gross"
	ReserveBasisNet   ReserveBasis = "net"
)

type ReleaseFrequency string

const (
	ReleaseFrequencyDaily   ReleaseFrequency = "daily"
	ReleaseFrequencyWeekly  ReleaseFrequency = "weekly"
	ReleaseFrequencyMonthly ReleaseFrequency = "monthly"
)

type ReservePolicy struct {
	ID                   uuid.UUID
	OrganizationID       uuid.UUID
	ProviderAccountID    uuid.UUID
	Version              int
	Basis                ReserveBasis
	Rate                 Rate
	ReleaseDelayDays     int
	ReleaseFrequency     ReleaseFrequency
	MinimumBalanceMinor  int64
	AllowedNegativeMinor int64
	EarlyReleaseOnRefund bool
	EffectiveFrom        time.Time
	Status               ConfigStatus
	CreatedAt            time.Time
}
