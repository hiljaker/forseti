package settlement_test

import (
	"errors"
	"testing"
	"time"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/settlement"
)

func TestCalculateReserveHoldGross(t *testing.T) {
	policy := domain.ReservePolicy{Basis: domain.ReserveBasisGross, Rate: domain.Rate("0.0500")}
	result, err := settlement.CalculateReserveHold(policy, 1_000_000, 972_250)
	if err != nil {
		t.Fatalf("CalculateReserveHold() error = %v", err)
	}
	if result.HoldMinor != 50_000 {
		t.Errorf("hold = %d, want 50000", result.HoldMinor)
	}
	if result.BasisMinor != 1_000_000 {
		t.Errorf("basis = %d, want 1000000", result.BasisMinor)
	}
}

func TestCalculateReserveHoldNet(t *testing.T) {
	policy := domain.ReservePolicy{Basis: domain.ReserveBasisNet, Rate: domain.Rate("0.0500")}
	result, err := settlement.CalculateReserveHold(policy, 1_000_000, 972_250)
	if err != nil {
		t.Fatalf("CalculateReserveHold() error = %v", err)
	}
	if result.HoldMinor != 48_613 {
		t.Errorf("hold = %d, want 48613", result.HoldMinor)
	}
}

func TestCalculateReserveHoldNegativeNetIsZero(t *testing.T) {
	policy := domain.ReservePolicy{Basis: domain.ReserveBasisNet, Rate: domain.Rate("0.0500")}
	result, err := settlement.CalculateReserveHold(policy, 1_000_000, -10_000)
	if err != nil {
		t.Fatalf("CalculateReserveHold() error = %v", err)
	}
	if result.HoldMinor != 0 {
		t.Errorf("hold = %d, want 0", result.HoldMinor)
	}
}

func TestCalculateReserveHoldRejectsInvalidInput(t *testing.T) {
	cases := []domain.ReservePolicy{
		{Basis: domain.ReserveBasisGross, Rate: domain.Rate("1.5000")},
		{Basis: domain.ReserveBasis("unknown"), Rate: domain.Rate("0.0500")},
	}
	for _, policy := range cases {
		if _, err := settlement.CalculateReserveHold(policy, 1_000_000, 1_000_000); !errors.Is(err, settlement.ErrInvalidReserveInput) {
			t.Errorf("CalculateReserveHold(%+v) error = %v, want ErrInvalidReserveInput", policy, err)
		}
	}
	if _, err := settlement.CalculateReserveHold(domain.ReservePolicy{Basis: domain.ReserveBasisGross, Rate: domain.Rate("0.0500")}, 0, 0); !errors.Is(err, settlement.ErrInvalidReserveInput) {
		t.Errorf("zero gross error = %v, want ErrInvalidReserveInput", err)
	}
}

func TestReserveReleaseEligibleDate(t *testing.T) {
	effective := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	eligible, err := settlement.ReserveReleaseEligibleDate(effective, 90)
	if err != nil {
		t.Fatalf("ReserveReleaseEligibleDate() error = %v", err)
	}
	want := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	if !eligible.Equal(want) {
		t.Errorf("eligible = %s, want %s", eligible, want)
	}
}

func TestReserveReleaseDate(t *testing.T) {
	cases := []struct {
		name      string
		eligible  time.Time
		frequency domain.ReleaseFrequency
		want      time.Time
	}{
		{"daily", time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), domain.ReleaseFrequencyDaily, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		{"monthly first", time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), domain.ReleaseFrequencyMonthly, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
		{"monthly mid", time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), domain.ReleaseFrequencyMonthly, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)},
		{"weekly friday", time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC), domain.ReleaseFrequencyWeekly, time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC)},
		{"weekly monday", time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC), domain.ReleaseFrequencyWeekly, time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := settlement.ReserveReleaseDate(tc.eligible, tc.frequency)
			if err != nil {
				t.Fatalf("ReserveReleaseDate() error = %v", err)
			}
			if !got.Equal(tc.want) {
				t.Errorf("release date = %s, want %s", got, tc.want)
			}
		})
	}
	if _, err := settlement.ReserveReleaseDate(time.Now(), domain.ReleaseFrequency("hourly")); !errors.Is(err, settlement.ErrInvalidReserveInput) {
		t.Errorf("invalid frequency error = %v, want ErrInvalidReserveInput", err)
	}
}

func TestCalculatePayoutBeta(t *testing.T) {
	payout, err := settlement.CalculatePayout(settlement.PayoutInput{
		NetMinor:      972_250,
		HoldsMinor:    50_000,
		ReleasesMinor: 0,
	})
	if err != nil {
		t.Fatalf("CalculatePayout() error = %v", err)
	}
	if payout != 922_250 {
		t.Errorf("payout = %d, want 922250", payout)
	}
}

func TestCalculatePayoutReleaseReturnsHold(t *testing.T) {
	payout, err := settlement.CalculatePayout(settlement.PayoutInput{
		NetMinor:      972_250,
		HoldsMinor:    0,
		ReleasesMinor: 50_000,
	})
	if err != nil {
		t.Fatalf("CalculatePayout() error = %v", err)
	}
	if payout != 1_022_250 {
		t.Errorf("payout = %d, want 1022250", payout)
	}
}

func TestCalculatePayoutChargebackCoveredByReserve(t *testing.T) {
	withoutChargeback, err := settlement.CalculatePayout(settlement.PayoutInput{
		NetMinor:   972_250,
		HoldsMinor: 50_000,
	})
	if err != nil {
		t.Fatalf("CalculatePayout() error = %v", err)
	}
	withChargeback, err := settlement.CalculatePayout(settlement.PayoutInput{
		NetMinor:          952_250,
		HoldsMinor:        50_000,
		ApplicationsMinor: 20_000,
	})
	if err != nil {
		t.Fatalf("CalculatePayout() error = %v", err)
	}
	if withoutChargeback != withChargeback {
		t.Errorf("payout effect not zero: without=%d with=%d", withoutChargeback, withChargeback)
	}
}

func TestCalculatePayoutRejectsNegativeReserveTotals(t *testing.T) {
	if _, err := settlement.CalculatePayout(settlement.PayoutInput{HoldsMinor: -1}); !errors.Is(err, settlement.ErrInvalidReserveInput) {
		t.Errorf("error = %v, want ErrInvalidReserveInput", err)
	}
}
