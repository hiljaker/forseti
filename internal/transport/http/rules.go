package httpserver

import (
	"encoding/json"
	"log/slog"
	stdhttp "net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/configuration"
	"github.com/hiljaker/forsetti/internal/domain"
)

type matchingRuleCreateRequest struct {
	Layer          string          `json:"layer"`
	Name           string          `json:"name"`
	Priority       int             `json:"priority"`
	Conditions     json.RawMessage `json:"conditions"`
	MatchType      string          `json:"match_type"`
	ToleranceMinor int64           `json:"tolerance_minor"`
}

type matchingRuleUpdateRequest struct {
	Status         *string          `json:"status"`
	Layer          *string          `json:"layer"`
	Name           *string          `json:"name"`
	Priority       *int             `json:"priority"`
	Conditions     *json.RawMessage `json:"conditions"`
	MatchType      *string          `json:"match_type"`
	ToleranceMinor *int64           `json:"tolerance_minor"`
}

type matchingRuleResponse struct {
	ID             uuid.UUID       `json:"id"`
	Layer          string          `json:"layer"`
	Name           string          `json:"name"`
	Priority       int             `json:"priority"`
	Version        int             `json:"version"`
	Conditions     json.RawMessage `json:"conditions"`
	MatchType      string          `json:"match_type"`
	ToleranceMinor int64           `json:"tolerance_minor"`
	Status         string          `json:"status"`
	CreatedAt      time.Time       `json:"created_at"`
}

func handleListMatchingRules(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, ok := requestTenant(c)
		if !ok {
			return
		}

		rules, err := service.ListMatchingRules(c.Request.Context(), tenant, c.Query("layer"))
		if err != nil {
			handleConfigurationError(c, logger, "list matching rules failed", err)
			return
		}
		items := make([]matchingRuleResponse, 0, len(rules))
		for _, rule := range rules {
			items = append(items, matchingRuleResponseFrom(rule))
		}
		c.JSON(stdhttp.StatusOK, gin.H{"data": items, "next_cursor": nil})
	}
}

func handleCreateMatchingRule(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := configurationRequestContext(c)
		if !ok {
			return
		}

		var request matchingRuleCreateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		rule, err := service.CreateMatchingRule(c.Request.Context(), tenant, audit, configuration.CreateMatchingRuleInput{
			Layer:          request.Layer,
			Name:           request.Name,
			Priority:       request.Priority,
			Conditions:     request.Conditions,
			MatchType:      request.MatchType,
			ToleranceMinor: request.ToleranceMinor,
		})
		if err != nil {
			handleConfigurationError(c, logger, "create matching rule failed", err)
			return
		}
		c.JSON(stdhttp.StatusCreated, matchingRuleResponseFrom(rule))
	}
}

func handleUpdateMatchingRule(service ConfigurationService, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenant, audit, ok := configurationRequestContext(c)
		if !ok {
			return
		}
		ruleID, ok := uuidParam(c, "id")
		if !ok {
			return
		}

		var request matchingRuleUpdateRequest
		if err := c.ShouldBindJSON(&request); err != nil {
			AbortValidation(c, []FieldError{{Field: "body", Message: "must be valid JSON"}})
			return
		}

		rule, err := service.UpdateMatchingRule(c.Request.Context(), tenant, audit, ruleID, configuration.UpdateMatchingRuleInput{
			Status:         request.Status,
			Layer:          request.Layer,
			Name:           request.Name,
			Priority:       request.Priority,
			Conditions:     request.Conditions,
			MatchType:      request.MatchType,
			ToleranceMinor: request.ToleranceMinor,
		})
		if err != nil {
			handleConfigurationError(c, logger, "update matching rule failed", err)
			return
		}
		c.JSON(stdhttp.StatusOK, matchingRuleResponseFrom(rule))
	}
}

func matchingRuleResponseFrom(rule domain.MatchingRule) matchingRuleResponse {
	return matchingRuleResponse{
		ID:             rule.ID,
		Layer:          string(rule.Layer),
		Name:           rule.Name,
		Priority:       rule.Priority,
		Version:        rule.Version,
		Conditions:     rule.Conditions,
		MatchType:      string(rule.MatchType),
		ToleranceMinor: rule.ToleranceMinor,
		Status:         string(rule.Status),
		CreatedAt:      rule.CreatedAt,
	}
}
