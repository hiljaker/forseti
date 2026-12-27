package settlement

import (
	"errors"
	"fmt"
	"time"

	"github.com/hiljaker/forsetti/internal/domain"
)

var (
	ErrInvalidReserveInput = errors.New("settlement: invalid reserve input")
	ErrReserveOverflow     = errors.New("settlement: reserve amount overflow")
)

type ReserveHoldCalculation struct {
	Basis      domain.ReserveBasis
	BasisMinor int64
	Rate       domain.Rate
	HoldMinor  int64
}

// CalculateReserveHold menghitung hold dari basis policy. Basis net boleh
// negatif karena fee dapat melebihi gross; dalam kondisi itu hold menjadi nol.
func CalculateReserveHold(policy domain.ReservePolicy, grossMinor, netMinor int64) (ReserveHoldCalculation, error) {
	if grossMinor <= 0 {
		return ReserveHoldCalculation{}, fmt.Errorf("%w: gross must be positive", ErrInvalidReserveInput)
	}
	if !policy.Rate.Valid() {
		return ReserveHoldCalculation{}, fmt.Errorf("%w: invalid rate %q", ErrInvalidReserveInput, policy.Rate)
	}
	basisMinor := netMinor
	if policy.Basis == domain.ReserveBasisGross {
		basisMinor = grossMinor
	}
	switch policy.Basis {
	case domain.ReserveBasisGross, domain.ReserveBasisNet:
	default:
		return ReserveHoldCalculation{}, fmt.Errorf("%w: invalid basis %q", ErrInvalidReserveInput, policy.Basis)
	}
	result := ReserveHoldCalculation{
		Basis:      policy.Basis,
		BasisMinor: basisMinor,
		Rate:       policy.Rate,
	}
	if basisMinor <= 0 {
		return result, nil
	}
	numerator, err := rateNumerator(policy.Rate)
	if err != nil {
		return ReserveHoldCalculation{}, fmt.Errorf("%w: %v", ErrInvalidReserveInput, err)
	}
	hold, err := roundHalfUpRatio(basisMinor, numerator, 10_000)
	if err != nil {
		return ReserveHoldCalculation{}, ErrReserveOverflow
	}
	result.HoldMinor = hold
	return result, nil
}

// ReserveReleaseEligibleDate menambahkan release delay ke effective date.
func ReserveReleaseEligibleDate(effectiveDate time.Time, releaseDelayDays int) (time.Time, error) {
	if releaseDelayDays < 0 {
		return time.Time{}, fmt.Errorf("%w: release delay must not be negative", ErrInvalidReserveInput)
	}
	return dateOnly(effectiveDate).AddDate(0, 0, releaseDelayDays), nil
}

// ReserveReleaseDate mengembalikan boundary release pertama pada atau setelah
// tanggal eligible. Monthly berarti tanggal 1 bulan berikutnya bila eligible
// bukan tanggal 1, weekly berarti Senin berikutnya, daily berarti hari itu.
func ReserveReleaseDate(eligible time.Time, frequency domain.ReleaseFrequency) (time.Time, error) {
	date := dateOnly(eligible)
	switch frequency {
	case domain.ReleaseFrequencyDaily:
		return date, nil
	case domain.ReleaseFrequencyWeekly:
		offset := (8 - int(date.Weekday())) % 7
		return date.AddDate(0, 0, offset), nil
	case domain.ReleaseFrequencyMonthly:
		if date.Day() == 1 {
			return date, nil
		}
		return time.Date(date.Year(), date.Month()+1, 1, 0, 0, 0, 0, time.UTC), nil
	default:
		return time.Time{}, fmt.Errorf("%w: invalid release frequency %q", ErrInvalidReserveInput, frequency)
	}
}

type PayoutInput struct {
	NetMinor          int64
	HoldsMinor        int64
	ReleasesMinor     int64
	ApplicationsMinor int64
	CarryForwardMinor int64
}

// CalculatePayout menerapkan formula payout Domain A.A.5. Holds, releases, dan
// applications adalah total movement pada periode payout, bukan saldo kumulatif.
func CalculatePayout(input PayoutInput) (int64, error) {
	if input.HoldsMinor < 0 || input.ReleasesMinor < 0 || input.ApplicationsMinor < 0 {
		return 0, fmt.Errorf("%w: reserve totals must not be negative", ErrInvalidReserveInput)
	}
	payout, err := checkedSub(input.NetMinor, input.HoldsMinor)
	if err != nil {
		return 0, ErrReserveOverflow
	}
	payout, err = checkedAdd(payout, input.ReleasesMinor)
	if err != nil {
		return 0, ErrReserveOverflow
	}
	payout, err = checkedAdd(payout, input.ApplicationsMinor)
	if err != nil {
		return 0, ErrReserveOverflow
	}
	payout, err = checkedAdd(payout, input.CarryForwardMinor)
	if err != nil {
		return 0, ErrReserveOverflow
	}
	return payout, nil
}
