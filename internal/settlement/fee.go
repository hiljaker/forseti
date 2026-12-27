package settlement

import (
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/hiljaker/forsetti/internal/domain"
)

var (
	ErrInvalidFeeInput = errors.New("settlement: invalid fee input")
	ErrFeeOverflow     = errors.New("settlement: fee amount overflow")
)

type FeeCalculation struct {
	GrossMinor         int64
	PercentageFeeMinor int64
	FixedFeeMinor      int64
	FeeMinor           int64
}

// CalculateFee menghitung fee percentage + fixed dari gross payment. Persentase
// memakai rate 4 desimal dan pembulatan half-up ke rupiah bulat.
func CalculateFee(schedule domain.FeeSchedule, grossMinor int64) (FeeCalculation, error) {
	if grossMinor <= 0 {
		return FeeCalculation{}, fmt.Errorf("%w: gross must be positive", ErrInvalidFeeInput)
	}
	if schedule.FixedFeeMinor < 0 {
		return FeeCalculation{}, fmt.Errorf("%w: fixed fee must not be negative", ErrInvalidFeeInput)
	}
	numerator, err := rateNumerator(schedule.Percentage)
	if err != nil {
		return FeeCalculation{}, err
	}
	percentageFee, err := roundHalfUpRatio(grossMinor, numerator, 10_000)
	if err != nil {
		return FeeCalculation{}, err
	}
	fee, err := checkedAdd(percentageFee, schedule.FixedFeeMinor)
	if err != nil {
		return FeeCalculation{}, ErrFeeOverflow
	}
	return FeeCalculation{
		GrossMinor:         grossMinor,
		PercentageFeeMinor: percentageFee,
		FixedFeeMinor:      schedule.FixedFeeMinor,
		FeeMinor:           fee,
	}, nil
}

// FeeVariance mengembalikan actual-expected dan apakah selisih melebihi
// tolerance. Nilai variance bertanda; discrepancy hanya jika absolut > tolerance.
func FeeVariance(expectedMinor, actualMinor, toleranceMinor int64) (int64, bool, error) {
	if expectedMinor < 0 || actualMinor < 0 || toleranceMinor < 0 {
		return 0, false, fmt.Errorf("%w: amounts must not be negative", ErrInvalidFeeInput)
	}
	diff := new(big.Int).Sub(big.NewInt(actualMinor), big.NewInt(expectedMinor))
	absolute := new(big.Int).Abs(new(big.Int).Set(diff))
	if !absolute.IsInt64() {
		return 0, false, ErrFeeOverflow
	}
	if !diff.IsInt64() {
		return 0, false, ErrFeeOverflow
	}
	return diff.Int64(), absolute.Int64() > toleranceMinor, nil
}

func rateNumerator(rate domain.Rate) (int64, error) {
	if !rate.Valid() {
		return 0, fmt.Errorf("%w: invalid rate %q", ErrInvalidFeeInput, rate)
	}
	parts := strings.Split(rate.String(), ".")
	if len(parts) != 2 {
		return 0, fmt.Errorf("%w: invalid rate %q", ErrInvalidFeeInput, rate)
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid rate %q", ErrInvalidFeeInput, rate)
	}
	fraction, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: invalid rate %q", ErrInvalidFeeInput, rate)
	}
	return whole*10_000 + fraction, nil
}

func roundHalfUpRatio(value, numerator, denominator int64) (int64, error) {
	if value < 0 || numerator < 0 || denominator <= 0 {
		return 0, fmt.Errorf("%w: invalid ratio", ErrInvalidFeeInput)
	}
	product := new(big.Int).Mul(big.NewInt(value), big.NewInt(numerator))
	product.Add(product, big.NewInt(denominator/2))
	product.Quo(product, big.NewInt(denominator))
	if !product.IsInt64() {
		return 0, ErrFeeOverflow
	}
	return product.Int64(), nil
}
