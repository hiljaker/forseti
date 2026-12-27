package configuration

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var allowedRuleOperators = map[string]struct{}{
	"eq":           {},
	"neq":          {},
	"in":           {},
	"contains":     {},
	"starts_with":  {},
	"gte":          {},
	"lte":          {},
	"abs_diff_lte": {},
}

type CreateMatchingRuleInput struct {
	Layer          string
	Name           string
	Priority       int
	Conditions     json.RawMessage
	MatchType      string
	ToleranceMinor int64
}

type UpdateMatchingRuleInput struct {
	Status         *string
	Layer          *string
	Name           *string
	Priority       *int
	Conditions     *json.RawMessage
	MatchType      *string
	ToleranceMinor *int64
}

func (s *Service) ListMatchingRules(ctx context.Context, tenant repository.Tenant, layer string) ([]domain.MatchingRule, error) {
	normalizedLayer := strings.ToLower(strings.TrimSpace(layer))
	if normalizedLayer != "" && !validRuleLayer(normalizedLayer) {
		return nil, &ValidationError{Fields: []FieldError{{Field: "layer", Message: "must be payment, settlement, or bank"}}}
	}
	return s.store.ListMatchingRules(ctx, repository.ListMatchingRulesParams{
		Tenant: tenant,
		Layer:  normalizedLayer,
	})
}

func (s *Service) CreateMatchingRule(ctx context.Context, tenant repository.Tenant, audit AuditInfo, input CreateMatchingRuleInput) (domain.MatchingRule, error) {
	fields := make([]FieldError, 0, 5)

	layer := strings.ToLower(strings.TrimSpace(input.Layer))
	if !validRuleLayer(layer) {
		fields = append(fields, FieldError{Field: "layer", Message: "must be payment, settlement, or bank"})
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		fields = append(fields, FieldError{Field: "name", Message: "is required"})
	}
	if input.Priority <= 0 || input.Priority > math.MaxInt32 {
		fields = append(fields, FieldError{Field: "priority", Message: "must be between 1 and 2147483647"})
	}

	matchType := strings.ToLower(strings.TrimSpace(input.MatchType))
	switch domain.MatchType(matchType) {
	case domain.MatchTypeExact, domain.MatchTypeGroup, domain.MatchTypeCandidate:
	default:
		fields = append(fields, FieldError{Field: "match_type", Message: "must be exact, group, or candidate"})
	}
	if input.ToleranceMinor < 0 {
		fields = append(fields, FieldError{Field: "tolerance_minor", Message: "must be greater than or equal to 0"})
	}

	conditions, conditionErr := validateRuleConditions(input.Conditions)
	if conditionErr != nil {
		fields = append(fields, *conditionErr)
	}

	if len(fields) > 0 {
		return domain.MatchingRule{}, &ValidationError{Fields: fields}
	}

	return s.store.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:         tenant,
		Layer:          domain.RuleLayer(layer),
		Name:           name,
		Priority:       input.Priority,
		Conditions:     conditions,
		MatchType:      domain.MatchType(matchType),
		ToleranceMinor: input.ToleranceMinor,
		Audit:          repositoryAudit(audit),
	})
}

func (s *Service) UpdateMatchingRule(ctx context.Context, tenant repository.Tenant, audit AuditInfo, ruleID uuid.UUID, input UpdateMatchingRuleInput) (domain.MatchingRule, error) {
	if hasMatchingRuleValueChanges(input) {
		return domain.MatchingRule{}, ErrImmutable
	}
	if input.Status == nil {
		return domain.MatchingRule{}, &ValidationError{Fields: []FieldError{{Field: "body", Message: "status is required"}}}
	}

	status := domain.ConfigStatus(strings.ToLower(strings.TrimSpace(*input.Status)))
	if status != domain.ConfigStatusActive && status != domain.ConfigStatusInactive {
		return domain.MatchingRule{}, &ValidationError{Fields: []FieldError{{Field: "status", Message: "must be active or inactive"}}}
	}

	return s.store.UpdateMatchingRuleStatus(ctx, repository.UpdateMatchingRuleStatusParams{
		Tenant: tenant,
		ID:     ruleID,
		Status: status,
		Audit:  repositoryAudit(audit),
	})
}

func validateRuleConditions(raw json.RawMessage) (json.RawMessage, *FieldError) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return json.RawMessage(`[]`), nil
	}

	var conditions []domain.RuleCondition
	if err := json.Unmarshal(raw, &conditions); err != nil {
		return nil, &FieldError{Field: "conditions", Message: "must be an array of {field, operator, value}"}
	}
	for index, condition := range conditions {
		if strings.TrimSpace(condition.Field) == "" {
			return nil, &FieldError{Field: "conditions", Message: "field is required at index " + strconv.Itoa(index)}
		}
		if _, ok := allowedRuleOperators[condition.Operator]; !ok {
			return nil, &FieldError{Field: "conditions", Message: "unknown operator at index " + strconv.Itoa(index)}
		}
		value := bytes.TrimSpace(condition.Value)
		if len(value) == 0 || string(value) == "null" {
			return nil, &FieldError{Field: "conditions", Message: "value is required at index " + strconv.Itoa(index)}
		}
	}

	canonical, err := json.Marshal(conditions)
	if err != nil {
		return nil, &FieldError{Field: "conditions", Message: "is invalid"}
	}
	return canonical, nil
}

func validRuleLayer(layer string) bool {
	switch domain.RuleLayer(layer) {
	case domain.RuleLayerPayment, domain.RuleLayerSettlement, domain.RuleLayerBank:
		return true
	default:
		return false
	}
}

func hasMatchingRuleValueChanges(input UpdateMatchingRuleInput) bool {
	return input.Layer != nil ||
		input.Name != nil ||
		input.Priority != nil ||
		input.Conditions != nil ||
		input.MatchType != nil ||
		input.ToleranceMinor != nil
}
