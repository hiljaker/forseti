package settlement

import (
	"fmt"

	"github.com/hiljaker/forsetti/internal/domain"
)

type TaxCalculation struct {
	VATMinor      int64
	PPhMinor      int64
	PPhBasisMinor int64
}

// CalculateTaxes menghitung VAT dari fee dan PPh dari withholding basis.
// Keduanya dibulatkan half-up ke rupiah bulat dan dicatat sebagai entry
// terpisah oleh caller.
func CalculateTaxes(schedule domain.FeeSchedule, grossMinor, feeMinor int64) (TaxCalculation, error) {
	if grossMinor <= 0 || feeMinor < 0 {
		return TaxCalculation{}, fmt.Errorf("%w: gross must be positive", ErrInvalidFeeInput)
	}
	vatNumerator, err := rateNumerator(schedule.VATRate)
	if err != nil {
		return TaxCalculation{}, err
	}
	vat, err := roundHalfUpRatio(feeMinor, vatNumerator, 10_000)
	if err != nil {
		return TaxCalculation{}, err
	}

	pphNumerator, err := rateNumerator(schedule.WithholdingRate)
	if err != nil {
		return TaxCalculation{}, err
	}
	var basis int64
	switch schedule.WithholdingBasis {
	case domain.WithholdingBasisGross, "":
		basis = grossMinor
	case domain.WithholdingBasisFee:
		basis = feeMinor
	default:
		return TaxCalculation{}, fmt.Errorf("%w: invalid withholding basis", ErrInvalidFeeInput)
	}
	pph, err := roundHalfUpRatio(basis, pphNumerator, 10_000)
	if err != nil {
		return TaxCalculation{}, err
	}
	return TaxCalculation{VATMinor: vat, PPhMinor: pph, PPhBasisMinor: basis}, nil
}

// RoundingAdjustmentFor menghitung selisih antara net yang dilaporkan dan net
// hasil komponen. Nilai positif berarti butuh entry in, negatif butuh entry out.
func RoundingAdjustmentFor(computedNetMinor, reportedNetMinor int64) (int64, domain.FinancialDirection, bool, error) {
	diff := reportedNetMinor - computedNetMinor
	if diff == 0 {
		return 0, "", false, nil
	}
	if diff > 0 {
		return diff, domain.FinancialDirectionIn, true, nil
	}
	return -diff, domain.FinancialDirectionOut, true, nil
}
