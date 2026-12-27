package matching

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

func testRule(priority int, conditions string) domain.MatchingRule {
	return domain.MatchingRule{
		ID:             uuid.New(),
		Layer:          domain.RuleLayerPayment,
		Name:           "rule",
		Priority:       priority,
		Version:        1,
		Conditions:     json.RawMessage(conditions),
		MatchType:      domain.MatchTypeExact,
		ToleranceMinor: 0,
		Status:         domain.ConfigStatusActive,
	}
}

func TestEvaluateRuleSetPriority(t *testing.T) {
	second := testRule(2, `[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]`)
	first := testRule(1, `[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]`)
	match, ok, err := EvaluateRuleSet([]domain.MatchingRule{second, first}, map[string]any{"merchant_order_ref": "ORD-1"})
	if err != nil {
		t.Fatalf("EvaluateRuleSet() error = %v", err)
	}
	if !ok || match.RuleID != first.ID || match.Priority != 1 {
		t.Errorf("match = %+v ok=%v, want first rule", match, ok)
	}
}

func TestEvaluateRuleSetConditionsAreAnd(t *testing.T) {
	rule := testRule(1, `[
		{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"},
		{"field":"amount_minor","operator":"gte","value":1000}
	]`)
	if _, ok, err := EvaluateRuleSet([]domain.MatchingRule{rule}, map[string]any{
		"merchant_order_ref": "ORD-1",
		"amount_minor":       int64(1000),
	}); err != nil || !ok {
		t.Errorf("matching AND error=%v ok=%v, want match", err, ok)
	}
	if _, ok, err := EvaluateRuleSet([]domain.MatchingRule{rule}, map[string]any{
		"merchant_order_ref": "ORD-1",
		"amount_minor":       int64(999),
	}); err != nil || ok {
		t.Errorf("failing AND error=%v ok=%v, want no match", err, ok)
	}
	if _, ok, err := EvaluateRuleSet([]domain.MatchingRule{rule}, map[string]any{
		"merchant_order_ref": "ORD-1",
	}); err != nil || ok {
		t.Errorf("missing field error=%v ok=%v, want no match", err, ok)
	}
}

func TestEvaluateRuleSetOperators(t *testing.T) {
	tests := []struct {
		name      string
		condition string
		values    map[string]any
		wantMatch bool
	}{
		{name: "eq", condition: `{"field":"status","operator":"eq","value":"paid"}`, values: map[string]any{"status": "paid"}, wantMatch: true},
		{name: "neq", condition: `{"field":"status","operator":"neq","value":"open"}`, values: map[string]any{"status": "paid"}, wantMatch: true},
		{name: "in", condition: `{"field":"method","operator":"in","value":["va","qris"]}`, values: map[string]any{"method": "qris"}, wantMatch: true},
		{name: "contains string", condition: `{"field":"reference","operator":"contains","value":"INV"}`, values: map[string]any{"reference": "PAY-INV-1"}, wantMatch: true},
		{name: "starts_with", condition: `{"field":"reference","operator":"starts_with","value":"PAY"}`, values: map[string]any{"reference": "PAY-INV-1"}, wantMatch: true},
		{name: "gte", condition: `{"field":"amount_minor","operator":"gte","value":1000}`, values: map[string]any{"amount_minor": int64(1000)}, wantMatch: true},
		{name: "lte", condition: `{"field":"amount_minor","operator":"lte","value":1000}`, values: map[string]any{"amount_minor": int64(1000)}, wantMatch: true},
		{name: "abs_diff_lte", condition: `{"field":"amount_diff_minor","operator":"abs_diff_lte","value":100}`, values: map[string]any{"amount_diff_minor": int64(-50)}, wantMatch: true},
		{name: "abs_diff_lte false", condition: `{"field":"amount_diff_minor","operator":"abs_diff_lte","value":100}`, values: map[string]any{"amount_diff_minor": int64(-150)}, wantMatch: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rule := testRule(1, `[`+test.condition+`]`)
			_, ok, err := EvaluateRuleSet([]domain.MatchingRule{rule}, test.values)
			if err != nil {
				t.Fatalf("EvaluateRuleSet() error = %v", err)
			}
			if ok != test.wantMatch {
				t.Errorf("match = %v, want %v", ok, test.wantMatch)
			}
		})
	}
}

func TestEvaluateRuleSetTolerance(t *testing.T) {
	rule := testRule(1, `[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]`)
	rule.ToleranceMinor = 100
	if _, ok, err := EvaluateRuleSet([]domain.MatchingRule{rule}, map[string]any{
		"merchant_order_ref": "ORD-1",
		"amount_diff_minor":  int64(50),
	}); err != nil || !ok {
		t.Errorf("within tolerance error=%v ok=%v, want match", err, ok)
	}
	if _, ok, err := EvaluateRuleSet([]domain.MatchingRule{rule}, map[string]any{
		"merchant_order_ref": "ORD-1",
		"amount_diff_minor":  int64(150),
	}); err != nil || ok {
		t.Errorf("outside tolerance error=%v ok=%v, want no match", err, ok)
	}
}

func TestEvaluateRuleSetNoMatchAndMalformed(t *testing.T) {
	rule := testRule(1, `[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]`)
	if _, ok, err := EvaluateRuleSet([]domain.MatchingRule{rule}, map[string]any{"merchant_order_ref": "ORD-2"}); err != nil || ok {
		t.Errorf("no match error=%v ok=%v", err, ok)
	}
	malformed := testRule(1, `not-json`)
	if _, _, err := EvaluateRuleSet([]domain.MatchingRule{malformed}, nil); !errors.Is(err, ErrInvalidRule) {
		t.Errorf("malformed error = %v, want ErrInvalidRule", err)
	}
}

func TestRuleSetHash(t *testing.T) {
	first := testRule(1, `[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]`)
	second := testRule(2, `[{"field":"amount_minor","operator":"gte","value":1000}]`)
	hash, err := RuleSetHash([]domain.MatchingRule{second, first})
	if err != nil {
		t.Fatalf("RuleSetHash() error = %v", err)
	}
	reordered, err := RuleSetHash([]domain.MatchingRule{first, second})
	if err != nil {
		t.Fatalf("RuleSetHash(reordered) error = %v", err)
	}
	if hash != reordered {
		t.Errorf("hash changed with input order: %s vs %s", hash, reordered)
	}
	first.Version = 2
	changed, err := RuleSetHash([]domain.MatchingRule{first, second})
	if err != nil {
		t.Fatalf("RuleSetHash(changed) error = %v", err)
	}
	if changed == hash {
		t.Error("hash did not change after version change")
	}
}
