package matching

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

func candidateRule() domain.MatchingRule {
	rule := testRule(1, `[{"field":"currency_match","operator":"eq","value":true}]`)
	rule.MatchType = domain.MatchTypeCandidate
	return rule
}

func TestPlanCandidatesScoresNearPair(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	expectedID := uuid.New()
	transactionID := uuid.New()
	expected := []MatchExpectedInput{{
		ID:               expectedID,
		MerchantOrderRef: stringPtr("ORD-A"),
		AmountMinor:      1_000_000,
		Currency:         "IDR",
		DueAt:            now,
	}}
	transactions := []MatchTransactionInput{{
		ID:                          transactionID,
		ProviderTransactionID:       "py-near",
		ParentProviderTransactionID: stringPtr("ORD-B"),
		AmountMinor:                 900_000,
		Currency:                    "IDR",
		OccurredAt:                  now,
	}}
	plans, err := PlanCandidates(
		[]domain.MatchingRule{candidateRule()},
		expected,
		transactions,
		map[uuid.UUID]int64{expectedID: 1_000_000},
		map[uuid.UUID]int64{transactionID: 900_000},
	)
	if err != nil {
		t.Fatalf("PlanCandidates() error = %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(plans))
	}
	if plans[0].Score < minCandidateScore {
		t.Errorf("score = %v, want >= %v", plans[0].Score, minCandidateScore)
	}
	if plans[0].ExpectedPaymentID != expectedID || plans[0].ProviderTransactionID != transactionID {
		t.Errorf("plan = %+v", plans[0])
	}
	if len(plans[0].Evidence) == 0 {
		t.Error("evidence is empty")
	}
}

func TestPlanCandidatesRequiresRuleAndRemaining(t *testing.T) {
	now := time.Now().UTC()
	expectedID := uuid.New()
	transactionID := uuid.New()
	expected := []MatchExpectedInput{{ID: expectedID, AmountMinor: 1000, Currency: "IDR", DueAt: now}}
	transactions := []MatchTransactionInput{{ID: transactionID, AmountMinor: 1000, Currency: "IDR", OccurredAt: now}}

	plans, err := PlanCandidates(nil, expected, transactions, map[uuid.UUID]int64{expectedID: 1000}, map[uuid.UUID]int64{transactionID: 1000})
	if err != nil || len(plans) != 0 {
		t.Fatalf("PlanCandidates(no rule) plans=%d err=%v", len(plans), err)
	}
	plans, err = PlanCandidates([]domain.MatchingRule{candidateRule()}, expected, transactions, map[uuid.UUID]int64{expectedID: 0}, map[uuid.UUID]int64{transactionID: 1000})
	if err != nil || len(plans) != 0 {
		t.Fatalf("PlanCandidates(no remaining) plans=%d err=%v", len(plans), err)
	}
}
