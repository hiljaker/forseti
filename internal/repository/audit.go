package repository

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

const (
	auditEntityOrganization    = "organization"
	auditEntityProviderAccount = "provider_account"
	auditEntityBankAccount     = "bank_account"

	auditActionOrganizationCreate    = "organization.create"
	auditActionOrganizationUpdate    = "organization.update"
	auditActionProviderAccountCreate = "provider_account.create"
	auditActionProviderAccountUpdate = "provider_account.update"
	auditActionBankAccountCreate     = "bank_account.create"
	auditActionBankAccountUpdate     = "bank_account.update"
)

// AuditInfo adalah aktor yang menulis audit event.
type AuditInfo struct {
	ActorType domain.AuditActorType
	ActorID   *uuid.UUID
	RequestID string
}

type CreateAuditEventParams struct {
	Tenant     Tenant
	Audit      AuditInfo
	Action     string
	EntityType string
	EntityID   uuid.UUID
	Before     json.RawMessage
	After      json.RawMessage
	Reason     string
}

func (r *Repository) CreateAuditEvent(ctx context.Context, params CreateAuditEventParams) error {
	return r.createAuditEvent(ctx, r.queries, params)
}

func (r *Repository) createAuditEvent(ctx context.Context, queries *sqlcgen.Queries, params CreateAuditEventParams) error {
	id, err := newID()
	if err != nil {
		return err
	}

	err = queries.CreateAuditEvent(ctx, sqlcgen.CreateAuditEventParams{
		ID:             id,
		OrganizationID: params.Tenant.OrganizationID(),
		ActorType:      string(params.Audit.ActorType),
		ActorID:        nullableUUID(params.Audit.ActorID),
		Action:         params.Action,
		EntityType:     params.EntityType,
		EntityID:       params.EntityID,
		Before:         params.Before,
		After:          params.After,
		Reason:         nullableText(params.Reason),
		RequestID:      nullableText(params.Audit.RequestID),
	})
	return mapError(err)
}

func (r *Repository) ListAuditEventsByEntity(ctx context.Context, tenant Tenant, entityType string, entityID uuid.UUID) ([]domain.AuditEvent, error) {
	rows, err := r.queries.ListAuditEventsByEntity(ctx, sqlcgen.ListAuditEventsByEntityParams{
		OrganizationID: tenant.OrganizationID(),
		EntityType:     entityType,
		EntityID:       entityID,
	})
	if err != nil {
		return nil, mapError(err)
	}

	events := make([]domain.AuditEvent, 0, len(rows))
	for _, row := range rows {
		events = append(events, auditEventFromRow(row))
	}
	return events, nil
}

func auditEventFromRow(row sqlcgen.AuditEvent) domain.AuditEvent {
	var actorID *uuid.UUID
	if row.ActorID.Valid {
		id := uuid.UUID(row.ActorID.Bytes)
		actorID = &id
	}

	return domain.AuditEvent{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		ActorType:      domain.AuditActorType(row.ActorType),
		ActorID:        actorID,
		Action:         row.Action,
		EntityType:     row.EntityType,
		EntityID:       row.EntityID,
		Before:         json.RawMessage(row.Before),
		After:          json.RawMessage(row.After),
		Reason:         row.Reason.String,
		RequestID:      row.RequestID.String,
		CreatedAt:      row.CreatedAt.Time.UTC(),
	}
}

func nullableUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func nullableText(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}
