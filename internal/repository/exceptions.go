package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

var (
	ErrPendingWindow                 = errors.New("repository: exception window is still pending")
	ErrExceptionAssignmentNotAllowed = errors.New("repository: exception cannot be assigned in its current status")
	ErrExceptionResolutionNotAllowed = errors.New("repository: exception cannot be resolved in its current status")
	ErrExceptionReopenNotAllowed     = errors.New("repository: exception cannot be reopened in its current status")
)

type CreateExceptionParams struct {
	Tenant       Tenant
	ReasonCode   string
	EntityType   string
	EntityID     uuid.UUID
	AmountMinor  *int64
	Currency     string
	Evidence     json.RawMessage
	RunID        *uuid.UUID
	WindowEndsAt *time.Time
	EvaluatedAt  time.Time
	Severity     domain.ExceptionSeverityPolicy
	Audit        AuditInfo
}

// CreateExceptionIfAbsent membuat exception dari katalog reason code. Exception
// open untuk reason + entity + currency yang sama tidak dibuat ulang.
func (r *Repository) CreateExceptionIfAbsent(ctx context.Context, params CreateExceptionParams) (domain.ExceptionCase, bool, error) {
	reason, ok := domain.LookupExceptionReason(params.ReasonCode)
	if !ok {
		return domain.ExceptionCase{}, false, fmt.Errorf("%w: unknown exception reason %q", ErrInvalidReference, params.ReasonCode)
	}
	if !params.Tenant.Valid() {
		return domain.ExceptionCase{}, false, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	entityType := strings.TrimSpace(params.EntityType)
	if entityType == "" || params.EntityID == uuid.Nil {
		return domain.ExceptionCase{}, false, fmt.Errorf("%w: entity reference is required", ErrInvalidReference)
	}
	currency := strings.ToUpper(strings.TrimSpace(params.Currency))
	if len(currency) != 3 {
		return domain.ExceptionCase{}, false, fmt.Errorf("%w: currency must be 3 letters", ErrInvalidReference)
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	if !json.Valid(evidence) {
		return domain.ExceptionCase{}, false, fmt.Errorf("%w: evidence must be valid JSON", ErrInvalidReference)
	}
	evaluatedAt := params.EvaluatedAt.UTC()
	if evaluatedAt.IsZero() {
		evaluatedAt = time.Now().UTC()
	}
	if params.WindowEndsAt != nil && evaluatedAt.Before(params.WindowEndsAt.UTC()) {
		return domain.ExceptionCase{}, false, ErrPendingWindow
	}

	amount := int64(0)
	if params.AmountMinor != nil {
		amount = *params.AmountMinor
	}
	severity := domain.CalculateExceptionSeverity(reason, amount, 0, params.Severity)
	dueAt := domain.ExceptionDueAt(evaluatedAt, severity)

	var created domain.ExceptionCase
	var wasCreated bool
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		existing, err := queries.GetOpenExceptionByReason(ctx, sqlcgen.GetOpenExceptionByReasonParams{
			OrganizationID: params.Tenant.OrganizationID(),
			ReasonCode:     string(reason.Code),
			EntityType:     entityType,
			EntityID:       params.EntityID,
			Currency:       currency,
		})
		if err == nil {
			created = exceptionCaseFromRow(existing)
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return mapError(err)
		}

		id, err := newID()
		if err != nil {
			return err
		}
		row, err := queries.CreateExceptionCaseWithDue(ctx, sqlcgen.CreateExceptionCaseWithDueParams{
			ID:             id,
			OrganizationID: params.Tenant.OrganizationID(),
			Layer:          string(reason.Layer),
			Type:           reason.Type,
			ReasonCode:     string(reason.Code),
			Severity:       string(severity),
			Status:         string(domain.ExceptionStatusOpen),
			EntityType:     entityType,
			EntityID:       params.EntityID,
			AmountMinor:    nullableInt8(params.AmountMinor),
			Currency:       currency,
			RunID:          nullableUUID(params.RunID),
			AssigneeID:     pgtype.UUID{},
			Evidence:       evidence,
			OpenedAt:       timestamptz(evaluatedAt),
			DueAt:          nullableTimestamptz(&dueAt),
		})
		if err != nil {
			return mapError(err)
		}
		created = exceptionCaseFromRow(row)
		wasCreated = true

		after, err := json.Marshal(exceptionAuditPayload(created))
		if err != nil {
			return fmt.Errorf("marshal exception audit: %w", err)
		}
		if _, err := insertExceptionAction(ctx, queries, params.Tenant, created.ID, "create", "", json.RawMessage(`{}`), after, params.Audit); err != nil {
			return err
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionExceptionCreate,
			EntityType: auditEntityException,
			EntityID:   created.ID,
			After:      after,
		}); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return domain.ExceptionCase{}, false, err
	}
	return created, wasCreated, nil
}

type AssignExceptionParams struct {
	Tenant     Tenant
	ID         uuid.UUID
	AssigneeID uuid.UUID
	Note       string
	Audit      AuditInfo
}

// AssignException meng-assign atau me-reassign PIC exception. Assignment
// idempotent untuk PIC yang sama pada status assigned/in_review tidak menulis
// action/audit baru. Reassignment mencatat action dan audit before/after.
func (r *Repository) AssignException(ctx context.Context, params AssignExceptionParams) (domain.ExceptionCase, error) {
	if !params.Tenant.Valid() {
		return domain.ExceptionCase{}, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	if params.AssigneeID == uuid.Nil {
		return domain.ExceptionCase{}, fmt.Errorf("%w: assignee is required", ErrInvalidReference)
	}
	var result domain.ExceptionCase
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.LockExceptionCase(ctx, sqlcgen.LockExceptionCaseParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := exceptionCaseFromRow(row)
		switch current.Status {
		case domain.ExceptionStatusOpen,
			domain.ExceptionStatusAssigned,
			domain.ExceptionStatusInReview,
			domain.ExceptionStatusReopened:
		default:
			return ErrExceptionAssignmentNotAllowed
		}
		if current.AssigneeID != nil && *current.AssigneeID == params.AssigneeID &&
			(current.Status == domain.ExceptionStatusAssigned || current.Status == domain.ExceptionStatusInReview) {
			result = current
			return nil
		}
		updatedRow, err := queries.AssignExceptionCase(ctx, sqlcgen.AssignExceptionCaseParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			AssigneeID:     nullableUUID(&params.AssigneeID),
			Status:         string(domain.ExceptionStatusAssigned),
		})
		if err != nil {
			return mapError(err)
		}
		updated := exceptionCaseFromRow(updatedRow)
		before, err := json.Marshal(exceptionAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal exception assign before: %w", err)
		}
		after, err := json.Marshal(exceptionAuditPayload(updated))
		if err != nil {
			return fmt.Errorf("marshal exception assign after: %w", err)
		}
		if _, err := insertExceptionAction(ctx, queries, params.Tenant, updated.ID, "assign", params.Note, before, after, params.Audit); err != nil {
			return err
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionExceptionAssign,
			EntityType: auditEntityException,
			EntityID:   updated.ID,
			Before:     before,
			After:      after,
			Reason:     params.Note,
		}); err != nil {
			return err
		}
		result = updated
		return nil
	})
	if err != nil {
		return domain.ExceptionCase{}, err
	}
	return result, nil
}

type SubmitExceptionResolutionParams struct {
	Tenant           Tenant
	ID               uuid.UUID
	ResolutionType   domain.ExceptionResolutionType
	ReasonCode       string
	Note             string
	Evidence         json.RawMessage
	RequiresApproval bool
	Audit            AuditInfo
}

type SubmitExceptionResolutionResult struct {
	Exception domain.ExceptionCase
	Approval  *domain.Approval
}

type exceptionResolutionApprovalPayload struct {
	Action         string          `json:"action,omitempty"`
	ResolutionType string          `json:"resolution_type,omitempty"`
	ReasonCode     string          `json:"reason_code,omitempty"`
	Note           string          `json:"note,omitempty"`
	Reason         string          `json:"reason,omitempty"`
	Evidence       json.RawMessage `json:"evidence,omitempty"`
	AmountMinor    *int64          `json:"amount_minor,omitempty"`
	Currency       string          `json:"currency,omitempty"`
	PreviousStatus string          `json:"previous_status,omitempty"`
}

// SubmitExceptionResolution menerapkan resolution atau membuat approval
// request. Resolution tidak mengubah amount/evidence asli exception; hanya
// kolom resolution dan status yang berubah. Resolution yang membutuhkan
// approval menahan efek sampai approval diputuskan.
func (r *Repository) SubmitExceptionResolution(ctx context.Context, params SubmitExceptionResolutionParams) (SubmitExceptionResolutionResult, error) {
	if !params.Tenant.Valid() {
		return SubmitExceptionResolutionResult{}, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	if !params.ResolutionType.Valid() {
		return SubmitExceptionResolutionResult{}, fmt.Errorf("%w: unknown resolution type %q", ErrInvalidReference, params.ResolutionType)
	}
	reasonCode := strings.ToUpper(strings.TrimSpace(params.ReasonCode))
	if _, ok := domain.LookupExceptionReason(reasonCode); !ok {
		return SubmitExceptionResolutionResult{}, fmt.Errorf("%w: unknown reason code %q", ErrInvalidReference, params.ReasonCode)
	}
	note := strings.TrimSpace(params.Note)
	if note == "" {
		return SubmitExceptionResolutionResult{}, fmt.Errorf("%w: resolution note is required", ErrInvalidReference)
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	if !json.Valid(evidence) {
		return SubmitExceptionResolutionResult{}, fmt.Errorf("%w: resolution evidence must be valid JSON", ErrInvalidReference)
	}
	var evidenceObject map[string]json.RawMessage
	if err := json.Unmarshal(evidence, &evidenceObject); err != nil {
		return SubmitExceptionResolutionResult{}, fmt.Errorf("%w: resolution evidence must be a JSON object", ErrInvalidReference)
	}
	if domain.ExceptionResolutionCloses(params.ResolutionType) && len(evidenceObject) == 0 {
		return SubmitExceptionResolutionResult{}, fmt.Errorf("%w: resolution evidence is required", ErrInvalidReference)
	}

	var result SubmitExceptionResolutionResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.LockExceptionCase(ctx, sqlcgen.LockExceptionCaseParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := exceptionCaseFromRow(row)
		switch current.Status {
		case domain.ExceptionStatusOpen,
			domain.ExceptionStatusAssigned,
			domain.ExceptionStatusInReview,
			domain.ExceptionStatusReopened:
		default:
			return ErrExceptionResolutionNotAllowed
		}
		before, err := json.Marshal(exceptionAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal exception resolution before: %w", err)
		}
		if params.RequiresApproval {
			if !domain.ExceptionResolutionCloses(params.ResolutionType) {
				return fmt.Errorf("%w: escalate does not require approval", ErrInvalidReference)
			}
			pendingRow, err := queries.UpdateExceptionCaseStatus(ctx, sqlcgen.UpdateExceptionCaseStatusParams{
				ID:             current.ID,
				OrganizationID: params.Tenant.OrganizationID(),
				Status:         string(domain.ExceptionStatusPendingApproval),
			})
			if err != nil {
				return mapError(err)
			}
			pending := exceptionCaseFromRow(pendingRow)
			payload, err := json.Marshal(exceptionResolutionApprovalPayload{
				ResolutionType: string(params.ResolutionType),
				ReasonCode:     reasonCode,
				Note:           note,
				Evidence:       evidence,
				AmountMinor:    current.AmountMinor,
				Currency:       current.Currency,
				PreviousStatus: string(current.Status),
			})
			if err != nil {
				return fmt.Errorf("marshal exception approval payload: %w", err)
			}
			requestedByType := params.Audit.ActorType
			if requestedByType == "" {
				requestedByType = domain.AuditActorSystem
			}
			approvalID, err := newID()
			if err != nil {
				return err
			}
			approvalRow, err := queries.CreateApproval(ctx, sqlcgen.CreateApprovalParams{
				ID:              approvalID,
				OrganizationID:  params.Tenant.OrganizationID(),
				EntityType:      string(domain.ApprovalEntityException),
				EntityID:        current.ID,
				RequestedByType: string(requestedByType),
				RequestedBy:     nullableUUID(params.Audit.ActorID),
				Payload:         payload,
				Status:          string(domain.ApprovalStatusPending),
				Note:            nullableText(note),
			})
			if err != nil {
				return mapError(err)
			}
			approval := approvalFromRow(approvalRow)
			approvalAfter, err := json.Marshal(approvalAuditPayload(approval))
			if err != nil {
				return fmt.Errorf("marshal approval audit: %w", err)
			}
			if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
				Tenant:     params.Tenant,
				Audit:      params.Audit,
				Action:     auditActionApprovalCreate,
				EntityType: auditEntityApproval,
				EntityID:   approval.ID,
				After:      approvalAfter,
				Reason:     note,
			}); err != nil {
				return err
			}
			after, err := json.Marshal(exceptionAuditPayload(pending))
			if err != nil {
				return fmt.Errorf("marshal exception resolution pending after: %w", err)
			}
			if _, err := insertExceptionAction(ctx, queries, params.Tenant, pending.ID, "request_approval", note, before, after, params.Audit); err != nil {
				return err
			}
			if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
				Tenant:     params.Tenant,
				Audit:      params.Audit,
				Action:     auditActionExceptionRequestApproval,
				EntityType: auditEntityException,
				EntityID:   pending.ID,
				Before:     before,
				After:      after,
				Reason:     note,
			}); err != nil {
				return err
			}
			result = SubmitExceptionResolutionResult{Exception: pending, Approval: &approval}
			return nil
		}

		now := time.Now().UTC()
		status := domain.ExceptionStatusClosed
		action := "resolve"
		auditAction := auditActionExceptionResolve
		var resolvedAt, closedAt *time.Time
		if params.ResolutionType == domain.ExceptionResolutionEscalate {
			status = domain.ExceptionStatusInReview
			action = "escalate"
			auditAction = auditActionExceptionEscalate
		} else {
			resolvedAt = &now
			closedAt = &now
		}
		updatedRow, err := queries.ResolveExceptionCase(ctx, sqlcgen.ResolveExceptionCaseParams{
			ID:                   current.ID,
			OrganizationID:       params.Tenant.OrganizationID(),
			Status:               string(status),
			ResolvedAt:           nullableTimestamptz(resolvedAt),
			ClosedAt:             nullableTimestamptz(closedAt),
			ResolutionType:       nullableText(string(params.ResolutionType)),
			ResolutionNote:       nullableText(note),
			ResolutionReasonCode: nullableText(reasonCode),
			ResolutionEvidence:   evidence,
		})
		if err != nil {
			return mapError(err)
		}
		updated := exceptionCaseFromRow(updatedRow)
		after, err := json.Marshal(exceptionAuditPayload(updated))
		if err != nil {
			return fmt.Errorf("marshal exception resolution after: %w", err)
		}
		if _, err := insertExceptionAction(ctx, queries, params.Tenant, updated.ID, action, note, before, after, params.Audit); err != nil {
			return err
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditAction,
			EntityType: auditEntityException,
			EntityID:   updated.ID,
			Before:     before,
			After:      after,
			Reason:     note,
		}); err != nil {
			return err
		}
		result = SubmitExceptionResolutionResult{Exception: updated}
		return nil
	})
	if err != nil {
		return SubmitExceptionResolutionResult{}, err
	}
	return result, nil
}

type RequestExceptionReopenParams struct {
	Tenant   Tenant
	ID       uuid.UUID
	Reason   string
	Evidence json.RawMessage
	Audit    AuditInfo
}

type RequestExceptionReopenResult struct {
	Exception domain.ExceptionCase
	Approval  domain.Approval
}

// RequestExceptionReopen membuat approval reopen untuk exception
// resolved/closed. Status exception belum berubah sampai approval diputuskan.
func (r *Repository) RequestExceptionReopen(ctx context.Context, params RequestExceptionReopenParams) (RequestExceptionReopenResult, error) {
	if !params.Tenant.Valid() {
		return RequestExceptionReopenResult{}, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	reason := strings.TrimSpace(params.Reason)
	if reason == "" {
		return RequestExceptionReopenResult{}, fmt.Errorf("%w: reopen reason is required", ErrInvalidReference)
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	if !json.Valid(evidence) {
		return RequestExceptionReopenResult{}, fmt.Errorf("%w: reopen evidence must be valid JSON", ErrInvalidReference)
	}
	var evidenceObject map[string]json.RawMessage
	if err := json.Unmarshal(evidence, &evidenceObject); err != nil {
		return RequestExceptionReopenResult{}, fmt.Errorf("%w: reopen evidence must be a JSON object", ErrInvalidReference)
	}
	var result RequestExceptionReopenResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.LockExceptionCase(ctx, sqlcgen.LockExceptionCaseParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := exceptionCaseFromRow(row)
		if current.Status != domain.ExceptionStatusResolved && current.Status != domain.ExceptionStatusClosed {
			return ErrExceptionReopenNotAllowed
		}
		payload, err := json.Marshal(exceptionResolutionApprovalPayload{
			Action:         "reopen",
			Reason:         reason,
			Evidence:       evidence,
			PreviousStatus: string(current.Status),
		})
		if err != nil {
			return fmt.Errorf("marshal exception reopen payload: %w", err)
		}
		requestedByType := params.Audit.ActorType
		if requestedByType == "" {
			requestedByType = domain.AuditActorSystem
		}
		approvalID, err := newID()
		if err != nil {
			return err
		}
		approvalRow, err := queries.CreateApproval(ctx, sqlcgen.CreateApprovalParams{
			ID:              approvalID,
			OrganizationID:  params.Tenant.OrganizationID(),
			EntityType:      string(domain.ApprovalEntityException),
			EntityID:        current.ID,
			RequestedByType: string(requestedByType),
			RequestedBy:     nullableUUID(params.Audit.ActorID),
			Payload:         payload,
			Status:          string(domain.ApprovalStatusPending),
			Note:            nullableText(reason),
		})
		if err != nil {
			return mapError(err)
		}
		approval := approvalFromRow(approvalRow)
		approvalAfter, err := json.Marshal(approvalAuditPayload(approval))
		if err != nil {
			return fmt.Errorf("marshal approval audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionApprovalCreate,
			EntityType: auditEntityApproval,
			EntityID:   approval.ID,
			After:      approvalAfter,
			Reason:     reason,
		}); err != nil {
			return err
		}
		before, err := json.Marshal(exceptionAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal exception reopen before: %w", err)
		}
		if _, err := insertExceptionAction(ctx, queries, params.Tenant, current.ID, "reopen_request", reason, before, before, params.Audit); err != nil {
			return err
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionExceptionReopenRequest,
			EntityType: auditEntityException,
			EntityID:   current.ID,
			Before:     before,
			After:      before,
			Reason:     reason,
		}); err != nil {
			return err
		}
		result = RequestExceptionReopenResult{Exception: current, Approval: approval}
		return nil
	})
	if err != nil {
		return RequestExceptionReopenResult{}, err
	}
	return result, nil
}

type ListExceptionsParams struct {
	Tenant             Tenant
	Layer              *domain.ExceptionLayer
	Type               *string
	Severity           *domain.ExceptionSeverity
	Status             *domain.ExceptionStatus
	AssigneeID         *uuid.UUID
	RestrictToAssignee bool
	ViewerUserID       *uuid.UUID
	BeforeOpenedAt     *time.Time
	BeforeID           *uuid.UUID
	Limit              int
}

func (r *Repository) ListExceptions(ctx context.Context, params ListExceptionsParams) ([]domain.ExceptionCase, error) {
	limit := params.Limit
	if limit < 1 {
		limit = 50
	}
	if limit > 201 {
		limit = 201
	}
	var layer, severity, status *string
	if params.Layer != nil {
		value := string(*params.Layer)
		layer = &value
	}
	if params.Severity != nil {
		value := string(*params.Severity)
		severity = &value
	}
	if params.Status != nil {
		value := string(*params.Status)
		status = &value
	}
	rows, err := r.queries.ListExceptions(ctx, sqlcgen.ListExceptionsParams{
		OrganizationID:     params.Tenant.OrganizationID(),
		Limit:              int32FromInt(limit),
		Layer:              nullableTextPtr(layer),
		Type:               nullableTextPtr(params.Type),
		Severity:           nullableTextPtr(severity),
		Status:             nullableTextPtr(status),
		AssigneeID:         nullableUUID(params.AssigneeID),
		RestrictToAssignee: params.RestrictToAssignee,
		ViewerUserID:       nullableUUID(params.ViewerUserID),
		BeforeOpenedAt:     nullableTimestamptz(params.BeforeOpenedAt),
		BeforeID:           nullableUUID(params.BeforeID),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.ExceptionCase, 0, len(rows))
	for _, row := range rows {
		items = append(items, exceptionCaseFromRow(row))
	}
	return items, nil
}

func (r *Repository) ListExceptionActions(ctx context.Context, tenant Tenant, exceptionID uuid.UUID) ([]domain.ExceptionAction, error) {
	rows, err := r.queries.ListExceptionActions(ctx, sqlcgen.ListExceptionActionsParams{
		OrganizationID: tenant.OrganizationID(),
		ExceptionID:    exceptionID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.ExceptionAction, 0, len(rows))
	for _, row := range rows {
		items = append(items, exceptionActionFromRow(row))
	}
	return items, nil
}

func insertExceptionAction(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, exceptionID uuid.UUID, action, note string, before, after json.RawMessage, audit AuditInfo) (domain.ExceptionAction, error) {
	if len(before) == 0 {
		before = json.RawMessage(`{}`)
	}
	if len(after) == 0 {
		after = json.RawMessage(`{}`)
	}
	if !json.Valid(before) || !json.Valid(after) {
		return domain.ExceptionAction{}, fmt.Errorf("%w: exception action payload must be valid JSON", ErrInvalidReference)
	}
	id, err := newID()
	if err != nil {
		return domain.ExceptionAction{}, err
	}
	row, err := queries.CreateExceptionAction(ctx, sqlcgen.CreateExceptionActionParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
		ExceptionID:    exceptionID,
		Action:         action,
		ActorType:      string(audit.ActorType),
		ActorID:        nullableUUID(audit.ActorID),
		Note:           note,
		Before:         before,
		After:          after,
	})
	if err != nil {
		return domain.ExceptionAction{}, mapError(err)
	}
	return exceptionActionFromRow(row), nil
}

func exceptionActionFromRow(row sqlcgen.ExceptionAction) domain.ExceptionAction {
	return domain.ExceptionAction{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		ExceptionID:    row.ExceptionID,
		Action:         row.Action,
		ActorType:      domain.AuditActorType(row.ActorType),
		ActorID:        uuidPtr(row.ActorID),
		Note:           row.Note,
		Before:         json.RawMessage(row.Before),
		After:          json.RawMessage(row.After),
		CreatedAt:      row.CreatedAt.Time.UTC(),
	}
}
