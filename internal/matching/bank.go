package matching

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

const (
	maxBankCandidatesPerCredit = 200
	maxBankMatchesPerRun       = 500
)

type BankCreditInput struct {
	BankEntryID      uuid.UUID
	StatementEntryID *uuid.UUID
	BankAccountID    uuid.UUID
	AmountMinor      int64
	MatchedMinor     int64
	Currency         string
	EffectiveDate    time.Time
	Reference        string
}

func (b BankCreditInput) RemainingMinor() int64 {
	remaining := b.AmountMinor - b.MatchedMinor
	if remaining < 0 {
		return 0
	}
	return remaining
}

type PayoutEntryInput struct {
	FinancialEntryID      uuid.UUID
	ProviderTransactionID *uuid.UUID
	ProviderAccountID     uuid.UUID
	AmountMinor           int64
	MatchedMinor          int64
	Currency              string
	EffectiveDate         time.Time
	PayoutRef             string
}

func (p PayoutEntryInput) RemainingMinor() int64 {
	remaining := p.AmountMinor - p.MatchedMinor
	if remaining < 0 {
		return 0
	}
	return remaining
}

type PlannedBankMatch struct {
	BankEntryID uuid.UUID
	RuleID      uuid.UUID
	RuleVersion int
	Status      domain.MatchGroupStatus
	Evidence    json.RawMessage
	Matches     []PlannedBankMatchAllocation
}

type PlannedBankMatchAllocation struct {
	FinancialEntryID uuid.UUID
	AmountMinor      int64
	Evidence         json.RawMessage
}

type bankMatchEvidence struct {
	RuleID          uuid.UUID                 `json:"rule_id"`
	RuleVersion     int                       `json:"rule_version"`
	BankEntryID     uuid.UUID                 `json:"bank_entry_id"`
	BankReference   string                    `json:"bank_reference"`
	Currency        string                    `json:"currency"`
	BankAmountMinor int64                     `json:"bank_amount_minor"`
	AmountDiffMinor int64                     `json:"amount_diff_minor"`
	ReferenceMatch  bool                      `json:"reference_match"`
	Payouts         []bankMatchEvidencePayout `json:"payouts"`
}

type bankMatchEvidencePayout struct {
	FinancialEntryID uuid.UUID `json:"financial_entry_id"`
	PayoutRef        string    `json:"payout_ref,omitempty"`
	AmountMinor      int64     `json:"amount_minor"`
	RemainingMinor   int64     `json:"remaining_minor"`
	ReferenceMatch   bool      `json:"reference_match"`
}

func PlanBankMatches(rules []domain.MatchingRule, credits []BankCreditInput, payouts []PayoutEntryInput) ([]PlannedBankMatch, error) {
	exactRules := rulesOfType(rules, domain.MatchTypeExact)
	if len(exactRules) == 0 {
		return nil, nil
	}
	orderedCredits := append([]BankCreditInput(nil), credits...)
	sort.SliceStable(orderedCredits, func(i, j int) bool {
		if orderedCredits[i].EffectiveDate.Equal(orderedCredits[j].EffectiveDate) {
			return orderedCredits[i].BankEntryID.String() < orderedCredits[j].BankEntryID.String()
		}
		return orderedCredits[i].EffectiveDate.Before(orderedCredits[j].EffectiveDate)
	})
	orderedPayouts := append([]PayoutEntryInput(nil), payouts...)
	sort.SliceStable(orderedPayouts, func(i, j int) bool {
		if orderedPayouts[i].EffectiveDate.Equal(orderedPayouts[j].EffectiveDate) {
			return orderedPayouts[i].FinancialEntryID.String() < orderedPayouts[j].FinancialEntryID.String()
		}
		return orderedPayouts[i].EffectiveDate.Before(orderedPayouts[j].EffectiveDate)
	})
	remainingPayout := make(map[uuid.UUID]int64, len(orderedPayouts))
	for _, payout := range orderedPayouts {
		remainingPayout[payout.FinancialEntryID] = payout.RemainingMinor()
	}

	plans := make([]PlannedBankMatch, 0)
	for _, credit := range orderedCredits {
		remainingCredit := credit.RemainingMinor()
		if remainingCredit <= 0 {
			continue
		}
		candidates := make([]PayoutEntryInput, 0, len(orderedPayouts))
		for _, payout := range orderedPayouts {
			if remainingPayout[payout.FinancialEntryID] <= 0 || payout.Currency != credit.Currency {
				continue
			}
			candidates = append(candidates, payout)
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			leftRef := bankReferenceMatch(credit, candidates[i])
			rightRef := bankReferenceMatch(credit, candidates[j])
			if leftRef != rightRef {
				return leftRef
			}
			leftDiff := absInt64(credit.AmountMinor - candidates[i].AmountMinor)
			rightDiff := absInt64(credit.AmountMinor - candidates[j].AmountMinor)
			if leftDiff != rightDiff {
				return leftDiff < rightDiff
			}
			return candidates[i].EffectiveDate.Before(candidates[j].EffectiveDate)
		})
		if len(candidates) > maxBankCandidatesPerCredit {
			candidates = candidates[:maxBankCandidatesPerCredit]
		}

		matches := make([]PlannedBankMatchAllocation, 0)
		var ruleID uuid.UUID
		var ruleVersion int
		referenceMatched := false
		for _, payout := range candidates {
			if remainingCredit <= 0 {
				break
			}
			referenceMatch := bankReferenceMatch(credit, payout)
			values := bankPairValues(credit, payout, referenceMatch)
			rule, ok, err := EvaluateRuleSet(exactRules, values)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			amount := remainingPayout[payout.FinancialEntryID]
			if amount > remainingCredit {
				amount = remainingCredit
			}
			if amount <= 0 {
				continue
			}
			if ruleID == uuid.Nil {
				ruleID = rule.RuleID
				ruleVersion = rule.RuleVersion
			}
			allocationEvidence, err := bankAllocationEvidence(rule, credit, payout, amount)
			if err != nil {
				return nil, err
			}
			matches = append(matches, PlannedBankMatchAllocation{
				FinancialEntryID: payout.FinancialEntryID,
				AmountMinor:      amount,
				Evidence:         allocationEvidence,
			})
			remainingPayout[payout.FinancialEntryID] -= amount
			remainingCredit -= amount
			referenceMatched = referenceMatched || referenceMatch
		}
		if len(matches) == 0 {
			continue
		}
		evidence, err := bankMatchGroupEvidence(ruleID, ruleVersion, credit, referenceMatched, candidates, matches)
		if err != nil {
			return nil, err
		}
		status := domain.MatchGroupStatusPartiallyMatched
		if remainingCredit <= 0 {
			status = domain.MatchGroupStatusMatched
		}
		plans = append(plans, PlannedBankMatch{
			BankEntryID: credit.BankEntryID,
			RuleID:      ruleID,
			RuleVersion: ruleVersion,
			Status:      status,
			Evidence:    evidence,
			Matches:     matches,
		})
		if len(plans) >= maxBankMatchesPerRun {
			break
		}
	}
	return plans, nil
}

func bankPairValues(credit BankCreditInput, payout PayoutEntryInput, referenceMatch bool) map[string]any {
	days := int(credit.EffectiveDate.Sub(payout.EffectiveDate).Hours() / 24)
	if days < 0 {
		days = -days
	}
	return map[string]any{
		"reference_match":     referenceMatch,
		"currency_match":      credit.Currency == payout.Currency,
		"account_match":       true,
		"amount_diff_minor":   credit.AmountMinor - payout.AmountMinor,
		"days_diff":           days,
		"bank_reference":      credit.Reference,
		"payout_reference":    payout.PayoutRef,
		"bank_amount_minor":   credit.AmountMinor,
		"payout_amount_minor": payout.AmountMinor,
		"bank_entry_id":       credit.BankEntryID,
		"payout_entry_id":     payout.FinancialEntryID,
	}
}

func bankReferenceMatch(credit BankCreditInput, payout PayoutEntryInput) bool {
	reference := normalizeReference(credit.Reference)
	return reference != "" && reference == normalizeReference(payout.PayoutRef)
}

func bankAllocationEvidence(rule RuleMatch, credit BankCreditInput, payout PayoutEntryInput, amount int64) (json.RawMessage, error) {
	evidence, err := json.Marshal(map[string]any{
		"rule_id":            rule.RuleID,
		"rule_version":       rule.RuleVersion,
		"bank_entry_id":      credit.BankEntryID,
		"financial_entry_id": payout.FinancialEntryID,
		"payout_ref":         payout.PayoutRef,
		"amount_minor":       amount,
	})
	if err != nil {
		return nil, err
	}
	return evidence, nil
}

func bankMatchGroupEvidence(ruleID uuid.UUID, ruleVersion int, credit BankCreditInput, referenceMatch bool, payouts []PayoutEntryInput, matches []PlannedBankMatchAllocation) (json.RawMessage, error) {
	byID := make(map[uuid.UUID]PayoutEntryInput, len(payouts))
	for _, payout := range payouts {
		byID[payout.FinancialEntryID] = payout
	}
	summary := bankMatchEvidence{
		RuleID:          ruleID,
		RuleVersion:     ruleVersion,
		BankEntryID:     credit.BankEntryID,
		BankReference:   credit.Reference,
		Currency:        credit.Currency,
		BankAmountMinor: credit.AmountMinor,
		AmountDiffMinor: credit.AmountMinor - sumPlannedMatches(matches),
		ReferenceMatch:  referenceMatch,
		Payouts:         make([]bankMatchEvidencePayout, 0, len(matches)),
	}
	for _, match := range matches {
		payout := byID[match.FinancialEntryID]
		summary.Payouts = append(summary.Payouts, bankMatchEvidencePayout{
			FinancialEntryID: match.FinancialEntryID,
			PayoutRef:        payout.PayoutRef,
			AmountMinor:      payout.AmountMinor,
			RemainingMinor:   payout.RemainingMinor(),
			ReferenceMatch:   bankReferenceMatch(credit, payout),
		})
	}
	encoded, err := json.Marshal(summary)
	if err != nil {
		return nil, err
	}
	return encoded, nil
}

func sumPlannedMatches(matches []PlannedBankMatchAllocation) int64 {
	total := int64(0)
	for _, match := range matches {
		total += match.AmountMinor
	}
	return total
}
