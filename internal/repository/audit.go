package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

const (
	auditEntityOrganization          = "organization"
	auditEntityUser                  = "user"
	auditEntityJoinRequest           = "join_request"
	auditEntityProviderAccount       = "provider_account"
	auditEntityBankAccount           = "bank_account"
	auditEntityAPIKey                = "api_key"
	auditEntityFeeSchedule           = "fee_schedule"
	auditEntityReservePolicy         = "reserve_policy"
	auditEntityExpectedWindow        = "expected_window"
	auditEntityMatchingRule          = "matching_rule"
	auditEntityImportBatch           = "import_batch"
	auditEntityExpectedPayment       = "expected_payment"
	auditEntityAllocation            = "allocation"
	auditEntityException             = "exception"
	auditEntityReconciliationRun     = "reconciliation_run"
	auditEntityMatchGroup            = "match_group"
	auditEntityApproval              = "approval"
	auditEntityCandidate             = "candidate_match"
	auditEntitySettlementBatch       = "settlement_batch"
	auditEntityBankMatch             = "bank_match"
	auditEntityReserveMovement       = "reserve_movement"
	auditEntityPayout                = "payout"
	auditEntityPayoutAllocation      = "payout_allocation"
	auditEntityPayoutReturn          = "payout_return"
	auditEntityPayoutCarryForward    = "payout_carry_forward"
	auditEntityBankEntry             = "bank_entry"
	auditEntityPeriod                = "period"
	auditEntityPriorPeriodAdjustment = "prior_period_adjustment"

	auditActionOrganizationCreate          = "organization.create"
	auditActionOrganizationUpdate          = "organization.update"
	auditActionUserCreate                  = "user.create"
	auditActionJoinRequestCreate           = "join_request.create"
	auditActionJoinRequestApprove          = "join_request.approve"
	auditActionJoinRequestReject           = "join_request.reject"
	auditActionProviderAccountCreate       = "provider_account.create"
	auditActionProviderAccountUpdate       = "provider_account.update"
	auditActionBankAccountCreate           = "bank_account.create"
	auditActionBankAccountUpdate           = "bank_account.update"
	auditActionAPIKeyCreate                = "api_key.create"
	auditActionAPIKeyRevoke                = "api_key.revoke" // #nosec G101 -- audit action name, not a credential
	auditActionFeeScheduleCreate           = "fee_schedule.create"
	auditActionFeeScheduleUpdate           = "fee_schedule.update"
	auditActionReservePolicyCreate         = "reserve_policy.create"
	auditActionReservePolicyUpdate         = "reserve_policy.update"
	auditActionExpectedWindowCreate        = "expected_window.create"
	auditActionExpectedWindowUpdate        = "expected_window.update"
	auditActionMatchingRuleCreate          = "matching_rule.create"
	auditActionMatchingRuleUpdate          = "matching_rule.update"
	auditActionImportCreate                = "import.create"
	auditActionExpectedPaymentCreate       = "expected_payment.create"
	auditActionAllocationCreate            = "allocation.create"
	auditActionExceptionCreate             = "exception.create"
	auditActionReconciliationRunCreate     = "reconciliation_run.create"
	auditActionReconciliationRunComplete   = "reconciliation_run.complete"
	auditActionReconciliationRunFail       = "reconciliation_run.fail"
	auditActionMatchGroupCreate            = "match_group.create"
	auditActionAllocationActivate          = "allocation.activate"
	auditActionAllocationReject            = "allocation.reject"
	auditActionApprovalCreate              = "approval.create"
	auditActionApprovalDecide              = "approval.decide"
	auditActionCandidateAccept             = "candidate.accept"
	auditActionCandidateReject             = "candidate.reject"
	auditActionSettlementBatchCreate       = "settlement_batch.create"
	auditActionBankMatchCreate             = "bank_match.create"
	auditActionReserveMovementCreate       = "reserve_movement.create"
	auditActionReserveReconcile            = "reserve.reconcile"
	auditActionPayoutCreate                = "payout.create"
	auditActionPayoutStatusUpdate          = "payout.status_update"
	auditActionPayoutAllocationCreate      = "payout_allocation.create"
	auditActionPayoutReturnCreate          = "payout_return.create"
	auditActionPayoutCarryForwardCreate    = "payout_carry_forward.create"
	auditActionBankEntryClassify           = "bank_entry.classify"
	auditActionExceptionAssign             = "exception.assign"
	auditActionExceptionRequestApproval    = "exception.request_approval"
	auditActionExceptionEscalate           = "exception.escalate"
	auditActionExceptionResolve            = "exception.resolve"
	auditActionExceptionApprovalRejected   = "exception.approval_rejected"
	auditActionExceptionReopenRequest      = "exception.reopen_request"
	auditActionExceptionReopen             = "exception.reopen"
	auditActionExceptionReopenRejected     = "exception.reopen_rejected"
	auditActionPeriodCreate                = "period.create"
	auditActionPeriodClose                 = "period.close"
	auditActionPeriodReopenRequest         = "period.reopen_request"
	auditActionPeriodReopenApproved        = "period.reopen_approved"
	auditActionPeriodReopenRejected        = "period.reopen_rejected"
	auditActionPriorPeriodAdjustmentCreate = "prior_period_adjustment.create"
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

type ListAuditEventsParams struct {
	Tenant          Tenant
	EntityType      string
	EntityID        *uuid.UUID
	ActorID         *uuid.UUID
	Action          string
	From            *time.Time
	To              *time.Time
	BeforeCreatedAt *time.Time
	BeforeID        *uuid.UUID
	Limit           int
}

func (r *Repository) ListAuditEvents(ctx context.Context, params ListAuditEventsParams) ([]domain.AuditEvent, error) {
	limit := params.Limit
	if limit < 1 {
		limit = 50
	}

	var beforeCreatedAt *time.Time
	var beforeID pgtype.UUID
	if params.BeforeCreatedAt != nil && params.BeforeID != nil {
		beforeCreatedAt = params.BeforeCreatedAt
		beforeID = nullableUUID(params.BeforeID)
	}

	rows, err := r.queries.ListAuditEvents(ctx, sqlcgen.ListAuditEventsParams{
		OrganizationID:  params.Tenant.OrganizationID(),
		EntityType:      nullableText(params.EntityType),
		EntityID:        nullableUUID(params.EntityID),
		ActorID:         nullableUUID(params.ActorID),
		Action:          nullableText(params.Action),
		FromTime:        nullableTimestamptz(params.From),
		ToTime:          nullableTimestamptz(params.To),
		BeforeCreatedAt: nullableTimestamptz(beforeCreatedAt),
		BeforeID:        beforeID,
		PageLimit:       int32FromInt(limit),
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

func nullableTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: value.UTC(), Valid: true}
}
