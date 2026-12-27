package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type CreateAPIKeyParams struct {
	Tenant  Tenant
	Name    string
	KeyHash string
	Role    domain.RoleName
	Audit   AuditInfo
}

type RevokeAPIKeyParams struct {
	Tenant Tenant
	ID     uuid.UUID
	Audit  AuditInfo
}

func (r *Repository) CreateAPIKey(ctx context.Context, params CreateAPIKeyParams) (domain.APIKey, error) {
	id, err := newID()
	if err != nil {
		return domain.APIKey{}, err
	}

	var apiKey domain.APIKey
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CreateAPIKey(ctx, sqlcgen.CreateAPIKeyParams{
			ID:             id,
			OrganizationID: params.Tenant.OrganizationID(),
			Name:           params.Name,
			KeyHash:        params.KeyHash,
			Role:           string(params.Role),
			Status:         string(domain.APIKeyStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		apiKey = apiKeyFromRow(row)

		after, err := json.Marshal(apiKeyAuditPayload(apiKey))
		if err != nil {
			return fmt.Errorf("marshal api key audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionAPIKeyCreate,
			EntityType: auditEntityAPIKey,
			EntityID:   apiKey.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.APIKey{}, err
	}
	return apiKey, nil
}

func (r *Repository) ListAPIKeys(ctx context.Context, tenant Tenant) ([]domain.APIKey, error) {
	rows, err := r.queries.ListAPIKeys(ctx, tenant.OrganizationID())
	if err != nil {
		return nil, mapError(err)
	}

	keys := make([]domain.APIKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, apiKeyFromRow(row))
	}
	return keys, nil
}

func (r *Repository) GetAPIKeyByHash(ctx context.Context, keyHash string) (domain.APIKey, error) {
	row, err := r.queries.GetAPIKeyByHash(ctx, keyHash)
	if err != nil {
		return domain.APIKey{}, mapError(err)
	}
	return apiKeyFromRow(row), nil
}

func (r *Repository) RevokeAPIKey(ctx context.Context, params RevokeAPIKeyParams) (domain.APIKey, error) {
	var apiKey domain.APIKey
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		oldRow, err := queries.GetAPIKey(ctx, sqlcgen.GetAPIKeyParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := apiKeyFromRow(oldRow)
		if current.Status == domain.APIKeyStatusRevoked {
			apiKey = current
			return nil
		}

		before, err := json.Marshal(apiKeyAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal api key audit before: %w", err)
		}

		row, err := queries.RevokeAPIKey(ctx, sqlcgen.RevokeAPIKeyParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		apiKey = apiKeyFromRow(row)

		after, err := json.Marshal(apiKeyAuditPayload(apiKey))
		if err != nil {
			return fmt.Errorf("marshal api key audit after: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionAPIKeyRevoke,
			EntityType: auditEntityAPIKey,
			EntityID:   apiKey.ID,
			Before:     before,
			After:      after,
		})
	})
	if err != nil {
		return domain.APIKey{}, err
	}
	return apiKey, nil
}

func apiKeyFromRow(row sqlcgen.ApiKey) domain.APIKey {
	apiKey := domain.APIKey{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		Name:           row.Name,
		KeyHash:        row.KeyHash,
		Role:           domain.RoleName(row.Role),
		Status:         domain.APIKeyStatus(row.Status),
		CreatedAt:      row.CreatedAt.Time.UTC(),
	}
	if row.RevokedAt.Valid {
		revoked := row.RevokedAt.Time.UTC()
		apiKey.RevokedAt = &revoked
	}
	return apiKey
}

type apiKeyAudit struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Role       string    `json:"role"`
	Status     string    `json:"status"`
	CreatedAt  string    `json:"created_at"`
	RevokedAt  *string   `json:"revoked_at,omitempty"`
	HasKeyHash bool      `json:"has_key_hash"`
}

func apiKeyAuditPayload(apiKey domain.APIKey) apiKeyAudit {
	payload := apiKeyAudit{
		ID:         apiKey.ID,
		Name:       apiKey.Name,
		Role:       string(apiKey.Role),
		Status:     string(apiKey.Status),
		CreatedAt:  apiKey.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		HasKeyHash: apiKey.KeyHash != "",
	}
	if apiKey.RevokedAt != nil {
		revoked := apiKey.RevokedAt.Format("2006-01-02T15:04:05Z07:00")
		payload.RevokedAt = &revoked
	}
	return payload
}
