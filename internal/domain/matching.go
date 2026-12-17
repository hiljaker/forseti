package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type ReconciliationRunStatus string

const (
	ReconciliationRunStatusQueued    ReconciliationRunStatus = "queued"
	ReconciliationRunStatusRunning   ReconciliationRunStatus = "running"
	ReconciliationRunStatusCompleted ReconciliationRunStatus = "completed"
	ReconciliationRunStatusFailed    ReconciliationRunStatus = "failed"
)

type MatchGroupStatus string

const (
	MatchGroupStatusPendingApproval  MatchGroupStatus = "pending_approval"
	MatchGroupStatusMatched          MatchGroupStatus = "matched"
	MatchGroupStatusPartiallyMatched MatchGroupStatus = "partially_matched"
	MatchGroupStatusException        MatchGroupStatus = "exception"
	MatchGroupStatusRejected         MatchGroupStatus = "rejected"
)

// ReconciliationRun adalah snapshot input dan status satu eksekusi matching.
// period_id nullable sampai Domain D tersedia; snapshot/rerun penuh menyusul di
// T11.5.
type ReconciliationRun struct {
	ID                 uuid.UUID
	OrganizationID     uuid.UUID
	ProviderAccountID  uuid.UUID
	BankAccountID      *uuid.UUID
	PeriodID           *uuid.UUID
	RunNumber          int
	Layer              RuleLayer
	RangeFrom          time.Time
	RangeTo            time.Time
	Status             ReconciliationRunStatus
	RuleSetHash        string
	InputSnapshotHash  string
	ExpectedTotalMinor int64
	ExceptionCount     int
	ErrorMessage       *string
	StartedAt          *time.Time
	FinishedAt         *time.Time
	TriggeredBy        *uuid.UUID
	CreatedAt          time.Time
}

type RunRuleVersion struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	RunID          uuid.UUID
	RuleID         uuid.UUID
	RuleVersion    int
	CreatedAt      time.Time
}

type MatchGroup struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	RunID          uuid.UUID
	Layer          RuleLayer
	Status         MatchGroupStatus
	RuleVersion    int
	Evidence       json.RawMessage
	CreatedAt      time.Time
}

type RunSummary struct {
	RunID                uuid.UUID
	ExpectedTotalMinor   int64
	AllocatedMinor       int64
	AllocationCount      int
	MatchedExpectedCount int
	MatchedGroupCount    int
	CandidateCount       int
	BankMatchCount       int
	ExceptionCount       int
	MatchRate            float64
}
