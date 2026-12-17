package domain

import (
	"time"

	"github.com/google/uuid"
)

// PeriodTimezoneGMTPlus7 adalah timezone periode v1; timestamp tetap UTC,
// tanggal periode direpresentasikan sebagai DATE lokal GMT+7.
const PeriodTimezoneGMTPlus7 = "GMT+7"

type PeriodStatus string

const (
	PeriodStatusOpen          PeriodStatus = "open"
	PeriodStatusClosing       PeriodStatus = "closing"
	PeriodStatusClosed        PeriodStatus = "closed"
	PeriodStatusPendingReopen PeriodStatus = "pending_reopen"
	PeriodStatusReopened      PeriodStatus = "reopened"
)

func (s PeriodStatus) Valid() bool {
	switch s {
	case PeriodStatusOpen,
		PeriodStatusClosing,
		PeriodStatusClosed,
		PeriodStatusPendingReopen,
		PeriodStatusReopened:
		return true
	default:
		return false
	}
}

// Period adalah rentang tanggal rekonsiliasi inklusif [start_date, end_date]
// dalam timezone lokal GMT+7. Periode harian memakai start_date = end_date;
// periode bulanan memakai tanggal pertama dan terakhir bulan tersebut.
type Period struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	StartDate      time.Time
	EndDate        time.Time
	Timezone       string
	Status         PeriodStatus
	ClosedAt       *time.Time
	ClosedBy       *uuid.UUID
	ReopenedAt     *time.Time
	ReopenedBy     *uuid.UUID
	Version        int
	CreatedAt      time.Time
}

// PeriodRangeUTC mengembalikan rentang instant UTC [start, end) untuk tanggal
// lokal GMT+7 periode. Dipakai untuk mengaitkan exception tanpa run ke periode.
func PeriodRangeUTC(period Period) (time.Time, time.Time) {
	if period.StartDate.IsZero() || period.EndDate.IsZero() {
		return time.Time{}, time.Time{}
	}
	start := time.Date(period.StartDate.Year(), period.StartDate.Month(), period.StartDate.Day(), 0, 0, 0, 0, gmtPlus7)
	end := time.Date(period.EndDate.Year(), period.EndDate.Month(), period.EndDate.Day(), 0, 0, 0, 0, gmtPlus7).AddDate(0, 0, 1)
	return start.UTC(), end.UTC()
}

// PeriodCloseSummary merangkum exception dan run periode saat close.
type PeriodCloseSummary struct {
	OpenCritical  int        `json:"open_critical"`
	OpenHigh      int        `json:"open_high"`
	OpenMedium    int        `json:"open_medium"`
	OpenLow       int        `json:"open_low"`
	OpenTotal     int        `json:"open_total"`
	ResolvedTotal int        `json:"resolved_total"`
	RunCount      int        `json:"run_count"`
	LastRunID     *uuid.UUID `json:"last_run_id,omitempty"`
}
