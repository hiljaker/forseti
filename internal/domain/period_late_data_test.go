package domain

import (
	"testing"
	"time"
)

func TestEvaluateLateDataMateriality(t *testing.T) {
	policy := LateDataMaterialityPolicy{AmountMinor: 10_000_000, PercentBps: 100, RecordCount: 10}
	tests := []struct {
		name       string
		amount     int64
		records    int
		gross      int64
		wantType   string
		wantAmount bool
		wantPct    bool
		wantRecord bool
	}{
		{name: "below all thresholds", amount: 100_000, records: 1, gross: 50_000_000, wantType: "none"},
		{name: "amount exactly threshold", amount: 10_000_000, records: 1, gross: 0, wantType: "amount", wantAmount: true},
		{name: "percent exactly threshold", amount: 500_000, records: 1, gross: 50_000_000, wantType: "percent", wantPct: true},
		{name: "percent below threshold", amount: 499_999, records: 1, gross: 50_000_000, wantType: "none"},
		{name: "record exactly threshold", amount: 1, records: 10, gross: 0, wantType: "record", wantRecord: true},
		{name: "record below threshold", amount: 1, records: 9, gross: 0, wantType: "none"},
		{name: "zero gross ignores percent", amount: 1_000_000, records: 1, gross: 0, wantType: "none"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := EvaluateLateDataMateriality(test.amount, test.records, test.gross, policy)
			if got.AmountThresholdMet != test.wantAmount || got.PercentThresholdMet != test.wantPct || got.RecordThresholdMet != test.wantRecord {
				t.Errorf("materiality = %+v", got)
			}
			wantMaterial := test.wantType != "none"
			if got.Material != wantMaterial {
				t.Errorf("material = %v, want %v", got.Material, wantMaterial)
			}
		})
	}
}

func TestPeriodDatesForAdjustment(t *testing.T) {
	period := Period{
		StartDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
	}
	if !PeriodContainsDate(period, time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)) {
		t.Error("Feb 15 should be inside period")
	}
	if PeriodContainsDate(period, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)) {
		t.Error("Mar 1 should be outside period")
	}
	inside := time.Date(2026, 2, 10, 18, 0, 0, 0, time.UTC) // Feb 11 01:00 GMT+7
	if got := PeriodAdjustmentDate(period, inside); !got.Equal(time.Date(2026, 2, 11, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("adjustment date inside = %s", got)
	}
	outside := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	if got := PeriodAdjustmentDate(period, outside); !got.Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("adjustment date outside = %s", got)
	}
}
