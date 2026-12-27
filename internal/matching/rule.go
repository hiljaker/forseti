package matching

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

var ErrInvalidRule = errors.New("matching: invalid rule")

type RuleMatch struct {
	RuleID         uuid.UUID
	RuleVersion    int
	Priority       int
	MatchType      domain.MatchType
	ToleranceMinor int64
	Evidence       json.RawMessage
}

type conditionEvidence struct {
	Field    string          `json:"field"`
	Operator string          `json:"operator"`
	Value    json.RawMessage `json:"value"`
	Actual   any             `json:"actual,omitempty"`
	Matched  bool            `json:"matched"`
}

type matchEvidence struct {
	RuleID         uuid.UUID           `json:"rule_id"`
	RuleVersion    int                 `json:"rule_version"`
	Priority       int                 `json:"priority"`
	MatchType      domain.MatchType    `json:"match_type"`
	ToleranceMinor int64               `json:"tolerance_minor"`
	AmountDiff     *float64            `json:"amount_diff_minor,omitempty"`
	Conditions     []conditionEvidence `json:"conditions"`
}

// EvaluateRuleSet mengembalikan rule pertama yang cocok berdasarkan priority
// menaik. Semua kondisi dalam satu rule bersifat AND. Context field yang tidak
// ada membuat kondisi false; rule yang malformed menghasilkan error.
func EvaluateRuleSet(rules []domain.MatchingRule, values map[string]any) (RuleMatch, bool, error) {
	ordered := append([]domain.MatchingRule(nil), rules...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Priority == ordered[j].Priority {
			return ordered[i].ID.String() < ordered[j].ID.String()
		}
		return ordered[i].Priority < ordered[j].Priority
	})

	for _, rule := range ordered {
		matched, evidence, err := evaluateRule(rule, values)
		if err != nil {
			return RuleMatch{}, false, err
		}
		if !matched {
			continue
		}
		rawEvidence, err := json.Marshal(evidence)
		if err != nil {
			return RuleMatch{}, false, fmt.Errorf("marshal rule evidence: %w", err)
		}
		return RuleMatch{
			RuleID:         rule.ID,
			RuleVersion:    rule.Version,
			Priority:       rule.Priority,
			MatchType:      rule.MatchType,
			ToleranceMinor: rule.ToleranceMinor,
			Evidence:       rawEvidence,
		}, true, nil
	}
	return RuleMatch{}, false, nil
}

func evaluateRule(rule domain.MatchingRule, values map[string]any) (bool, matchEvidence, error) {
	var conditions []domain.RuleCondition
	if err := json.Unmarshal(rule.Conditions, &conditions); err != nil {
		return false, matchEvidence{}, fmt.Errorf("%w: rule %s conditions: %v", ErrInvalidRule, rule.ID, err)
	}
	evidence := matchEvidence{
		RuleID:         rule.ID,
		RuleVersion:    rule.Version,
		Priority:       rule.Priority,
		MatchType:      rule.MatchType,
		ToleranceMinor: rule.ToleranceMinor,
		Conditions:     make([]conditionEvidence, 0, len(conditions)),
	}
	if diff, ok := numericValue(values["amount_diff_minor"]); ok {
		evidence.AmountDiff = &diff
		if rule.ToleranceMinor > 0 && math.Abs(diff) > float64(rule.ToleranceMinor) {
			for _, condition := range conditions {
				evidence.Conditions = append(evidence.Conditions, conditionEvidence{
					Field:    condition.Field,
					Operator: condition.Operator,
					Value:    condition.Value,
					Actual:   values[condition.Field],
					Matched:  false,
				})
			}
			return false, evidence, nil
		}
	}

	for _, condition := range conditions {
		actual := values[condition.Field]
		matched, err := evaluateCondition(condition, actual)
		if err != nil {
			return false, matchEvidence{}, fmt.Errorf("%w: rule %s condition %s: %v", ErrInvalidRule, rule.ID, condition.Field, err)
		}
		evidence.Conditions = append(evidence.Conditions, conditionEvidence{
			Field:    condition.Field,
			Operator: condition.Operator,
			Value:    condition.Value,
			Actual:   actual,
			Matched:  matched,
		})
		if !matched {
			return false, evidence, nil
		}
	}
	return true, evidence, nil
}

func evaluateCondition(condition domain.RuleCondition, actual any) (bool, error) {
	if actual == nil {
		return false, nil
	}
	var expected any
	if err := json.Unmarshal(condition.Value, &expected); err != nil {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(condition.Operator)) {
	case "eq":
		return valuesEqual(actual, expected), nil
	case "neq":
		return !valuesEqual(actual, expected), nil
	case "in":
		items, ok := expected.([]any)
		if !ok {
			return false, errors.New("value must be an array")
		}
		for _, item := range items {
			if valuesEqual(actual, item) {
				return true, nil
			}
		}
		return false, nil
	case "contains":
		return containsValue(actual, expected)
	case "starts_with":
		actualText, ok := actual.(string)
		expectedText, okText := expected.(string)
		if !ok || !okText {
			return false, errors.New("contains/starts_with requires strings")
		}
		return strings.HasPrefix(actualText, expectedText), nil
	case "gte", "lte":
		actualNumber, okActual := numericValue(actual)
		expectedNumber, okExpected := numericValue(expected)
		if !okActual || !okExpected {
			return false, errors.New("comparison requires numbers")
		}
		if condition.Operator == "gte" {
			return actualNumber >= expectedNumber, nil
		}
		return actualNumber <= expectedNumber, nil
	case "abs_diff_lte":
		actualNumber, okActual := numericValue(actual)
		threshold, okExpected := numericValue(expected)
		if !okActual || !okExpected || threshold < 0 {
			return false, errors.New("abs_diff_lte requires numeric actual and non-negative threshold")
		}
		return math.Abs(actualNumber) <= threshold, nil
	default:
		return false, fmt.Errorf("unknown operator %q", condition.Operator)
	}
}

func valuesEqual(left, right any) bool {
	leftNumber, leftOK := numericValue(left)
	rightNumber, rightOK := numericValue(right)
	if leftOK && rightOK {
		return leftNumber == rightNumber
	}
	return reflect.DeepEqual(left, right)
}

func containsValue(actual, expected any) (bool, error) {
	switch value := actual.(type) {
	case string:
		expectedText, ok := expected.(string)
		if !ok {
			return false, errors.New("contains with string actual requires string value")
		}
		return strings.Contains(value, expectedText), nil
	case []any:
		for _, item := range value {
			if valuesEqual(item, expected) {
				return true, nil
			}
		}
		return false, nil
	default:
		return false, errors.New("contains requires string or array actual")
	}
}

func numericValue(value any) (float64, bool) {
	switch number := value.(type) {
	case int:
		return float64(number), true
	case int32:
		return float64(number), true
	case int64:
		return float64(number), true
	case uint:
		return float64(number), true
	case uint32:
		return float64(number), true
	case uint64:
		return float64(number), true
	case float32:
		return float64(number), true
	case float64:
		return number, true
	case json.Number:
		parsed, err := number.Float64()
		return parsed, err == nil
	default:
		return 0, false
	}
}

type canonicalRule struct {
	RuleID         uuid.UUID              `json:"rule_id"`
	Version        int                    `json:"version"`
	Layer          domain.RuleLayer       `json:"layer"`
	Priority       int                    `json:"priority"`
	MatchType      domain.MatchType       `json:"match_type"`
	ToleranceMinor int64                  `json:"tolerance_minor"`
	Conditions     []domain.RuleCondition `json:"conditions"`
}

// RuleSetHash menghitung hash kanonik dari set rule aktif. Hasilnya stabil
// terhadap urutan input dan siap disimpan saat reconciliation run dibuat.
func RuleSetHash(rules []domain.MatchingRule) (string, error) {
	canonical := make([]canonicalRule, 0, len(rules))
	for _, rule := range rules {
		var conditions []domain.RuleCondition
		if err := json.Unmarshal(rule.Conditions, &conditions); err != nil {
			return "", fmt.Errorf("%w: rule %s conditions: %v", ErrInvalidRule, rule.ID, err)
		}
		canonical = append(canonical, canonicalRule{
			RuleID:         rule.ID,
			Version:        rule.Version,
			Layer:          rule.Layer,
			Priority:       rule.Priority,
			MatchType:      rule.MatchType,
			ToleranceMinor: rule.ToleranceMinor,
			Conditions:     conditions,
		})
	}
	sort.SliceStable(canonical, func(i, j int) bool {
		if canonical[i].Priority == canonical[j].Priority {
			return canonical[i].RuleID.String() < canonical[j].RuleID.String()
		}
		return canonical[i].Priority < canonical[j].Priority
	})
	encoded, err := json.Marshal(canonical)
	if err != nil {
		return "", fmt.Errorf("marshal canonical rules: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
