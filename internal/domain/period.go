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
