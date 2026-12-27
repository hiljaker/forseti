package matching

import (
	"encoding/json"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

const (
	maxCandidateCandidatesPerExpected = 5
	maxCandidatesPerRun               = 500
	minCandidateScore                 = 50.0
)

type CandidatePlan struct {
	ExpectedPaymentID     uuid.UUID
	ProviderTransactionID uuid.UUID
	Score                 float64
	RuleID                uuid.UUID
	RuleVersion           int
	Evidence              json.RawMessage
}

type candidateScoreComponents struct {
	Amount    float64 `json:"amount"`
	Date      float64 `json:"date"`
	Reference float64 `json:"reference"`
}

type candidateEvidence struct {
	RuleID                 uuid.UUID                `json:"rule_id"`
	RuleVersion            int                      `json:"rule_version"`
	Score                  float64                  `json:"score"`
	Components             candidateScoreComponents `json:"components"`
	ExpectedPaymentID      uuid.UUID                `json:"expected_payment_id"`
	ProviderTransactionID  string                   `json:"provider_transaction_id"`
	ExpectedAmountMinor    int64                    `json:"expected_amount_minor"`
	TransactionAmountMinor int64                    `json:"transaction_amount_minor"`
	AmountDiffMinor        int64                    `json:"amount_diff_minor"`
	ReferenceMatch         bool                     `json:"reference_match"`
	DaysDiff               int                      `json:"days_diff"`
}

// PlanCandidates menghasilkan kandidat review manual. Kandidat tidak pernah
// auto-match; caller hanya menyimpan hasilnya.
func PlanCandidates(rules []domain.MatchingRule, expected []MatchExpectedInput, transactions []MatchTransactionInput, expectedRemaining, transactionRemaining map[uuid.UUID]int64) ([]CandidatePlan, error) {
	candidateRules := rulesOfType(rules, domain.MatchTypeCandidate)
	if len(candidateRules) == 0 {
		return nil, nil
	}

	plans := make([]CandidatePlan, 0)
	for _, payment := range expected {
		remainingExpected := expectedRemaining[payment.ID]
		if remainingExpected <= 0 {
			continue
		}
		perExpected := make([]CandidatePlan, 0, maxCandidateCandidatesPerExpected)
		for _, transaction := range transactions {
			if transactionRemaining[transaction.ID] <= 0 || transaction.Currency != payment.Currency {
				continue
			}
			referenceMatch := referencesMatch(payment, transaction)
			values := pairValues(payment, remainingExpected, transactionRemaining[transaction.ID], referenceMatch, transaction.OccurredAt)
			values["provider_transaction_id"] = transaction.ProviderTransactionID
			values["attempt_ref"] = transaction.AttemptRef
			values["provider_intent_ref"] = transaction.ProviderIntentRef
			values["transaction_occurred_at"] = transaction.OccurredAt.UTC().Format(time.RFC3339)
			rule, ok, err := EvaluateRuleSet(candidateRules, values)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			score, components := candidateScore(payment, remainingExpected, transaction, transactionRemaining[transaction.ID], referenceMatch)
			if score < minCandidateScore {
				continue
			}
			evidence, err := json.Marshal(candidateEvidence{
				RuleID:                 rule.RuleID,
				RuleVersion:            rule.RuleVersion,
				Score:                  score,
				Components:             components,
				ExpectedPaymentID:      payment.ID,
				ProviderTransactionID:  transaction.ProviderTransactionID,
				ExpectedAmountMinor:    remainingExpected,
				TransactionAmountMinor: transactionRemaining[transaction.ID],
				AmountDiffMinor:        remainingExpected - transactionRemaining[transaction.ID],
				ReferenceMatch:         referenceMatch,
				DaysDiff:               daysBetween(payment.DueAt, transaction.OccurredAt),
			})
			if err != nil {
				return nil, err
			}
			perExpected = append(perExpected, CandidatePlan{
				ExpectedPaymentID:     payment.ID,
				ProviderTransactionID: transaction.ID,
				Score:                 score,
				RuleID:                rule.RuleID,
				RuleVersion:           rule.RuleVersion,
				Evidence:              evidence,
			})
		}
		sort.SliceStable(perExpected, func(i, j int) bool {
			if perExpected[i].Score == perExpected[j].Score {
				return perExpected[i].ProviderTransactionID.String() < perExpected[j].ProviderTransactionID.String()
			}
			return perExpected[i].Score > perExpected[j].Score
		})
		if len(perExpected) > maxCandidateCandidatesPerExpected {
			perExpected = perExpected[:maxCandidateCandidatesPerExpected]
		}
		plans = append(plans, perExpected...)
		if len(plans) >= maxCandidatesPerRun {
			plans = plans[:maxCandidatesPerRun]
			break
		}
	}
	return plans, nil
}

func candidateScore(payment MatchExpectedInput, expectedAmount int64, transaction MatchTransactionInput, transactionAmount int64, referenceMatch bool) (float64, candidateScoreComponents) {
	amountSimilarity := 0.0
	if expectedAmount > 0 {
		diff := math.Abs(float64(expectedAmount - transactionAmount))
		ratio := diff / float64(expectedAmount)
		if ratio > 1 {
			ratio = 1
		}
		amountSimilarity = 1 - ratio
	}
	days := daysBetween(payment.DueAt, transaction.OccurredAt)
	dateSimilarity := 0.1
	switch {
	case days <= 1:
		dateSimilarity = 1
	case days <= 3:
		dateSimilarity = 0.7
	case days <= 7:
		dateSimilarity = 0.4
	}
	referenceSimilarity := 0.0
	if referenceMatch {
		referenceSimilarity = 1
	} else if hasReferenceOverlap(payment, transaction) {
		referenceSimilarity = 0.6
	}
	score := (0.5*amountSimilarity + 0.3*dateSimilarity + 0.2*referenceSimilarity) * 100
	score = math.Round(score*100) / 100
	return score, candidateScoreComponents{
		Amount:    amountSimilarity,
		Date:      dateSimilarity,
		Reference: referenceSimilarity,
	}
}

func hasReferenceOverlap(payment MatchExpectedInput, transaction MatchTransactionInput) bool {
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
			if candidate == "" {
				continue
			}
			if len(reference) >= 4 && len(candidate) >= 4 &&
				(contains(reference, candidate) || contains(candidate, reference)) {
				return true
			}
		}
	}
	return false
}

func contains(value, part string) bool {
	if len(part) > len(value) {
		return false
	}
	for index := 0; index+len(part) <= len(value); index++ {
		if value[index:index+len(part)] == part {
			return true
		}
	}
	return false
}

func daysBetween(left, right time.Time) int {
	diff := left.Sub(right)
	if diff < 0 {
		diff = -diff
	}
	return int(diff.Hours() / 24)
}
