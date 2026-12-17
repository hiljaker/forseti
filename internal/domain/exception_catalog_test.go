package domain

import (
	"testing"
	"time"
)

func TestExceptionReasonCatalog(t *testing.T) {
	reasons := ExceptionReasons()
	if len(reasons) < 20 {
		t.Fatalf("catalog size = %d, want at least 20", len(reasons))
	}
	seen := make(map[string]bool, len(reasons))
	for _, reason := range reasons {
		if reason.Code == "" || reason.Type == "" || reason.Layer == "" || reason.DefaultSeverity == "" || reason.SLADays <= 0 {
			t.Errorf("incomplete reason = %+v", reason)
		}
		if seen[reason.Type] {
			t.Errorf("duplicate type %q", reason.Type)
		}
		seen[reason.Type] = true
		if _, ok := LookupExceptionReason(string(reason.Code)); !ok {
			t.Errorf("lookup failed for %s", reason.Code)
		}
	}
	if _, ok := LookupExceptionReason("missing_provider_record"); !ok {
		t.Error("lookup should be case-insensitive")
	}
}

func TestCalculateExceptionSeverity(t *testing.T) {
	reason, _ := LookupExceptionReason("FEE_DISCREPANCY")
	policy := ExceptionSeverityPolicy{CriticalAmountMinor: 10_000_000, HighAmountMinor: 1_000_000}
	if got := CalculateExceptionSeverity(reason, 5000, 0, policy); got != ExceptionSeverityMedium {
		t.Errorf("small amount severity = %s, want medium", got)
	}
	if got := CalculateExceptionSeverity(reason, 1_000_000, 0, policy); got != ExceptionSeverityHigh {
		t.Errorf("high amount severity = %s, want high", got)
	}
	if got := CalculateExceptionSeverity(reason, 10_000_000, 0, policy); got != ExceptionSeverityCritical {
		t.Errorf("critical amount severity = %s, want critical", got)
	}
	aged := CalculateExceptionSeverity(reason, 5000, 6*24*time.Hour, policy)
	if aged != ExceptionSeverityHigh {
		t.Errorf("aged severity = %s, want high", aged)
	}
}

func TestExceptionDueAtBusinessDays(t *testing.T) {
	opened := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC) // Friday
	due := ExceptionDueAt(opened, ExceptionSeverityCritical)
	want := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC) // Monday
	if !due.Equal(want) {
		t.Errorf("due = %s, want %s", due, want)
	}
	if got := ExceptionSLADays(ExceptionSeverityLow); got != 10 {
		t.Errorf("low SLA days = %d, want 10", got)
	}
}
