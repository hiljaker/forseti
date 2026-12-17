package domain

import (
	"testing"
	"time"
)

func TestPeriodRangeUTC(t *testing.T) {
	period := Period{
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
	}
	start, end := PeriodRangeUTC(period)
	wantStart := time.Date(2025, 12, 31, 17, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, 1, 31, 17, 0, 0, 0, time.UTC)
	if !start.Equal(wantStart) || !end.Equal(wantEnd) {
		t.Errorf("range = %s..%s, want %s..%s", start, end, wantStart, wantEnd)
	}
}
