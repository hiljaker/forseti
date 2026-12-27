package settlement

import (
	"errors"
	"testing"

	"github.com/hiljaker/forsetti/internal/domain"
)

func feeSchedule(percentage string, fixed int64) domain.FeeSchedule {
	return domain.FeeSchedule{
		Percentage:    domain.Rate(percentage),
		FixedFeeMinor: fixed,
		FeeTiming:     domain.FeeTimingAtSettlement,
	}
}

func TestCalculateFee(t *testing.T) {
	result, err := CalculateFee(feeSchedule("0.0250", 0), 1_000_000)
	if err != nil {
		t.Fatalf("CalculateFee() error = %v", err)
	}
	if result.PercentageFeeMinor != 25_000 || result.FeeMinor != 25_000 {
		t.Errorf("result = %+v", result)
	}

	result, err = CalculateFee(feeSchedule("0.0250", 1_000), 1_000_000)
	if err != nil {
		t.Fatalf("CalculateFee(fixed) error = %v", err)
	}
	if result.FeeMinor != 26_000 {
		t.Errorf("fee = %d, want 26000", result.FeeMinor)
	}
}

func TestCalculateFeeHalfUp(t *testing.T) {
	result, err := CalculateFee(feeSchedule("0.0250", 0), 1_000_020)
	if err != nil {
		t.Fatalf("CalculateFee() error = %v", err)
	}
	if result.PercentageFeeMinor != 25_001 {
		t.Errorf("percentage fee = %d, want 25001", result.PercentageFeeMinor)
	}

	result, err = CalculateFee(feeSchedule("0.0250", 0), 1_000_001)
	if err != nil {
		t.Fatalf("CalculateFee() error = %v", err)
	}
	if result.PercentageFeeMinor != 25_000 {
		t.Errorf("percentage fee = %d, want 25000", result.PercentageFeeMinor)
	}
}

func TestFeeVariance(t *testing.T) {
	variance, discrepancy, err := FeeVariance(25_000, 27_500, 0)
	if err != nil {
		t.Fatalf("FeeVariance() error = %v", err)
	}
	if variance != 2_500 || !discrepancy {
		t.Errorf("variance = %d discrepancy=%v", variance, discrepancy)
	}
	variance, discrepancy, err = FeeVariance(25_000, 25_100, 100)
	if err != nil {
		t.Fatalf("FeeVariance(tolerance) error = %v", err)
	}
	if variance != 100 || discrepancy {
		t.Errorf("variance = %d discrepancy=%v", variance, discrepancy)
	}
	if _, _, err := FeeVariance(-1, 0, 0); !errors.Is(err, ErrInvalidFeeInput) {
		t.Errorf("negative input error = %v", err)
	}
}
