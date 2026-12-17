package domain

import (
	"strings"
	"time"
)

// ExceptionReasonCode adalah kode alasan standar Domain C.3. Reason code
// memakai UPPERCASE; tipe exception di database memakai lowercase snake_case.
type ExceptionReasonCode string

const (
	ExceptionReasonMissingInternalRecord  ExceptionReasonCode = "MISSING_INTERNAL_RECORD"
	ExceptionReasonMissingProviderRecord  ExceptionReasonCode = "MISSING_PROVIDER_RECORD"
	ExceptionReasonAmountMismatch         ExceptionReasonCode = "AMOUNT_MISMATCH"
	ExceptionReasonCurrencyMismatch       ExceptionReasonCode = "CURRENCY_MISMATCH"
	ExceptionReasonDuplicateTransaction   ExceptionReasonCode = "DUPLICATE_TRANSACTION"
	ExceptionReasonLateSettlement         ExceptionReasonCode = "LATE_SETTLEMENT"
	ExceptionReasonMissingPayout          ExceptionReasonCode = "MISSING_PAYOUT"
	ExceptionReasonPayoutMismatch         ExceptionReasonCode = "PAYOUT_MISMATCH"
	ExceptionReasonFeeDiscrepancy         ExceptionReasonCode = "FEE_DISCREPANCY"
	ExceptionReasonUnknownAdjustment      ExceptionReasonCode = "UNKNOWN_ADJUSTMENT"
	ExceptionReasonUnallocatedPayout      ExceptionReasonCode = "UNALLOCATED_PAYOUT"
	ExceptionReasonOverpayment            ExceptionReasonCode = "OVERPAYMENT"
	ExceptionReasonUnderpayment           ExceptionReasonCode = "UNDERPAYMENT"
	ExceptionReasonBankFee                ExceptionReasonCode = "BANK_FEE"
	ExceptionReasonReserveBalanceMismatch ExceptionReasonCode = "RESERVE_BALANCE_MISMATCH"
	ExceptionReasonNegativeReserve        ExceptionReasonCode = "NEGATIVE_RESERVE"
	ExceptionReasonPayoutReturned         ExceptionReasonCode = "PAYOUT_RETURNED"
	ExceptionReasonPeriodClosedAdjustment ExceptionReasonCode = "PERIOD_CLOSED_ADJUSTMENT"
	ExceptionReasonRuleConflict           ExceptionReasonCode = "RULE_CONFLICT"
	ExceptionReasonStaleAttempt           ExceptionReasonCode = "STALE_ATTEMPT"

	// Kode legacy yang sudah dipakai sebelum katalog Sprint 10. Tetap
	// dipertahankan agar histori dan test lama tidak rusak.
	ExceptionReasonReserveNegative         ExceptionReasonCode = "RESERVE_NEGATIVE"
	ExceptionReasonReserveNegativeExceeded ExceptionReasonCode = "RESERVE_NEGATIVE_EXCEEDED"
	ExceptionReasonReserveMismatch         ExceptionReasonCode = "RESERVE_MISMATCH"
	ExceptionReasonPayoutPartialReturn     ExceptionReasonCode = "PAYOUT_PARTIAL_RETURN"
	ExceptionReasonBankBalanceMismatch     ExceptionReasonCode = "BANK_BALANCE_MISMATCH"
)

type ExceptionReason struct {
	Code            ExceptionReasonCode
	Type            string
	Layer           ExceptionLayer
	DefaultSeverity ExceptionSeverity
	SLADays         int
	WindowBased     bool
}

var exceptionReasonCatalog = map[ExceptionReasonCode]ExceptionReason{
	ExceptionReasonMissingInternalRecord:  {Code: ExceptionReasonMissingInternalRecord, Type: "missing_internal_record", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5, WindowBased: true},
	ExceptionReasonMissingProviderRecord:  {Code: ExceptionReasonMissingProviderRecord, Type: "missing_provider_record", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3, WindowBased: true},
	ExceptionReasonAmountMismatch:         {Code: ExceptionReasonAmountMismatch, Type: "amount_mismatch", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonCurrencyMismatch:       {Code: ExceptionReasonCurrencyMismatch, Type: "currency_mismatch", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonDuplicateTransaction:   {Code: ExceptionReasonDuplicateTransaction, Type: "duplicate_transaction", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityCritical, SLADays: 1},
	ExceptionReasonLateSettlement:         {Code: ExceptionReasonLateSettlement, Type: "late_settlement", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5, WindowBased: true},
	ExceptionReasonMissingPayout:          {Code: ExceptionReasonMissingPayout, Type: "missing_payout", Layer: ExceptionLayerBank, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonPayoutMismatch:         {Code: ExceptionReasonPayoutMismatch, Type: "payout_mismatch", Layer: ExceptionLayerBank, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonFeeDiscrepancy:         {Code: ExceptionReasonFeeDiscrepancy, Type: "fee_discrepancy", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonUnknownAdjustment:      {Code: ExceptionReasonUnknownAdjustment, Type: "unknown_adjustment", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonUnallocatedPayout:      {Code: ExceptionReasonUnallocatedPayout, Type: "unallocated_payout", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonOverpayment:            {Code: ExceptionReasonOverpayment, Type: "overpayment", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonUnderpayment:           {Code: ExceptionReasonUnderpayment, Type: "underpayment", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonBankFee:                {Code: ExceptionReasonBankFee, Type: "bank_fee", Layer: ExceptionLayerBank, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonReserveBalanceMismatch: {Code: ExceptionReasonReserveBalanceMismatch, Type: "reserve_balance_mismatch", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonNegativeReserve:        {Code: ExceptionReasonNegativeReserve, Type: "negative_reserve", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonPayoutReturned:         {Code: ExceptionReasonPayoutReturned, Type: "payout_returned", Layer: ExceptionLayerBank, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonPeriodClosedAdjustment: {Code: ExceptionReasonPeriodClosedAdjustment, Type: "period_closed_adjustment", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonRuleConflict:           {Code: ExceptionReasonRuleConflict, Type: "rule_conflict", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonStaleAttempt:           {Code: ExceptionReasonStaleAttempt, Type: "stale_attempt", Layer: ExceptionLayerPayment, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},

	ExceptionReasonReserveNegative:         {Code: ExceptionReasonReserveNegative, Type: "reserve_negative", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonReserveNegativeExceeded: {Code: ExceptionReasonReserveNegativeExceeded, Type: "reserve_negative_exceeded", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityHigh, SLADays: 3},
	ExceptionReasonReserveMismatch:         {Code: ExceptionReasonReserveMismatch, Type: "reserve_mismatch", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonPayoutPartialReturn:     {Code: ExceptionReasonPayoutPartialReturn, Type: "payout_partial_return", Layer: ExceptionLayerSettlement, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
	ExceptionReasonBankBalanceMismatch:     {Code: ExceptionReasonBankBalanceMismatch, Type: "bank_balance_mismatch", Layer: ExceptionLayerBank, DefaultSeverity: ExceptionSeverityMedium, SLADays: 5},
}

// LookupExceptionReason mengembalikan definisi katalog untuk reason code.
func LookupExceptionReason(code string) (ExceptionReason, bool) {
	reason, ok := exceptionReasonCatalog[ExceptionReasonCode(strings.ToUpper(strings.TrimSpace(code)))]
	return reason, ok
}

// ExceptionReasons mengembalikan seluruh katalog terurut berdasarkan kode.
func ExceptionReasons() []ExceptionReason {
	items := make([]ExceptionReason, 0, len(exceptionReasonCatalog))
	for _, reason := range exceptionReasonCatalog {
		items = append(items, reason)
	}
	sortExceptionReasons(items)
	return items
}

func sortExceptionReasons(items []ExceptionReason) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].Code < items[j-1].Code; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

type ExceptionSeverityPolicy struct {
	CriticalAmountMinor int64
	HighAmountMinor     int64
}

// CalculateExceptionSeverity menghitung severity final dari tipe, nominal, dan
// umur. Nominal menaikkan severity ke minimal high/critical; umur melewati SLA
// menaikkan satu tingkat, maksimal critical.
func CalculateExceptionSeverity(reason ExceptionReason, amountMinor int64, age time.Duration, policy ExceptionSeverityPolicy) ExceptionSeverity {
	severity := reason.DefaultSeverity
	if severity == "" {
		severity = ExceptionSeverityMedium
	}
	if amountMinor > 0 {
		if policy.CriticalAmountMinor > 0 && amountMinor >= policy.CriticalAmountMinor {
			severity = ExceptionSeverityCritical
		} else if policy.HighAmountMinor > 0 && amountMinor >= policy.HighAmountMinor && severityRank(severity) < severityRank(ExceptionSeverityHigh) {
			severity = ExceptionSeverityHigh
		}
	}
	if age > 0 && reason.SLADays > 0 && age > time.Duration(reason.SLADays)*24*time.Hour {
		severity = bumpSeverity(severity)
	}
	return severity
}

func severityRank(severity ExceptionSeverity) int {
	switch severity {
	case ExceptionSeverityLow:
		return 0
	case ExceptionSeverityMedium:
		return 1
	case ExceptionSeverityHigh:
		return 2
	case ExceptionSeverityCritical:
		return 3
	default:
		return 1
	}
}

func bumpSeverity(severity ExceptionSeverity) ExceptionSeverity {
	switch severity {
	case ExceptionSeverityLow:
		return ExceptionSeverityMedium
	case ExceptionSeverityMedium:
		return ExceptionSeverityHigh
	default:
		return ExceptionSeverityCritical
	}
}

// ExceptionSLADays mengikuti contoh SLA Domain C.4: critical 1 hari kerja,
// high 3, medium 5, low 10.
func ExceptionSLADays(severity ExceptionSeverity) int {
	switch severity {
	case ExceptionSeverityCritical:
		return 1
	case ExceptionSeverityHigh:
		return 3
	case ExceptionSeverityMedium:
		return 5
	case ExceptionSeverityLow:
		return 10
	default:
		return 5
	}
}

var gmtPlus7 = time.FixedZone("GMT+7", 7*60*60)

// ExceptionDueAt menghitung due_at dengan menambah hari kerja GMT+7.
func ExceptionDueAt(openedAt time.Time, severity ExceptionSeverity) time.Time {
	if openedAt.IsZero() {
		return time.Time{}
	}
	days := ExceptionSLADays(severity)
	local := openedAt.In(gmtPlus7)
	added := 0
	for added < days {
		local = local.AddDate(0, 0, 1)
		weekday := local.Weekday()
		if weekday != time.Saturday && weekday != time.Sunday {
			added++
		}
	}
	return local.UTC()
}
