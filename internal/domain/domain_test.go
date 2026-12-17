package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestParseRateAndValidity(t *testing.T) {
	valid := map[string]string{
		"0":       "0.0000",
		"0.0":     "0.0000",
		"0.025":   "0.0250",
		"0.0250":  "0.0250",
		"1":       "1.0000",
		"1.0":     "1.0000",
		"+0.5":    "0.5000",
		" 0.0001": "0.0001",
		"0.":      "0.0000",
	}
	for input, want := range valid {
		parsed, ok := ParseRate(input)
		if !ok {
			t.Errorf("ParseRate(%q) failed", input)
			continue
		}
		if parsed.String() != want {
			t.Errorf("ParseRate(%q) = %q, want %q", input, parsed.String(), want)
		}
		if !parsed.Valid() {
			t.Errorf("Rate(%q).Valid() = false, want true", parsed)
		}
	}
	invalid := []string{"", " ", "-0.1", "1.0001", "1.1", "2", "0.12345", "abc", ".5", "0.1.2", "+-0.1"}
	for _, input := range invalid {
		if parsed, ok := ParseRate(input); ok {
			t.Errorf("ParseRate(%q) = %q, true; want false", input, parsed)
		}
	}
	if Rate("0.025").Valid() {
		t.Error("non-canonical Rate should not be valid")
	}
	if Rate("0.0250").String() != "0.0250" {
		t.Errorf("Rate.String() = %q", Rate("0.0250").String())
	}
}

func TestValidEnums(t *testing.T) {
	for _, value := range []ExceptionLayer{ExceptionLayerPayment, ExceptionLayerSettlement, ExceptionLayerBank} {
		if !value.Valid() {
			t.Errorf("layer %q should be valid", value)
		}
	}
	if ExceptionLayer("unknown").Valid() {
		t.Error("unknown layer should be invalid")
	}

	for _, severity := range []ExceptionSeverity{ExceptionSeverityCritical, ExceptionSeverityHigh, ExceptionSeverityMedium, ExceptionSeverityLow} {
		if !severity.Valid() {
			t.Errorf("severity %q should be valid", severity)
		}
	}
	if ExceptionSeverity("unknown").Valid() {
		t.Error("unknown severity should be invalid")
	}

	validStatuses := []ExceptionStatus{
		ExceptionStatusOpen,
		ExceptionStatusAssigned,
		ExceptionStatusInReview,
		ExceptionStatusPendingApproval,
		ExceptionStatusResolved,
		ExceptionStatusClosed,
		ExceptionStatusReopened,
	}
	for _, status := range validStatuses {
		if !status.Valid() {
			t.Errorf("status %q should be valid", status)
		}
	}
	if ExceptionStatus("unknown").Valid() {
		t.Error("unknown status should be invalid")
	}

	openForDedupe := map[ExceptionStatus]bool{
		ExceptionStatusOpen:            true,
		ExceptionStatusAssigned:        true,
		ExceptionStatusInReview:        true,
		ExceptionStatusPendingApproval: true,
		ExceptionStatusReopened:        true,
		ExceptionStatusResolved:        false,
		ExceptionStatusClosed:          false,
	}
	for status, want := range openForDedupe {
		if got := ExceptionStatusOpenForDedupe(status); got != want {
			t.Errorf("ExceptionStatusOpenForDedupe(%q) = %t, want %t", status, got, want)
		}
	}

	for _, status := range []PeriodStatus{PeriodStatusOpen, PeriodStatusClosing, PeriodStatusClosed, PeriodStatusPendingReopen, PeriodStatusReopened} {
		if !status.Valid() {
			t.Errorf("period status %q should be valid", status)
		}
	}
	if PeriodStatus("unknown").Valid() {
		t.Error("unknown period status should be invalid")
	}

	for _, resolution := range []ExceptionResolutionType{
		ExceptionResolutionAutoMatched,
		ExceptionResolutionManualMatch,
		ExceptionResolutionAcceptVariance,
		ExceptionResolutionRefund,
		ExceptionResolutionWriteOff,
		ExceptionResolutionAdjustment,
		ExceptionResolutionNoAction,
		ExceptionResolutionReopenPeriod,
		ExceptionResolutionEscalate,
	} {
		if !resolution.Valid() {
			t.Errorf("resolution %q should be valid", resolution)
		}
	}
	if ExceptionResolutionType("force_match").Valid() {
		t.Error("force_match should not be valid")
	}
}

func TestAPIKeyRoleValidation(t *testing.T) {
	for _, role := range []RoleName{RoleAnalyst, RoleSupervisor, RoleAdmin} {
		if !ValidAPIKeyRole(role) {
			t.Errorf("role %q should be valid API key role", role)
		}
	}
	if ValidAPIKeyRole("owner") || ValidAPIKeyRole("") {
		t.Error("unknown role should be invalid API key role")
	}
}

func TestFinancialEntryClassification(t *testing.T) {
	cases := []struct {
		entryType FinancialEntryType
		inValid   bool
		outValid  bool
		affects   bool
	}{
		{FinancialEntryPaymentCredit, true, false, true},
		{FinancialEntryChargebackReversalCredit, true, false, true},
		{FinancialEntryAdjustmentCredit, true, false, true},
		{FinancialEntryReserveRelease, true, false, false},
		{FinancialEntryReserveApplication, true, false, false},
		{FinancialEntryFeeDebit, false, true, true},
		{FinancialEntryTaxDebit, false, true, true},
		{FinancialEntryRefundDebit, false, true, true},
		{FinancialEntryChargebackDebit, false, true, true},
		{FinancialEntryAdjustmentDebit, false, true, true},
		{FinancialEntryReserveHold, false, true, false},
		{FinancialEntryPayoutDebit, false, true, false},
		{FinancialEntryReserveAdjustment, true, true, false},
		{FinancialEntryRoundingAdjustment, true, true, true},
	}
	for _, test := range cases {
		if got := FinancialEntryDirectionValid(test.entryType, FinancialDirectionIn); got != test.inValid {
			t.Errorf("%s in valid = %t, want %t", test.entryType, got, test.inValid)
		}
		if got := FinancialEntryDirectionValid(test.entryType, FinancialDirectionOut); got != test.outValid {
			t.Errorf("%s out valid = %t, want %t", test.entryType, got, test.outValid)
		}
		if got := FinancialEntryAffectsNetSettlement(test.entryType); got != test.affects {
			t.Errorf("%s affects net = %t, want %t", test.entryType, got, test.affects)
		}
	}
	if FinancialEntryDirectionValid(FinancialEntryPaymentCredit, FinancialDirection("sideways")) {
		t.Error("unknown direction should be invalid")
	}
	if FinancialEntryDirectionValid(FinancialEntryType("unknown"), FinancialDirectionIn) {
		t.Error("unknown entry type should be invalid")
	}
}

func TestPayoutStatusTransitions(t *testing.T) {
	cases := []struct {
		from PayoutStatus
		to   PayoutStatus
		want bool
	}{
		{PayoutStatusExpected, PayoutStatusInitiated, true},
		{PayoutStatusExpected, PayoutStatusMismatch, true},
		{PayoutStatusExpected, PayoutStatusPaidOut, false},
		{PayoutStatusInitiated, PayoutStatusPaidOut, true},
		{PayoutStatusInitiated, PayoutStatusExpected, false},
		{PayoutStatusPaidOut, PayoutStatusAwaitingBankCredit, true},
		{PayoutStatusPaidOut, PayoutStatusReturned, true},
		{PayoutStatusAwaitingBankCredit, PayoutStatusBankCredited, true},
		{PayoutStatusBankCredited, PayoutStatusReturned, true},
		{PayoutStatusBankCredited, PayoutStatusPaidOut, false},
		{PayoutStatusMismatch, PayoutStatusAwaitingBankCredit, true},
		{PayoutStatusMismatch, PayoutStatusReturned, true},
		{PayoutStatusReturned, PayoutStatusPaidOut, false},
		{PayoutStatusPaidOut, PayoutStatusPaidOut, true},
		{PayoutStatus(""), PayoutStatus(""), false},
	}
	for _, test := range cases {
		if got := PayoutStatusTransitionAllowed(test.from, test.to); got != test.want {
			t.Errorf("PayoutStatusTransitionAllowed(%q,%q) = %t, want %t", test.from, test.to, got, test.want)
		}
	}
}

func TestPayoutAllocationTargetType(t *testing.T) {
	transactionID := uuid.New()
	batchID := uuid.New()
	cases := []struct {
		name       string
		allocation PayoutAllocation
		wantType   PayoutAllocationTargetType
		wantOK     bool
	}{
		{"transaction", PayoutAllocation{ProviderTransactionID: &transactionID}, PayoutAllocationTargetTransaction, true},
		{"batch", PayoutAllocation{SettlementBatchID: &batchID}, PayoutAllocationTargetBatch, true},
		{"none", PayoutAllocation{}, "", false},
		{"both", PayoutAllocation{ProviderTransactionID: &transactionID, SettlementBatchID: &batchID}, "", false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			gotType, gotOK := test.allocation.TargetType()
			if gotType != test.wantType || gotOK != test.wantOK {
				t.Errorf("TargetType() = %q, %t; want %q, %t", gotType, gotOK, test.wantType, test.wantOK)
			}
		})
	}
}

func TestReserveMovementMapping(t *testing.T) {
	cases := []struct {
		movement  ReserveMovementType
		entryType FinancialEntryType
		ok        bool
		inValid   bool
		outValid  bool
	}{
		{ReserveMovementHold, FinancialEntryReserveHold, true, false, true},
		{ReserveMovementRelease, FinancialEntryReserveRelease, true, true, false},
		{ReserveMovementApplication, FinancialEntryReserveApplication, true, true, false},
		{ReserveMovementAdjustment, FinancialEntryReserveAdjustment, true, true, true},
	}
	for _, test := range cases {
		entryType, ok := ReserveMovementEntryType(test.movement)
		if ok != test.ok || entryType != test.entryType {
			t.Errorf("ReserveMovementEntryType(%q) = %q, %t; want %q, %t", test.movement, entryType, ok, test.entryType, test.ok)
		}
		if got := ReserveMovementDirectionValid(test.movement, FinancialDirectionIn); got != test.inValid {
			t.Errorf("%q in valid = %t, want %t", test.movement, got, test.inValid)
		}
		if got := ReserveMovementDirectionValid(test.movement, FinancialDirectionOut); got != test.outValid {
			t.Errorf("%q out valid = %t, want %t", test.movement, got, test.outValid)
		}
	}
	if _, ok := ReserveMovementEntryType("unknown"); ok {
		t.Error("unknown movement should not map")
	}
	if ReserveMovementDirectionValid("unknown", FinancialDirectionIn) {
		t.Error("unknown movement direction should be invalid")
	}
}

func TestExceptionCatalogEdgeCases(t *testing.T) {
	if ExceptionSLADays("unknown") != 5 {
		t.Error("default SLA days should be 5")
	}
	reason := ExceptionReason{DefaultSeverity: "", SLADays: 1}
	severity := CalculateExceptionSeverity(reason, 0, 0, ExceptionSeverityPolicy{})
	if severity != ExceptionSeverityMedium {
		t.Errorf("empty default severity = %q, want medium", severity)
	}
	// Threshold high raises low/medium to high, critical threshold wins, and ageing past SLA bumps one level.
	reason = ExceptionReason{DefaultSeverity: ExceptionSeverityLow, SLADays: 1}
	if got := CalculateExceptionSeverity(reason, 100, 0, ExceptionSeverityPolicy{HighAmountMinor: 100}); got != ExceptionSeverityHigh {
		t.Errorf("high threshold severity = %q, want high", got)
	}
	if got := CalculateExceptionSeverity(reason, 100, 2*24*time.Hour, ExceptionSeverityPolicy{HighAmountMinor: 100}); got != ExceptionSeverityCritical {
		t.Errorf("aged high severity = %q, want critical", got)
	}
	if got := CalculateExceptionSeverity(reason, 1000, 0, ExceptionSeverityPolicy{CriticalAmountMinor: 1000, HighAmountMinor: 500}); got != ExceptionSeverityCritical {
		t.Errorf("critical threshold severity = %q, want critical", got)
	}
	if got := CalculateExceptionSeverity(reason, 0, 2*24*time.Hour, ExceptionSeverityPolicy{}); got != ExceptionSeverityMedium {
		t.Errorf("aged low severity = %q, want medium", got)
	}
	if got := bumpSeverity(ExceptionSeverityCritical); got != ExceptionSeverityCritical {
		t.Errorf("bump critical = %q", got)
	}
	if got := bumpSeverity(ExceptionSeverityMedium); got != ExceptionSeverityHigh {
		t.Errorf("bump medium = %q", got)
	}
	if got := severityRank(ExceptionSeverity("unknown")); got != 1 {
		t.Errorf("unknown severity rank = %d, want 1", got)
	}
	if !ExceptionDueAt(time.Time{}, ExceptionSeverityHigh).IsZero() {
		t.Error("zero openedAt should produce zero dueAt")
	}
	// Friday 2026-12-18 in GMT+7 + 1 business day skips weekend to Monday 2026-12-21.
	friday := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	due := ExceptionDueAt(friday, ExceptionSeverityCritical)
	if due.In(gmtPlus7).Format("2006-01-02") != "2026-12-21" {
		t.Errorf("due = %s, want 2026-12-21", due.In(gmtPlus7).Format("2006-01-02"))
	}
}

func TestExceptionAgeAndSLAEdgeCases(t *testing.T) {
	opened := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if got := ExceptionAge(ExceptionCase{OpenedAt: time.Time{}}, opened); got != 0 {
		t.Errorf("zero opened age = %v, want 0", got)
	}
	if got := ExceptionAge(ExceptionCase{OpenedAt: opened}, opened.Add(-time.Hour)); got != 0 {
		t.Errorf("negative age = %v, want 0", got)
	}
	resolved := opened.Add(2 * time.Hour)
	if got := ExceptionAge(ExceptionCase{OpenedAt: opened, ResolvedAt: &resolved}, opened.Add(10*time.Hour)); got != 2*time.Hour {
		t.Errorf("resolved age = %v, want 2h", got)
	}
	closed := opened.Add(3 * time.Hour)
	if got := ExceptionAge(ExceptionCase{OpenedAt: opened, ClosedAt: &closed}, opened.Add(10*time.Hour)); got != 3*time.Hour {
		t.Errorf("closed age = %v, want 3h", got)
	}
	due := opened.Add(time.Hour)
	resolvedBeforeDue := opened.Add(30 * time.Minute)
	if ExceptionIsOverdue(ExceptionCase{DueAt: nil}, opened) {
		t.Error("nil dueAt should not be overdue")
	}
	if ExceptionIsOverdue(ExceptionCase{DueAt: &due, ResolvedAt: &resolvedBeforeDue}, opened.Add(5*time.Hour)) {
		t.Error("resolved overdue should be evaluated at resolvedAt (before due)")
	}
	if !ExceptionIsOverdue(ExceptionCase{DueAt: &due, ClosedAt: &closed}, opened.Add(5*time.Hour)) {
		t.Error("closed overdue should be evaluated at closedAt (after due)")
	}
	if !ExceptionIsEscalated(ExceptionCase{Severity: ExceptionSeverityCritical}, opened) {
		t.Error("critical active exception should be escalated")
	}
	if ExceptionIsEscalated(ExceptionCase{Severity: ExceptionSeverityCritical, Status: ExceptionStatusClosed}, opened) {
		t.Error("closed exception should not be escalated")
	}
}

func TestPeriodRangeUTCZeroAndBounds(t *testing.T) {
	start, end := PeriodRangeUTC(Period{})
	if !start.IsZero() || !end.IsZero() {
		t.Errorf("zero period range = %s, %s; want zero", start, end)
	}
	period := Period{
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	start, end = PeriodRangeUTC(period)
	if got := start.In(gmtPlus7).Format("2006-01-02 15:04"); got != "2026-01-01 00:00" {
		t.Errorf("start = %s", got)
	}
	if got := end.Sub(start); got != 24*time.Hour {
		t.Errorf("range duration = %v, want 24h", got)
	}
}

func TestExceptionResolutionNeedsApprovalDefault(t *testing.T) {
	if !ExceptionResolutionNeedsApproval(ExceptionResolutionType("unknown"), 0, 0, 0) {
		t.Error("unknown resolution should default to requiring approval")
	}
}
