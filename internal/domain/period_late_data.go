package domain

import (
	"encoding/json"
	"math/big"
	"time"

	"github.com/google/uuid"
)

type LateDataClassification string

const (
	LateDataClassificationPriorPeriodAdjustment LateDataClassification = "prior_period_adjustment"
	LateDataClassificationReopenCandidate       LateDataClassification = "reopen_candidate"
)

type LateDataMaterialityPolicy struct {
	AmountMinor int64
	PercentBps  int64
	RecordCount int
}

type LateDataMateriality struct {
	AmountMinor          int64 `json:"amount_minor"`
	RecordCount          int   `json:"record_count"`
	PeriodGrossMinor     int64 `json:"period_gross_minor"`
	AmountThresholdMinor int64 `json:"amount_threshold_minor"`
	PercentBps           int64 `json:"percent_bps"`
	RecordThreshold      int   `json:"record_threshold"`
	AmountThresholdMet   bool  `json:"amount_threshold_met"`
	PercentThresholdMet  bool  `json:"percent_threshold_met"`
	RecordThresholdMet   bool  `json:"record_threshold_met"`
	Material             bool  `json:"material"`
}

// EvaluateLateDataMateriality menerapkan aturan D.4: material jika nominal >=
// threshold nominal, ATAU >= persentase gross periode, ATAU jumlah record >=
// threshold record. Persentase disimpan basis points (100 = 1%) agar bebas
// floating point.
func EvaluateLateDataMateriality(amountMinor int64, recordCount int, periodGrossMinor int64, policy LateDataMaterialityPolicy) LateDataMateriality {
	result := LateDataMateriality{
		AmountMinor:          amountMinor,
		RecordCount:          recordCount,
		PeriodGrossMinor:     periodGrossMinor,
		AmountThresholdMinor: policy.AmountMinor,
		PercentBps:           policy.PercentBps,
		RecordThreshold:      policy.RecordCount,
	}
	if policy.AmountMinor > 0 && amountMinor >= policy.AmountMinor {
		result.AmountThresholdMet = true
	}
	if periodGrossMinor > 0 && policy.PercentBps > 0 && amountMinor > 0 {
		scaledAmount := new(big.Int).Mul(big.NewInt(amountMinor), big.NewInt(10000))
		scaledThreshold := new(big.Int).Mul(big.NewInt(periodGrossMinor), big.NewInt(policy.PercentBps))
		if scaledAmount.Cmp(scaledThreshold) >= 0 {
			result.PercentThresholdMet = true
		}
	}
	if policy.RecordCount > 0 && recordCount >= policy.RecordCount {
		result.RecordThresholdMet = true
	}
	result.Material = result.AmountThresholdMet || result.PercentThresholdMet || result.RecordThresholdMet
	return result
}

type PriorPeriodAdjustment struct {
	ID                       uuid.UUID
	OrganizationID           uuid.UUID
	OriginalPeriodID         uuid.UUID
	TargetPeriodID           uuid.UUID
	OriginalFinancialEntryID uuid.UUID
	FinancialEntryID         uuid.UUID
	ProviderAccountID        uuid.UUID
	AmountMinor              int64
	Currency                 string
	Direction                FinancialDirection
	Reason                   string
	Evidence                 json.RawMessage
	CreatedBy                *uuid.UUID
	CreatedAt                time.Time
}

// PeriodContainsDate melaporkan apakah tanggal efektif (direpresentasikan
// sebagai UTC midnight) berada dalam rentang inklusif periode.
func PeriodContainsDate(period Period, date time.Time) bool {
	day := date.UTC()
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
	start := period.StartDate.UTC()
	start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	end := period.EndDate.UTC()
	end = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	return !day.Before(start) && !day.After(end)
}

// PeriodAdjustmentDate memilih tanggal efektif adjustment di periode target:
// tanggal lokal GMT+7 hari ini bila berada dalam periode, jika tidak memakai
// start_date periode target.
func PeriodAdjustmentDate(period Period, now time.Time) time.Time {
	local := now.In(gmtPlus7)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	if PeriodContainsDate(period, day) {
		return day
	}
	start := period.StartDate.UTC()
	return time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
}
