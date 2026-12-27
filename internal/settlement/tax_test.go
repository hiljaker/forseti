package settlement

import (
	"testing"

	"github.com/hiljaker/forsetti/internal/domain"
)

func TestCalculateTaxesVATAndPPh(t *testing.T) {
	schedule := domain.FeeSchedule{
		VATRate:          domain.Rate("0.1100"),
		WithholdingRate:  domain.Rate("0.0000"),
		WithholdingBasis: domain.WithholdingBasisGross,
	}
	result, err := CalculateTaxes(schedule, 1_000_000, 25_000)
	if err != nil {
		t.Fatalf("CalculateTaxes() error = %v", err)
	}
	if result.VATMinor != 2_750 || result.PPhMinor != 0 {
		t.Errorf("result = %+v", result)
	}

	schedule.WithholdingRate = domain.Rate("0.0200")
	result, err = CalculateTaxes(schedule, 1_000_000, 25_000)
	if err != nil {
		t.Fatalf("CalculateTaxes(pph gross) error = %v", err)
	}
	if result.PPhMinor != 20_000 {
		t.Errorf("PPh gross = %d, want 20000", result.PPhMinor)
	}

	schedule.WithholdingBasis = domain.WithholdingBasisFee
	result, err = CalculateTaxes(schedule, 1_000_000, 25_000)
	if err != nil {
		t.Fatalf("CalculateTaxes(pph fee) error = %v", err)
	}
	if result.PPhMinor != 500 {
		t.Errorf("PPh fee = %d, want 500", result.PPhMinor)
	}
}

func TestRoundingAdjustmentFor(t *testing.T) {
	amount, direction, applied, err := RoundingAdjustmentFor(972_250, 972_250)
	if err != nil {
		t.Fatalf("RoundingAdjustmentFor() error = %v", err)
	}
	if applied || amount != 0 || direction != "" {
		t.Errorf("zero adjustment = %d %q %v", amount, direction, applied)
	}
	amount, direction, applied, err = RoundingAdjustmentFor(972_250, 972_251)
	if err != nil {
		t.Fatalf("RoundingAdjustmentFor(positive) error = %v", err)
	}
	if !applied || amount != 1 || direction != domain.FinancialDirectionIn {
		t.Errorf("positive adjustment = %d %q %v", amount, direction, applied)
	}
	amount, direction, applied, err = RoundingAdjustmentFor(972_250, 972_249)
	if err != nil {
		t.Fatalf("RoundingAdjustmentFor(negative) error = %v", err)
	}
	if !applied || amount != 1 || direction != domain.FinancialDirectionOut {
		t.Errorf("negative adjustment = %d %q %v", amount, direction, applied)
	}
}
