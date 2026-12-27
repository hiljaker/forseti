package matching

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

func referenceRule(matchType domain.MatchType) domain.MatchingRule {
	rule := testRule(1, `[{"field":"reference_match","operator":"eq","value":true}]`)
	rule.MatchType = matchType
	return rule
}

func exactAmountRule(tolerance int64) domain.MatchingRule {
	conditions := `[{"field":"reference_match","operator":"eq","value":true}]`
	if tolerance == 0 {
		conditions = `[
			{"field":"reference_match","operator":"eq","value":true},
			{"field":"amount_diff_minor","operator":"abs_diff_lte","value":0}
		]`
	}
	rule := testRule(1, conditions)
	rule.ToleranceMinor = tolerance
	return rule
}

func TestPlanDeterministicMatch(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	expected := []MatchExpectedInput{{
		ID:               uuid.New(),
		MerchantOrderRef: stringPtr("ORD-1001"),
		AmountMinor:      1_000_000,
		Currency:         "IDR",
		DueAt:            now,
	}}
	transactions := []MatchTransactionInput{{
		ID:                          uuid.New(),
		ProviderTransactionID:       "py_beta_1001",
		ParentProviderTransactionID: stringPtr("ORD-1001"),
		AmountMinor:                 1_000_000,
		Currency:                    "IDR",
		OccurredAt:                  now,
	}}

	plans, err := Plan([]domain.MatchingRule{exactAmountRule(0)}, expected, transactions)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(plans))
	}
	if plans[0].Status != domain.MatchGroupStatusMatched {
		t.Errorf("status = %q, want matched", plans[0].Status)
	}
	if len(plans[0].Allocations) != 1 || plans[0].Allocations[0].AmountMinor != 1_000_000 {
		t.Errorf("allocations = %+v", plans[0].Allocations)
	}
	if len(plans[0].Evidence) == 0 {
		t.Error("evidence is empty")
	}
}

func TestPlanGroupMatchThreeTransactions(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	expectedID := uuid.New()
	expected := []MatchExpectedInput{{
		ID:               expectedID,
		MerchantOrderRef: stringPtr("ORD-2002"),
		AmountMinor:      1_000_000,
		Currency:         "IDR",
		DueAt:            now,
	}}
	transactions := []MatchTransactionInput{
		{ID: uuid.New(), ProviderTransactionID: "py_1", AmountMinor: 300_000, Currency: "IDR", OccurredAt: now},
		{ID: uuid.New(), ProviderTransactionID: "py_2", AmountMinor: 300_000, Currency: "IDR", OccurredAt: now.Add(time.Minute)},
		{ID: uuid.New(), ProviderTransactionID: "py_3", AmountMinor: 400_000, Currency: "IDR", OccurredAt: now.Add(2 * time.Minute)},
	}
	for index := range transactions {
		ref := "ORD-2002"
		_ = ref
		transactions[index].ParentProviderTransactionID = stringPtr("ORD-2002")
	}

	plans, err := Plan([]domain.MatchingRule{referenceRule(domain.MatchTypeGroup)}, expected, transactions)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(plans))
	}
	if plans[0].Status != domain.MatchGroupStatusMatched {
		t.Errorf("status = %q, want matched", plans[0].Status)
	}
	if len(plans[0].Allocations) != 3 {
		t.Fatalf("allocations = %d, want 3", len(plans[0].Allocations))
	}
}

func TestPlanPartialDoesNotClose(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	expected := []MatchExpectedInput{{
		ID:               uuid.New(),
		MerchantOrderRef: stringPtr("ORD-3003"),
		AmountMinor:      1_000_000,
		Currency:         "IDR",
		DueAt:            now,
	}}
	transactions := []MatchTransactionInput{{
		ID:                          uuid.New(),
		ProviderTransactionID:       "py_partial",
		ParentProviderTransactionID: stringPtr("ORD-3003"),
		AmountMinor:                 400_000,
		Currency:                    "IDR",
		OccurredAt:                  now,
	}}

	plans, err := Plan([]domain.MatchingRule{referenceRule(domain.MatchTypeExact)}, expected, transactions)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(plans))
	}
	if plans[0].Status != domain.MatchGroupStatusPartiallyMatched {
		t.Errorf("status = %q, want partially_matched", plans[0].Status)
	}
	if plans[0].Allocations[0].AmountMinor != 400_000 {
		t.Errorf("allocation = %d, want 400000", plans[0].Allocations[0].AmountMinor)
	}
}

func TestPlanTolerance(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	expected := []MatchExpectedInput{{
		ID:               uuid.New(),
		MerchantOrderRef: stringPtr("ORD-4004"),
		AmountMinor:      1_000_000,
		Currency:         "IDR",
		DueAt:            now,
	}}
	transactions := []MatchTransactionInput{{
		ID:                          uuid.New(),
		ProviderTransactionID:       "py_tolerance",
		ParentProviderTransactionID: stringPtr("ORD-4004"),
		AmountMinor:                 999_000,
		Currency:                    "IDR",
		OccurredAt:                  now,
	}}

	plans, err := Plan([]domain.MatchingRule{exactAmountRule(1_000)}, expected, transactions)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(plans))
	}
}

func TestPlanCurrencyMismatchAndNoRule(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	expected := []MatchExpectedInput{{
		ID:               uuid.New(),
		MerchantOrderRef: stringPtr("ORD-5005"),
		AmountMinor:      1_000_000,
		Currency:         "IDR",
		DueAt:            now,
	}}
	transactions := []MatchTransactionInput{{
		ID:                          uuid.New(),
		ProviderTransactionID:       "py_usd",
		ParentProviderTransactionID: stringPtr("ORD-5005"),
		AmountMinor:                 1_000_000,
		Currency:                    "USD",
		OccurredAt:                  now,
	}}

	plans, err := Plan([]domain.MatchingRule{referenceRule(domain.MatchTypeExact)}, expected, transactions)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(plans) != 0 {
		t.Errorf("plans = %d, want 0", len(plans))
	}

	plans, err = Plan(nil, expected, transactions)
	if err != nil {
		t.Fatalf("Plan(nil) error = %v", err)
	}
	if len(plans) != 0 {
		t.Errorf("Plan(nil) plans = %d, want 0", len(plans))
	}
}

func TestPlanManyExpectedOneTransaction(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	reference := "ORD-6006"
	expected := []MatchExpectedInput{
		{ID: uuid.New(), MerchantOrderRef: &reference, AmountMinor: 600_000, Currency: "IDR", DueAt: now},
		{ID: uuid.New(), MerchantOrderRef: &reference, AmountMinor: 400_000, Currency: "IDR", DueAt: now.Add(time.Minute)},
	}
	transactions := []MatchTransactionInput{{
		ID:                          uuid.New(),
		ProviderTransactionID:       "py_cover_two",
		ParentProviderTransactionID: &reference,
		AmountMinor:                 1_000_000,
		Currency:                    "IDR",
		OccurredAt:                  now,
	}}

	plans, err := Plan([]domain.MatchingRule{referenceRule(domain.MatchTypeExact)}, expected, transactions)
	if err != nil {
		t.Fatalf("Plan() error = %v", err)
	}
	if len(plans) != 2 {
		t.Fatalf("plans = %d, want 2", len(plans))
	}
	total := int64(0)
	for _, plan := range plans {
		for _, allocation := range plan.Allocations {
			total += allocation.AmountMinor
		}
	}
	if total != 1_000_000 {
		t.Errorf("total allocation = %d, want 1000000", total)
	}
}

func stringPtr(value string) *string {
	return &value
}
