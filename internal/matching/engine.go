package matching

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

// maxCandidatesPerExpected membatasi biaya evaluasi rule per expected payment.
// Kandidat diurutkan berdasarkan reference dan kedekatan nominal sebelum cap.
const maxCandidatesPerExpected = 200

// MatchExpectedInput adalah projection expected payment yang cukup untuk
// perencanaan match. AllocatedMinor adalah total allocation aktif/pending.
type MatchExpectedInput struct {
	ID                  uuid.UUID
	ProviderAccountID   uuid.UUID
	MerchantOrderRef    *string
	MerchantInvoiceRef  *string
	MerchantExpectedRef *string
	AmountMinor         int64
	AllocatedMinor      int64
	Currency            string
	DueAt               time.Time
}

func (e MatchExpectedInput) RemainingMinor() int64 {
	remaining := e.AmountMinor - e.AllocatedMinor
	if remaining < 0 {
		return 0
	}
	return remaining
}

// MatchTransactionInput adalah projection provider transaction, termasuk
// reference dari payment attempt jika ada.
type MatchTransactionInput struct {
	ID                          uuid.UUID
	ProviderTransactionID       string
	ParentProviderTransactionID *string
	AttemptRef                  string
	ProviderIntentRef           string
	AmountMinor                 int64
	AllocatedMinor              int64
	Currency                    string
	OccurredAt                  time.Time
}

func (t MatchTransactionInput) RemainingMinor() int64 {
	remaining := t.AmountMinor - t.AllocatedMinor
	if remaining < 0 {
		return 0
	}
	return remaining
}

type PlannedAllocation struct {
	ProviderTransactionID uuid.UUID
	AmountMinor           int64
	Evidence              json.RawMessage
}

type PlannedMatch struct {
	ExpectedPaymentID uuid.UUID
	RuleID            uuid.UUID
	RuleVersion       int
	Status            domain.MatchGroupStatus
	Evidence          json.RawMessage
	Allocations       []PlannedAllocation
}

type plannedMatchEvidence struct {
	RuleID              uuid.UUID                         `json:"rule_id"`
	RuleVersion         int                               `json:"rule_version"`
	MatchType           domain.MatchType                  `json:"match_type"`
	ExpectedPaymentID   uuid.UUID                         `json:"expected_payment_id"`
	ProviderAccountID   uuid.UUID                         `json:"provider_account_id"`
	Currency            string                            `json:"currency"`
	ExpectedAmountMinor int64                             `json:"expected_amount_minor"`
	AllocatedBefore     int64                             `json:"allocated_before_minor"`
	AmountDiffMinor     int64                             `json:"amount_diff_minor"`
	ReferenceMatch      bool                              `json:"reference_match"`
	TransactionCount    int                               `json:"transaction_count"`
	Transactions        []plannedMatchEvidenceTransaction `json:"transactions"`
	Rule                json.RawMessage                   `json:"rule_conditions"`
}

type plannedMatchEvidenceTransaction struct {
	ProviderTransactionID string `json:"provider_transaction_id"`
	AmountMinor           int64  `json:"amount_minor"`
	RemainingMinor        int64  `json:"remaining_minor"`
	ReferenceMatch        bool   `json:"reference_match"`
}

// Plan menghasilkan rencana match murni tanpa menulis database. Deterministic
// match diprioritaskan melalui rule exact. Group match hanya dipakai jika rule
// group cocok dengan agregat transaksi yang berbagi reference.
//
// Context rule yang tersedia:
// reference_match, account_match, currency_match, amount_diff_minor,
// amount_match, transaction_count, expected_amount_minor,
// transaction_amount_minor, days_diff, merchant_order_ref,
// merchant_invoice_ref, merchant_expected_ref, provider_transaction_id,
// attempt_ref, provider_intent_ref, expected_due_at, transaction_occurred_at.
func Plan(rules []domain.MatchingRule, expected []MatchExpectedInput, transactions []MatchTransactionInput) ([]PlannedMatch, error) {
	exactRules := rulesOfType(rules, domain.MatchTypeExact)
	groupRules := rulesOfType(rules, domain.MatchTypeGroup)
	if len(exactRules) == 0 && len(groupRules) == 0 {
		return nil, nil
	}

	orderedExpected := append([]MatchExpectedInput(nil), expected...)
	sort.SliceStable(orderedExpected, func(i, j int) bool {
		if orderedExpected[i].DueAt.Equal(orderedExpected[j].DueAt) {
			return orderedExpected[i].ID.String() < orderedExpected[j].ID.String()
		}
		return orderedExpected[i].DueAt.Before(orderedExpected[j].DueAt)
	})

	orderedTransactions := append([]MatchTransactionInput(nil), transactions...)
	sort.SliceStable(orderedTransactions, func(i, j int) bool {
		if orderedTransactions[i].OccurredAt.Equal(orderedTransactions[j].OccurredAt) {
			return orderedTransactions[i].ID.String() < orderedTransactions[j].ID.String()
		}
		return orderedTransactions[i].OccurredAt.Before(orderedTransactions[j].OccurredAt)
	})

	remainingByTransaction := make(map[uuid.UUID]int64, len(orderedTransactions))
	for _, transaction := range orderedTransactions {
		remainingByTransaction[transaction.ID] = transaction.RemainingMinor()
	}

	plans := make([]PlannedMatch, 0)
	for _, payment := range orderedExpected {
		expectedRemaining := payment.RemainingMinor()
		if expectedRemaining <= 0 {
			continue
		}

		candidates := make([]MatchTransactionInput, 0, len(orderedTransactions))
		for _, transaction := range orderedTransactions {
			if remainingByTransaction[transaction.ID] <= 0 || transaction.Currency != payment.Currency {
				continue
			}
			candidates = append(candidates, transaction)
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			leftMatch := referencesMatch(payment, candidates[i])
			rightMatch := referencesMatch(payment, candidates[j])
			if leftMatch != rightMatch {
				return leftMatch
			}
			leftDiff := absInt64(expectedRemaining - remainingByTransaction[candidates[i].ID])
			rightDiff := absInt64(expectedRemaining - remainingByTransaction[candidates[j].ID])
			if leftDiff != rightDiff {
				return leftDiff < rightDiff
			}
			return candidates[i].OccurredAt.Before(candidates[j].OccurredAt)
		})
		if len(candidates) > maxCandidatesPerExpected {
			candidates = candidates[:maxCandidatesPerExpected]
		}

		planned, err := planGroup(groupRules, payment, expectedRemaining, candidates, remainingByTransaction)
		if err != nil {
			return nil, err
		}
		if planned != nil {
			applyPlan(remainingByTransaction, *planned)
			plans = append(plans, *planned)
			continue
		}

		planned, err = planExact(exactRules, payment, expectedRemaining, candidates, remainingByTransaction)
		if err != nil {
			return nil, err
		}
		if planned != nil {
			applyPlan(remainingByTransaction, *planned)
			plans = append(plans, *planned)
		}
	}
	return plans, nil
}

func planGroup(rules []domain.MatchingRule, payment MatchExpectedInput, expectedRemaining int64, candidates []MatchTransactionInput, remaining map[uuid.UUID]int64) (*PlannedMatch, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	referenceCandidates := make([]MatchTransactionInput, 0, len(candidates))
	var totalAvailable int64
	for _, transaction := range candidates {
		if !referencesMatch(payment, transaction) {
			continue
		}
		referenceCandidates = append(referenceCandidates, transaction)
		totalAvailable += remaining[transaction.ID]
	}
	if len(referenceCandidates) == 0 {
		return nil, nil
	}
	if totalAvailable > expectedRemaining {
		totalAvailable = expectedRemaining
	}

	lastOccurredAt := referenceCandidates[len(referenceCandidates)-1].OccurredAt
	values := pairValues(payment, expectedRemaining, totalAvailable, true, lastOccurredAt)
	values["transaction_count"] = len(referenceCandidates)
	values["transaction_occurred_at"] = lastOccurredAt.UTC().Format(time.RFC3339)
	rule, ok, err := EvaluateRuleSet(rules, values)
	if err != nil || !ok {
		return nil, err
	}

	evidence, err := buildEvidence(rule, payment, expectedRemaining, totalAvailable, true, referenceCandidates, remaining)
	if err != nil {
		return nil, err
	}
	allocations := make([]PlannedAllocation, 0, len(referenceCandidates))
	left := expectedRemaining
	for _, transaction := range referenceCandidates {
		if left <= 0 {
			break
		}
		amount := remaining[transaction.ID]
		if amount > left {
			amount = left
		}
		allocationEvidence, err := buildAllocationEvidence(rule, payment, transaction, amount)
		if err != nil {
			return nil, err
		}
		allocations = append(allocations, PlannedAllocation{
			ProviderTransactionID: transaction.ID,
			AmountMinor:           amount,
			Evidence:              allocationEvidence,
		})
		left -= amount
	}
	if len(allocations) == 0 {
		return nil, nil
	}
	status := domain.MatchGroupStatusPartiallyMatched
	if left <= 0 {
		status = domain.MatchGroupStatusMatched
	}
	return &PlannedMatch{
		ExpectedPaymentID: payment.ID,
		RuleID:            rule.RuleID,
		RuleVersion:       rule.RuleVersion,
		Status:            status,
		Evidence:          evidence,
		Allocations:       allocations,
	}, nil
}

func planExact(rules []domain.MatchingRule, payment MatchExpectedInput, expectedRemaining int64, candidates []MatchTransactionInput, remaining map[uuid.UUID]int64) (*PlannedMatch, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	for _, transaction := range candidates {
		transactionRemaining := remaining[transaction.ID]
		if transactionRemaining <= 0 {
			continue
		}
		referenceMatch := referencesMatch(payment, transaction)
		values := pairValues(payment, expectedRemaining, transactionRemaining, referenceMatch, transaction.OccurredAt)
		values["provider_transaction_id"] = transaction.ProviderTransactionID
		values["attempt_ref"] = transaction.AttemptRef
		values["provider_intent_ref"] = transaction.ProviderIntentRef
		values["transaction_occurred_at"] = transaction.OccurredAt.UTC().Format(time.RFC3339)
		rule, ok, err := EvaluateRuleSet(rules, values)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		amount := transactionRemaining
		if amount > expectedRemaining {
			amount = expectedRemaining
		}
		evidence, err := buildEvidence(rule, payment, expectedRemaining, transactionRemaining, referenceMatch, []MatchTransactionInput{transaction}, remaining)
		if err != nil {
			return nil, err
		}
		allocationEvidence, err := buildAllocationEvidence(rule, payment, transaction, amount)
		if err != nil {
			return nil, err
		}
		status := domain.MatchGroupStatusPartiallyMatched
		if amount >= expectedRemaining {
			status = domain.MatchGroupStatusMatched
		}
		return &PlannedMatch{
			ExpectedPaymentID: payment.ID,
			RuleID:            rule.RuleID,
			RuleVersion:       rule.RuleVersion,
			Status:            status,
			Evidence:          evidence,
			Allocations: []PlannedAllocation{{
				ProviderTransactionID: transaction.ID,
				AmountMinor:           amount,
				Evidence:              allocationEvidence,
			}},
		}, nil
	}
	return nil, nil
}

func applyPlan(remaining map[uuid.UUID]int64, plan PlannedMatch) {
	for _, allocation := range plan.Allocations {
		remaining[allocation.ProviderTransactionID] -= allocation.AmountMinor
		if remaining[allocation.ProviderTransactionID] < 0 {
			remaining[allocation.ProviderTransactionID] = 0
		}
	}
}

func rulesOfType(rules []domain.MatchingRule, matchType domain.MatchType) []domain.MatchingRule {
	filtered := make([]domain.MatchingRule, 0, len(rules))
	for _, rule := range rules {
		if rule.MatchType == matchType && rule.Status == domain.ConfigStatusActive {
			filtered = append(filtered, rule)
		}
	}
	return filtered
}

func pairValues(payment MatchExpectedInput, expectedRemaining, transactionAmount int64, referenceMatch bool, occurredAt time.Time) map[string]any {
	diff := expectedRemaining - transactionAmount
	daysDiff := int(math.Abs(occurredAt.Sub(payment.DueAt).Hours() / 24))
	return map[string]any{
		"reference_match":          referenceMatch,
		"account_match":            true,
		"currency_match":           true,
		"amount_diff_minor":        diff,
		"amount_match":             diff == 0,
		"expected_amount_minor":    expectedRemaining,
		"transaction_amount_minor": transactionAmount,
		"days_diff":                daysDiff,
		"merchant_order_ref":       stringValue(payment.MerchantOrderRef),
		"merchant_invoice_ref":     stringValue(payment.MerchantInvoiceRef),
		"merchant_expected_ref":    stringValue(payment.MerchantExpectedRef),
		"expected_due_at":          payment.DueAt.UTC().Format(time.RFC3339),
	}
}

func buildEvidence(rule RuleMatch, payment MatchExpectedInput, expectedRemaining, transactionAmount int64, referenceMatch bool, transactions []MatchTransactionInput, remaining map[uuid.UUID]int64) (json.RawMessage, error) {
	summary := plannedMatchEvidence{
		RuleID:              rule.RuleID,
		RuleVersion:         rule.RuleVersion,
		MatchType:           rule.MatchType,
		ExpectedPaymentID:   payment.ID,
		ProviderAccountID:   payment.ProviderAccountID,
		Currency:            payment.Currency,
		ExpectedAmountMinor: expectedRemaining,
		AllocatedBefore:     payment.AllocatedMinor,
		AmountDiffMinor:     expectedRemaining - transactionAmount,
		ReferenceMatch:      referenceMatch,
		TransactionCount:    len(transactions),
		Transactions:        make([]plannedMatchEvidenceTransaction, 0, len(transactions)),
		Rule:                rule.Evidence,
	}
	for _, transaction := range transactions {
		summary.Transactions = append(summary.Transactions, plannedMatchEvidenceTransaction{
			ProviderTransactionID: transaction.ProviderTransactionID,
			AmountMinor:           transaction.AmountMinor,
			RemainingMinor:        remaining[transaction.ID],
			ReferenceMatch:        referenceMatch,
		})
	}
	encoded, err := json.Marshal(summary)
	if err != nil {
		return nil, fmt.Errorf("marshal match evidence: %w", err)
	}
	return encoded, nil
}

type allocationEvidence struct {
	RuleID                uuid.UUID `json:"rule_id"`
	RuleVersion           int       `json:"rule_version"`
	ExpectedPaymentID     uuid.UUID `json:"expected_payment_id"`
	ProviderTransactionID string    `json:"provider_transaction_id"`
	AmountMinor           int64     `json:"amount_minor"`
}

func buildAllocationEvidence(rule RuleMatch, payment MatchExpectedInput, transaction MatchTransactionInput, amount int64) (json.RawMessage, error) {
	encoded, err := json.Marshal(allocationEvidence{
		RuleID:                rule.RuleID,
		RuleVersion:           rule.RuleVersion,
		ExpectedPaymentID:     payment.ID,
		ProviderTransactionID: transaction.ProviderTransactionID,
		AmountMinor:           amount,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal allocation evidence: %w", err)
	}
	return encoded, nil
}

func referencesMatch(payment MatchExpectedInput, transaction MatchTransactionInput) bool {
	references := []string{
		normalizeReference(stringValue(payment.MerchantOrderRef)),
		normalizeReference(stringValue(payment.MerchantInvoiceRef)),
		normalizeReference(stringValue(payment.MerchantExpectedRef)),
	}
	candidates := []string{
		normalizeReference(transaction.ProviderTransactionID),
		normalizeReference(stringValue(transaction.ParentProviderTransactionID)),
		normalizeReference(transaction.AttemptRef),
		normalizeReference(transaction.ProviderIntentRef),
	}
	for _, reference := range references {
		if reference == "" {
			continue
		}
		for _, candidate := range candidates {
			if candidate != "" && reference == candidate {
				return true
			}
		}
	}
	return false
}

func normalizeReference(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func absInt64(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}
