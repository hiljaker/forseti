package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

var ErrPeriodReopenNotAllowed = errors.New("repository: period cannot request reopen in its current status")

type CreatePeriodParams struct {
	Tenant    Tenant
	StartDate time.Time
	EndDate   time.Time
	Timezone  string
}

func (r *Repository) CreatePeriod(ctx context.Context, params CreatePeriodParams, audit AuditInfo) (domain.Period, error) {
	if !params.Tenant.Valid() {
		return domain.Period{}, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	startDate := dateFromTime(params.StartDate)
	endDate := dateFromTime(params.EndDate)
	if !startDate.Valid || !endDate.Valid {
		return domain.Period{}, fmt.Errorf("%w: period dates are required", ErrInvalidReference)
	}
	if endDate.Time.Before(startDate.Time) {
		return domain.Period{}, fmt.Errorf("%w: period end_date must not be before start_date", ErrInvalidReference)
	}
	timezone := strings.TrimSpace(params.Timezone)
	if timezone == "" {
		timezone = domain.PeriodTimezoneGMTPlus7
	}
	id, err := newID()
	if err != nil {
		return domain.Period{}, err
	}
	var period domain.Period
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CreatePeriod(ctx, sqlcgen.CreatePeriodParams{
			ID:             id,
			OrganizationID: params.Tenant.OrganizationID(),
			StartDate:      startDate,
			EndDate:        endDate,
			Timezone:       timezone,
			Status:         string(domain.PeriodStatusOpen),
			Version:        1,
		})
		if err != nil {
			return mapError(err)
		}
		period = periodFromRow(row)
		after, err := json.Marshal(periodAuditPayload(period))
		if err != nil {
			return fmt.Errorf("marshal period audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      audit,
			Action:     auditActionPeriodCreate,
			EntityType: auditEntityPeriod,
			EntityID:   period.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.Period{}, err
	}
	return period, nil
}

func (r *Repository) GetPeriod(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.Period, error) {
	row, err := r.queries.GetPeriod(ctx, sqlcgen.GetPeriodParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.Period{}, mapError(err)
	}
	return periodFromRow(row), nil
}

type ListPeriodsParams struct {
	Tenant Tenant
	Status *domain.PeriodStatus
	Limit  int
}

func (r *Repository) ListPeriods(ctx context.Context, params ListPeriodsParams) ([]domain.Period, error) {
	limit := params.Limit
	if limit < 1 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	var status *string
	if params.Status != nil {
		value := string(*params.Status)
		status = &value
	}
	rows, err := r.queries.ListPeriods(ctx, sqlcgen.ListPeriodsParams{
		OrganizationID: params.Tenant.OrganizationID(),
		Limit:          int32FromInt(limit),
		Status:         nullableTextPtr(status),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.Period, 0, len(rows))
	for _, row := range rows {
		items = append(items, periodFromRow(row))
	}
	return items, nil
}

type periodReopenApprovalPayload struct {
	Action         string `json:"action"`
	Reason         string `json:"reason"`
	PreviousStatus string `json:"previous_status,omitempty"`
}

type RequestPeriodReopenParams struct {
	Tenant Tenant
	ID     uuid.UUID
	Reason string
	Audit  AuditInfo
}

type RequestPeriodReopenResult struct {
	Period   domain.Period
	Approval domain.Approval
}

// RequestPeriodReopen mengubah periode closed menjadi pending_reopen dan
// membuat approval entity_type=period_reopen. Status open baru berlaku setelah
// approval disetujui.
func (r *Repository) RequestPeriodReopen(ctx context.Context, params RequestPeriodReopenParams) (RequestPeriodReopenResult, error) {
	if !params.Tenant.Valid() {
		return RequestPeriodReopenResult{}, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	reason := strings.TrimSpace(params.Reason)
	if reason == "" {
		return RequestPeriodReopenResult{}, fmt.Errorf("%w: reopen reason is required", ErrInvalidReference)
	}
	var result RequestPeriodReopenResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.LockPeriod(ctx, sqlcgen.LockPeriodParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := periodFromRow(row)
		if current.Status != domain.PeriodStatusClosed {
			return ErrPeriodReopenNotAllowed
		}
		pendingRow, err := queries.SetPeriodPendingReopen(ctx, sqlcgen.SetPeriodPendingReopenParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		pending := periodFromRow(pendingRow)
		payload, err := json.Marshal(periodReopenApprovalPayload{
			Action:         "reopen",
			Reason:         reason,
			PreviousStatus: string(current.Status),
		})
		if err != nil {
			return fmt.Errorf("marshal period reopen payload: %w", err)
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
			EntityType:      string(domain.ApprovalEntityPeriodReopen),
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
		before, err := json.Marshal(periodAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal period reopen before: %w", err)
		}
		after, err := json.Marshal(periodAuditPayload(pending))
		if err != nil {
			return fmt.Errorf("marshal period reopen after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionPeriodReopenRequest,
			EntityType: auditEntityPeriod,
			EntityID:   pending.ID,
			Before:     before,
			After:      after,
			Reason:     reason,
		}); err != nil {
			return err
		}
		result = RequestPeriodReopenResult{Period: pending, Approval: approval}
		return nil
	})
	if err != nil {
		return RequestPeriodReopenResult{}, err
	}
	return result, nil
}

type DecidePeriodReopenApprovalParams struct {
	Tenant     Tenant
	ApprovalID uuid.UUID
	Approve    bool
	Note       string
	Audit      AuditInfo
}

type DecidePeriodReopenApprovalResult struct {
	Approval domain.Approval
	Period   domain.Period
}

// DecidePeriodReopenApproval menerapkan reopen period secara atomik. Approve
// mengubah pending_reopen menjadi open; reject mengembalikan ke closed.
func (r *Repository) DecidePeriodReopenApproval(ctx context.Context, params DecidePeriodReopenApprovalParams) (DecidePeriodReopenApprovalResult, error) {
	var result DecidePeriodReopenApprovalResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		approvalRow, err := queries.LockApproval(ctx, sqlcgen.LockApprovalParams{
			ID:             params.ApprovalID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		if approvalRow.Status != string(domain.ApprovalStatusPending) ||
			domain.ApprovalEntityType(approvalRow.EntityType) != domain.ApprovalEntityPeriodReopen {
			return ErrApprovalDecided
		}
		approval := approvalFromRow(approvalRow)
		var payload periodReopenApprovalPayload
		if len(approval.Payload) > 0 {
			if err := json.Unmarshal(approval.Payload, &payload); err != nil {
				return fmt.Errorf("%w: invalid period reopen payload", ErrInvalidReference)
			}
		}
		periodRow, err := queries.LockPeriod(ctx, sqlcgen.LockPeriodParams{
			ID:             approval.EntityID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := periodFromRow(periodRow)
		if current.Status != domain.PeriodStatusPendingReopen {
			return ErrApprovalDecided
		}
		reason := strings.TrimSpace(params.Note)
		if reason == "" {
			reason = strings.TrimSpace(payload.Reason)
		}
		approvalStatus := domain.ApprovalStatusRejected
		auditAction := auditActionPeriodReopenRejected
		var updated domain.Period
		if params.Approve {
			approvalStatus = domain.ApprovalStatusApproved
			auditAction = auditActionPeriodReopenApproved
			now := time.Now().UTC()
			decidedRow, err := queries.DecidePeriodReopen(ctx, sqlcgen.DecidePeriodReopenParams{
				ID:             current.ID,
				OrganizationID: params.Tenant.OrganizationID(),
				Status:         string(domain.PeriodStatusOpen),
				ClosedAt:       pgtype.Timestamptz{},
				ClosedBy:       nullableUUID(nil),
				ReopenedAt:     timestamptz(now),
				ReopenedBy:     nullableUUID(params.Audit.ActorID),
			})
			if err != nil {
				return mapError(err)
			}
			updated = periodFromRow(decidedRow)
		} else {
			decidedRow, err := queries.DecidePeriodReopen(ctx, sqlcgen.DecidePeriodReopenParams{
				ID:             current.ID,
				OrganizationID: params.Tenant.OrganizationID(),
				Status:         string(domain.PeriodStatusClosed),
				ClosedAt:       nullableTimestamptz(current.ClosedAt),
				ClosedBy:       nullableUUID(current.ClosedBy),
				ReopenedAt:     pgtype.Timestamptz{},
				ReopenedBy:     nullableUUID(nil),
			})
			if err != nil {
				return mapError(err)
			}
			updated = periodFromRow(decidedRow)
		}
		before, err := json.Marshal(periodAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal period reopen decision before: %w", err)
		}
		after, err := json.Marshal(periodAuditPayload(updated))
		if err != nil {
			return fmt.Errorf("marshal period reopen decision after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditAction,
			EntityType: auditEntityPeriod,
			EntityID:   updated.ID,
			Before:     before,
			After:      after,
			Reason:     reason,
		}); err != nil {
			return err
		}
		approvedByType := string(params.Audit.ActorType)
		approvalRow, err = queries.DecideApproval(ctx, sqlcgen.DecideApprovalParams{
			ID:             approval.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			Status:         string(approvalStatus),
			ApprovedByType: nullableText(approvedByType),
			ApprovedBy:     nullableUUID(params.Audit.ActorID),
			Note:           nullableText(params.Note),
		})
		if err != nil {
			return mapError(err)
		}
		approval = approvalFromRow(approvalRow)
		approvalAfter, err := json.Marshal(approvalAuditPayload(approval))
		if err != nil {
			return fmt.Errorf("marshal approval audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionApprovalDecide,
			EntityType: auditEntityApproval,
			EntityID:   approval.ID,
			After:      approvalAfter,
			Reason:     params.Note,
		}); err != nil {
			return err
		}
		result = DecidePeriodReopenApprovalResult{Approval: approval, Period: updated}
		return nil
	})
	if err != nil {
		return DecidePeriodReopenApprovalResult{}, err
	}
	return result, nil
}

type periodAudit struct {
	ID        uuid.UUID `json:"id"`
	StartDate string    `json:"start_date"`
	EndDate   string    `json:"end_date"`
	Timezone  string    `json:"timezone"`
	Status    string    `json:"status"`
	Version   int       `json:"version"`
}

func periodAuditPayload(period domain.Period) periodAudit {
	return periodAudit{
		ID:        period.ID,
		StartDate: period.StartDate.UTC().Format("2006-01-02"),
		EndDate:   period.EndDate.UTC().Format("2006-01-02"),
		Timezone:  period.Timezone,
		Status:    string(period.Status),
		Version:   period.Version,
	}
}

func periodFromRow(row sqlcgen.Period) domain.Period {
	return domain.Period{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		StartDate:      row.StartDate.Time.UTC(),
		EndDate:        row.EndDate.Time.UTC(),
		Timezone:       row.Timezone,
		Status:         domain.PeriodStatus(row.Status),
		ClosedAt:       timePtr(row.ClosedAt),
		ClosedBy:       uuidPtr(row.ClosedBy),
		ReopenedAt:     timePtr(row.ReopenedAt),
		ReopenedBy:     uuidPtr(row.ReopenedBy),
		Version:        row.Version,
		CreatedAt:      row.CreatedAt.Time.UTC(),
	}
}
