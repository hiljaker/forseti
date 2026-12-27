package matching

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

func bankRule() domain.MatchingRule {
	rule := testRule(1, `[{"field":"reference_match","operator":"eq","value":true}]`)
	rule.Layer = domain.RuleLayerBank
	return rule
}

func TestPlanBankMatchesManyPayoutsOneCredit(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	credit := BankCreditInput{
		BankEntryID:   uuid.New(),
		AmountMinor:   1_000_000,
		Currency:      "IDR",
		EffectiveDate: now,
		Reference:     "PAYOUT-1",
	}
	payouts := []PayoutEntryInput{
		{FinancialEntryID: uuid.New(), AmountMinor: 400_000, Currency: "IDR", EffectiveDate: now, PayoutRef: "PAYOUT-1"},
		{FinancialEntryID: uuid.New(), AmountMinor: 600_000, Currency: "IDR", EffectiveDate: now, PayoutRef: "PAYOUT-1"},
	}
	plans, err := PlanBankMatches([]domain.MatchingRule{bankRule()}, []BankCreditInput{credit}, payouts)
	if err != nil {
		t.Fatalf("PlanBankMatches() error = %v", err)
	}
	if len(plans) != 1 {
		t.Fatalf("plans = %d, want 1", len(plans))
	}
	if plans[0].Status != domain.MatchGroupStatusMatched || len(plans[0].Matches) != 2 {
		t.Errorf("plan = %+v", plans[0])
	}
}

func TestPlanBankMatchesOnePayoutTwoCredits(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	payout := PayoutEntryInput{
		FinancialEntryID: uuid.New(),
		AmountMinor:      1_000_000,
		Currency:         "IDR",
		EffectiveDate:    now,
		PayoutRef:        "PAYOUT-2",
	}
	credits := []BankCreditInput{
		{BankEntryID: uuid.New(), AmountMinor: 400_000, Currency: "IDR", EffectiveDate: now, Reference: "PAYOUT-2"},
		{BankEntryID: uuid.New(), AmountMinor: 600_000, Currency: "IDR", EffectiveDate: now, Reference: "PAYOUT-2"},
	}
	plans, err := PlanBankMatches([]domain.MatchingRule{bankRule()}, credits, []PayoutEntryInput{payout})
	if err != nil {
		t.Fatalf("PlanBankMatches() error = %v", err)
	}
	if len(plans) != 2 {
		t.Fatalf("plans = %d, want 2", len(plans))
	}
	total := int64(0)
	for _, plan := range plans {
		for _, match := range plan.Matches {
			total += match.AmountMinor
		}
	}
	if total != 1_000_000 {
		t.Errorf("total = %d, want 1000000", total)
	}
}

func TestPlanBankMatchesSkipsWithoutRule(t *testing.T) {
	now := time.Now().UTC()
	credit := BankCreditInput{BankEntryID: uuid.New(), AmountMinor: 1000, Currency: "IDR", EffectiveDate: now, Reference: "REF"}
	payout := PayoutEntryInput{FinancialEntryID: uuid.New(), AmountMinor: 1000, Currency: "IDR", EffectiveDate: now, PayoutRef: "REF"}
	plans, err := PlanBankMatches(nil, []BankCreditInput{credit}, []PayoutEntryInput{payout})
	if err != nil || len(plans) != 0 {
		t.Fatalf("PlanBankMatches(no rule) plans=%d err=%v", len(plans), err)
	}
}
