package domain

import "strings"

// ExceptionResolutionType adalah resolution type Domain C.6 (lowercase
// snake_case). Reason code memakai UPPERCASE dan divalidasi terpisah.
type ExceptionResolutionType string

const (
	ExceptionResolutionAutoMatched    ExceptionResolutionType = "auto_matched"
	ExceptionResolutionManualMatch    ExceptionResolutionType = "manual_match"
	ExceptionResolutionAcceptVariance ExceptionResolutionType = "accept_variance"
	ExceptionResolutionRefund         ExceptionResolutionType = "refund"
	ExceptionResolutionWriteOff       ExceptionResolutionType = "write_off"
	ExceptionResolutionAdjustment     ExceptionResolutionType = "adjustment"
	ExceptionResolutionNoAction       ExceptionResolutionType = "no_action"
	ExceptionResolutionReopenPeriod   ExceptionResolutionType = "reopen_period"
	ExceptionResolutionEscalate       ExceptionResolutionType = "escalate"
)

func ParseExceptionResolutionType(raw string) (ExceptionResolutionType, bool) {
	value := ExceptionResolutionType(raw)
	switch value {
	case ExceptionResolutionAutoMatched,
		ExceptionResolutionManualMatch,
		ExceptionResolutionAcceptVariance,
		ExceptionResolutionRefund,
		ExceptionResolutionWriteOff,
		ExceptionResolutionAdjustment,
		ExceptionResolutionNoAction,
		ExceptionResolutionReopenPeriod,
		ExceptionResolutionEscalate:
		return value, true
	default:
		return "", false
	}
}

func (r ExceptionResolutionType) Valid() bool {
	_, ok := ParseExceptionResolutionType(string(r))
	return ok
}

// IsForceMatchResolution mendeteksi percobaan force match yang dilarang C.6.
func IsForceMatchResolution(raw string) bool {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	normalized = strings.ReplaceAll(normalized, " ", "_")
	normalized = strings.ReplaceAll(normalized, "-", "_")
	return normalized == "force_match"
}

// ExceptionResolutionCloses melaporkan apakah resolution menutup exception.
// Escalate tetap aktif (in_review).
func ExceptionResolutionCloses(resolution ExceptionResolutionType) bool {
	return resolution != ExceptionResolutionEscalate
}

// ExceptionResolutionNeedsApproval menerapkan approval matrix C.6/C.7.
// Threshold dan toleransi berasal dari konfigurasi, bukan hardcode.
func ExceptionResolutionNeedsApproval(resolution ExceptionResolutionType, amountMinor, varianceToleranceMinor, manualMatchThresholdMinor int64) bool {
	switch resolution {
	case ExceptionResolutionManualMatch:
		return amountMinor > manualMatchThresholdMinor
	case ExceptionResolutionAcceptVariance:
		return amountMinor > varianceToleranceMinor
	case ExceptionResolutionRefund,
		ExceptionResolutionWriteOff,
		ExceptionResolutionAdjustment,
		ExceptionResolutionNoAction,
		ExceptionResolutionReopenPeriod:
		return true
	case ExceptionResolutionAutoMatched, ExceptionResolutionEscalate:
		return false
	default:
		return true
	}
}
