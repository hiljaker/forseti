package domain

import "testing"

func TestExceptionResolutionType(t *testing.T) {
	for _, value := range []string{
		"auto_matched",
		"manual_match",
		"accept_variance",
		"refund",
		"write_off",
		"adjustment",
		"no_action",
		"reopen_period",
		"escalate",
	} {
		parsed, ok := ParseExceptionResolutionType(value)
		if !ok || string(parsed) != value {
			t.Errorf("ParseExceptionResolutionType(%q) = %q, %v", value, parsed, ok)
		}
	}
	for _, value := range []string{"ACCEPT_VARIANCE", "force_match", "unknown", ""} {
		if _, ok := ParseExceptionResolutionType(value); ok {
			t.Errorf("ParseExceptionResolutionType(%q) succeeded, want false", value)
		}
	}
	if !IsForceMatchResolution("Force Match") || !IsForceMatchResolution("force-match") {
		t.Error("force match variants should be detected")
	}
	if IsForceMatchResolution("accept_variance") {
		t.Error("accept_variance must not be treated as force match")
	}
}

func TestExceptionResolutionApprovalMatrix(t *testing.T) {
	tests := []struct {
		name       string
		resolution ExceptionResolutionType
		amount     int64
		tolerance  int64
		threshold  int64
		want       bool
	}{
		{name: "auto matched", resolution: ExceptionResolutionAutoMatched, want: false},
		{name: "escalate", resolution: ExceptionResolutionEscalate, want: false},
		{name: "manual match below threshold", resolution: ExceptionResolutionManualMatch, amount: 100, threshold: 100, want: false},
		{name: "manual match above threshold", resolution: ExceptionResolutionManualMatch, amount: 101, threshold: 100, want: true},
		{name: "accept variance within tolerance", resolution: ExceptionResolutionAcceptVariance, amount: 100, tolerance: 100, want: false},
		{name: "accept variance above tolerance", resolution: ExceptionResolutionAcceptVariance, amount: 101, tolerance: 100, want: true},
		{name: "refund", resolution: ExceptionResolutionRefund, want: true},
		{name: "write off", resolution: ExceptionResolutionWriteOff, want: true},
		{name: "adjustment", resolution: ExceptionResolutionAdjustment, want: true},
		{name: "no action", resolution: ExceptionResolutionNoAction, want: true},
		{name: "reopen period", resolution: ExceptionResolutionReopenPeriod, want: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ExceptionResolutionNeedsApproval(test.resolution, test.amount, test.tolerance, test.threshold)
			if got != test.want {
				t.Errorf("needs approval = %v, want %v", got, test.want)
			}
		})
	}
	if !ExceptionResolutionCloses(ExceptionResolutionRefund) {
		t.Error("refund should close exception")
	}
	if ExceptionResolutionCloses(ExceptionResolutionEscalate) {
		t.Error("escalate should not close exception")
	}
}
