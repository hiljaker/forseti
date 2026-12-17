package domain

import (
	"testing"
	"time"
)

func TestExceptionAgeAndAgingBucket(t *testing.T) {
	opened := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
	exception := ExceptionCase{OpenedAt: opened}
	tests := []struct {
		name string
		now  time.Time
		want ExceptionAgingBucket
	}{
		{name: "two hours", now: opened.Add(2 * time.Hour), want: ExceptionAgingBucket0To1},
		{name: "thirty hours", now: opened.Add(30 * time.Hour), want: ExceptionAgingBucket1To3},
		{name: "five days", now: opened.Add(5 * 24 * time.Hour), want: ExceptionAgingBucket3To7},
		{name: "ten days", now: opened.Add(10 * 24 * time.Hour), want: ExceptionAgingBucketOver7},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			age := ExceptionAge(exception, test.now)
			if got := ExceptionAgingBucketFor(age); got != test.want {
				t.Errorf("bucket = %s, want %s", got, test.want)
			}
		})
	}
	resolvedAt := opened.Add(30 * time.Hour)
	exception.ResolvedAt = &resolvedAt
	if got := ExceptionAgingBucketFor(ExceptionAge(exception, opened.Add(200*time.Hour))); got != ExceptionAgingBucket1To3 {
		t.Errorf("resolved bucket = %s, want 1-3d", got)
	}
}

func TestExceptionSLAFlags(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	pastDue := now.Add(-time.Hour)
	futureDue := now.Add(time.Hour)

	overdue := ExceptionCase{Status: ExceptionStatusOpen, Severity: ExceptionSeverityHigh, DueAt: &pastDue}
	if !ExceptionIsOverdue(overdue, now) || !ExceptionIsEscalated(overdue, now) {
		t.Error("overdue open exception should be overdue and escalated")
	}
	critical := ExceptionCase{Status: ExceptionStatusInReview, Severity: ExceptionSeverityCritical, DueAt: &futureDue}
	if ExceptionIsOverdue(critical, now) || !ExceptionIsEscalated(critical, now) {
		t.Error("critical active exception should escalate without being overdue")
	}
	resolvedAt := now.Add(-30 * time.Minute)
	resolved := ExceptionCase{Status: ExceptionStatusResolved, Severity: ExceptionSeverityCritical, DueAt: &pastDue, ResolvedAt: &resolvedAt}
	if !ExceptionIsOverdue(resolved, now) || ExceptionIsEscalated(resolved, now) {
		t.Error("resolved exception should keep overdue history but not escalate")
	}
	noDue := ExceptionCase{Status: ExceptionStatusOpen, Severity: ExceptionSeverityMedium}
	if ExceptionIsOverdue(noDue, now) || ExceptionIsEscalated(noDue, now) {
		t.Error("exception without due_at should not be overdue or escalated")
	}
}
