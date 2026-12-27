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

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

var (
	ErrPeriodReopenNotAllowed   = errors.New("repository: period cannot request reopen in its current status")
	ErrPeriodCloseNotAllowed    = errors.New("repository: period cannot be closed in its current status")
	ErrPeriodCloseBlocked       = errors.New("repository: period has open critical or high exceptions")
	ErrPeriodCloseNoteRequired  = errors.New("repository: close note is required when open medium/low exceptions exist")
	ErrPeriodLateDataNotAllowed = errors.New("repository: late data requires a closed original period")
	ErrNoOpenPeriodForLateData  = errors.New("repository: no open period available for late data adjustment")
)

type PeriodCloseBlockedError struct {
	Summary domain.PeriodCloseSummary
}

func (e *PeriodCloseBlockedError) Error() string {
	return fmt.Sprintf("repository: period close blocked by %d critical and %d high open exceptions", e.Summary.OpenCritical, e.Summary.OpenHigh)
}

func (e *PeriodCloseBlockedError) Unwrap() error {
	return ErrPeriodCloseBlocked
}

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

type ClosePeriodParams struct {
	Tenant Tenant
	ID     uuid.UUID
	Note   string
	Audit  AuditInfo
}

type ClosePeriodResult struct {
	Period  domain.Period
	Summary domain.PeriodCloseSummary
}

// ClosePeriod menutup periode open setelah gate critical/high lolos. Close
// berulang untuk periode closed bersifat idempotent tanpa audit baru. Exception
// tidak dihapus atau diubah.
func (r *Repository) ClosePeriod(ctx context.Context, params ClosePeriodParams) (ClosePeriodResult, error) {
	if !params.Tenant.Valid() {
		return ClosePeriodResult{}, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	note := strings.TrimSpace(params.Note)
	if len(note) > 1000 {
		return ClosePeriodResult{}, fmt.Errorf("%w: close note is too long", ErrInvalidReference)
	}
	var result ClosePeriodResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.LockPeriod(ctx, sqlcgen.LockPeriodParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := periodFromRow(row)
		summary, err := r.periodCloseSummary(ctx, queries, params.Tenant, current)
		if err != nil {
			return err
		}
		if current.Status == domain.PeriodStatusClosed {
			result = ClosePeriodResult{Period: current, Summary: summary}
			return nil
		}
		if current.Status != domain.PeriodStatusOpen && current.Status != domain.PeriodStatusClosing {
			return ErrPeriodCloseNotAllowed
		}
		if summary.OpenCritical > 0 || summary.OpenHigh > 0 {
			return &PeriodCloseBlockedError{Summary: summary}
		}
		if (summary.OpenMedium > 0 || summary.OpenLow > 0) && note == "" {
			return ErrPeriodCloseNoteRequired
		}
		now := time.Now().UTC()
		updatedRow, err := queries.ClosePeriod(ctx, sqlcgen.ClosePeriodParams{
			ID:             current.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			ClosedAt:       timestamptz(now),
			ClosedBy:       nullableUUID(params.Audit.ActorID),
		})
		if err != nil {
			return mapError(err)
		}
		updated := periodFromRow(updatedRow)
		before, err := json.Marshal(periodAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal period close before: %w", err)
		}
		after, err := json.Marshal(periodCloseAuditPayload(updated, summary, note))
		if err != nil {
			return fmt.Errorf("marshal period close after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionPeriodClose,
			EntityType: auditEntityPeriod,
			EntityID:   updated.ID,
			Before:     before,
			After:      after,
			Reason:     note,
		}); err != nil {
			return err
		}
		result = ClosePeriodResult{Period: updated, Summary: summary}
		return nil
	})
	if err != nil {
		return ClosePeriodResult{}, err
	}
	return result, nil
}

func (r *Repository) periodCloseSummary(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, period domain.Period) (domain.PeriodCloseSummary, error) {
	start, end := domain.PeriodRangeUTC(period)
	counts, err := queries.SummarizePeriodExceptions(ctx, sqlcgen.SummarizePeriodExceptionsParams{
		OrganizationID: tenant.OrganizationID(),
		PeriodID:       nullableUUID(&period.ID),
		OpenedAt:       timestamptz(start),
		OpenedAt_2:     timestamptz(end),
	})
	if err != nil {
		return domain.PeriodCloseSummary{}, mapError(err)
	}
	runCount, err := queries.CountPeriodRuns(ctx, sqlcgen.CountPeriodRunsParams{
		OrganizationID: tenant.OrganizationID(),
		PeriodID:       nullableUUID(&period.ID),
	})
	if err != nil {
		return domain.PeriodCloseSummary{}, mapError(err)
	}
	summary := domain.PeriodCloseSummary{
		OpenCritical:  counts.OpenCritical,
		OpenHigh:      counts.OpenHigh,
		OpenMedium:    counts.OpenMedium,
		OpenLow:       counts.OpenLow,
		OpenTotal:     counts.OpenTotal,
		ResolvedTotal: counts.ResolvedTotal,
		RunCount:      runCount,
	}
	latestRunID, err := queries.LatestPeriodRunID(ctx, sqlcgen.LatestPeriodRunIDParams{
		OrganizationID: tenant.OrganizationID(),
		PeriodID:       nullableUUID(&period.ID),
	})
	switch {
	case err == nil:
		value := latestRunID
		summary.LastRunID = &value
	case errors.Is(err, pgx.ErrNoRows):
	default:
		return domain.PeriodCloseSummary{}, mapError(err)
	}
	return summary, nil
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
		reopened, err := r.requestPeriodReopenTx(ctx, queries, params.Tenant, current, reason, params.Audit)
		if err != nil {
			return err
		}
		result = reopened
		return nil
	})
	if err != nil {
		return RequestPeriodReopenResult{}, err
	}
	return result, nil
}

func (r *Repository) requestPeriodReopenTx(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, current domain.Period, reason string, audit AuditInfo) (RequestPeriodReopenResult, error) {
	pendingRow, err := queries.SetPeriodPendingReopen(ctx, sqlcgen.SetPeriodPendingReopenParams{
		ID:             current.ID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return RequestPeriodReopenResult{}, mapError(err)
	}
	pending := periodFromRow(pendingRow)
	payload, err := json.Marshal(periodReopenApprovalPayload{
		Action:         "reopen",
		Reason:         reason,
		PreviousStatus: string(current.Status),
	})
	if err != nil {
		return RequestPeriodReopenResult{}, fmt.Errorf("marshal period reopen payload: %w", err)
	}
	requestedByType := audit.ActorType
	if requestedByType == "" {
		requestedByType = domain.AuditActorSystem
	}
	approvalID, err := newID()
	if err != nil {
		return RequestPeriodReopenResult{}, err
	}
	approvalRow, err := queries.CreateApproval(ctx, sqlcgen.CreateApprovalParams{
		ID:              approvalID,
		OrganizationID:  tenant.OrganizationID(),
		EntityType:      string(domain.ApprovalEntityPeriodReopen),
		EntityID:        current.ID,
		RequestedByType: string(requestedByType),
		RequestedBy:     nullableUUID(audit.ActorID),
		Payload:         payload,
		Status:          string(domain.ApprovalStatusPending),
		Note:            nullableText(reason),
	})
	if err != nil {
		return RequestPeriodReopenResult{}, mapError(err)
	}
	approval := approvalFromRow(approvalRow)
	approvalAfter, err := json.Marshal(approvalAuditPayload(approval))
	if err != nil {
		return RequestPeriodReopenResult{}, fmt.Errorf("marshal approval audit: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     tenant,
		Audit:      audit,
		Action:     auditActionApprovalCreate,
		EntityType: auditEntityApproval,
		EntityID:   approval.ID,
		After:      approvalAfter,
		Reason:     reason,
	}); err != nil {
		return RequestPeriodReopenResult{}, err
	}
	before, err := json.Marshal(periodAuditPayload(current))
	if err != nil {
		return RequestPeriodReopenResult{}, fmt.Errorf("marshal period reopen before: %w", err)
	}
	after, err := json.Marshal(periodAuditPayload(pending))
	if err != nil {
		return RequestPeriodReopenResult{}, fmt.Errorf("marshal period reopen after: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     tenant,
		Audit:      audit,
		Action:     auditActionPeriodReopenRequest,
		EntityType: auditEntityPeriod,
		EntityID:   pending.ID,
		Before:     before,
		After:      after,
		Reason:     reason,
	}); err != nil {
		return RequestPeriodReopenResult{}, err
	}
	return RequestPeriodReopenResult{Period: pending, Approval: approval}, nil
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

type ClassifyLateDataParams struct {
	Tenant                   Tenant
	OriginalPeriodID         uuid.UUID
	OriginalFinancialEntryID uuid.UUID
	AmountMinor              int64
	Direction                domain.FinancialDirection
	RecordCount              int
	Reason                   string
	Evidence                 json.RawMessage
	Policy                   domain.LateDataMaterialityPolicy
	Audit                    AuditInfo
}

type ClassifyLateDataResult struct {
	Classification domain.LateDataClassification
	Materiality    domain.LateDataMateriality
	OriginalPeriod domain.Period
	TargetPeriod   domain.Period
	Adjustment     *domain.PriorPeriodAdjustment
	Reopen         *RequestPeriodReopenResult
}

// ClassifyLateData menilai data terlambat untuk periode closed. Data tidak
// material dicatat sebagai prior-period adjustment di periode open berjalan
// dengan financial entry baru yang tertaut ke entry/periode asal. Data material
// menjadi reopen candidate lewat approval period_reopen. Data asli tidak
// diubah.
func (r *Repository) ClassifyLateData(ctx context.Context, params ClassifyLateDataParams) (ClassifyLateDataResult, error) {
	if !params.Tenant.Valid() {
		return ClassifyLateDataResult{}, fmt.Errorf("%w: tenant is required", ErrInvalidReference)
	}
	if params.AmountMinor <= 0 {
		return ClassifyLateDataResult{}, fmt.Errorf("%w: amount_minor must be greater than 0", ErrInvalidReference)
	}
	if params.Direction != domain.FinancialDirectionIn && params.Direction != domain.FinancialDirectionOut {
		return ClassifyLateDataResult{}, fmt.Errorf("%w: direction must be in or out", ErrInvalidReference)
	}
	if params.RecordCount < 1 {
		return ClassifyLateDataResult{}, fmt.Errorf("%w: record_count must be at least 1", ErrInvalidReference)
	}
	reason := strings.TrimSpace(params.Reason)
	if reason == "" || len(reason) > 1000 {
		return ClassifyLateDataResult{}, fmt.Errorf("%w: late data reason is required and must be at most 1000 characters", ErrInvalidReference)
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	var evidenceObject map[string]json.RawMessage
	if err := json.Unmarshal(evidence, &evidenceObject); err != nil {
		return ClassifyLateDataResult{}, fmt.Errorf("%w: late data evidence must be a JSON object", ErrInvalidReference)
	}

	var result ClassifyLateDataResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		originalRow, err := queries.LockPeriod(ctx, sqlcgen.LockPeriodParams{
			ID:             params.OriginalPeriodID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		original := periodFromRow(originalRow)
		if original.Status != domain.PeriodStatusClosed {
			return ErrPeriodLateDataNotAllowed
		}
		targetRow, err := queries.GetOpenPeriodForLateData(ctx, params.Tenant.OrganizationID())
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoOpenPeriodForLateData
		}
		if err != nil {
			return mapError(err)
		}
		target := periodFromRow(targetRow)
		entryRow, err := queries.GetFinancialEntry(ctx, sqlcgen.GetFinancialEntryParams{
			ID:             params.OriginalFinancialEntryID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		originalEntry := financialEntryFromRow(entryRow)
		if !domain.PeriodContainsDate(original, originalEntry.EffectiveDate) {
			return fmt.Errorf("%w: original financial entry is outside the original period", ErrInvalidReference)
		}
		grossMinor, err := queries.SumPeriodGrossMinor(ctx, sqlcgen.SumPeriodGrossMinorParams{
			OrganizationID:  params.Tenant.OrganizationID(),
			Currency:        originalEntry.Currency,
			EffectiveDate:   dateFromTime(original.StartDate),
			EffectiveDate_2: dateFromTime(original.EndDate),
		})
		if err != nil {
			return mapError(err)
		}
		materiality := domain.EvaluateLateDataMateriality(params.AmountMinor, params.RecordCount, grossMinor, params.Policy)
		result.OriginalPeriod = original
		result.TargetPeriod = target
		result.Materiality = materiality
		if materiality.Material {
			reopen, err := r.requestPeriodReopenTx(ctx, queries, params.Tenant, original, reason, params.Audit)
			if err != nil {
				return err
			}
			result.Classification = domain.LateDataClassificationReopenCandidate
			result.Reopen = &reopen
			return nil
		}

		adjustmentID, err := newID()
		if err != nil {
			return err
		}
		entryID, err := newID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		effectiveDate := domain.PeriodAdjustmentDate(target, now)
		entryType := domain.FinancialEntryAdjustmentCredit
		if params.Direction == domain.FinancialDirectionOut {
			entryType = domain.FinancialEntryAdjustmentDebit
		}
		provenance, err := json.Marshal(map[string]any{
			"prior_period_adjustment_id":  adjustmentID,
			"original_period_id":          original.ID,
			"target_period_id":            target.ID,
			"original_financial_entry_id": originalEntry.ID,
			"reason":                      reason,
			"evidence":                    evidence,
		})
		if err != nil {
			return fmt.Errorf("marshal prior-period adjustment provenance: %w", err)
		}
		if _, err := r.createFinancialEntry(ctx, queries, entryID, CreateFinancialEntryParams{
			Tenant:                params.Tenant,
			ProviderAccountID:     originalEntry.ProviderAccountID,
			ProviderTransactionID: originalEntry.ProviderTransactionID,
			EntryType:             entryType,
			Direction:             params.Direction,
			AmountMinor:           params.AmountMinor,
			Currency:              originalEntry.Currency,
			OccurredAt:            now,
			EffectiveDate:         effectiveDate,
			Source:                domain.FinancialEntrySourceManual,
			Provenance:            provenance,
			Status:                domain.FinancialEntryStatusActive,
			SourceKey:             "prior_period_adjustment:" + adjustmentID.String(),
		}, false); err != nil {
			return err
		}
		adjustmentRow, err := queries.CreatePriorPeriodAdjustment(ctx, sqlcgen.CreatePriorPeriodAdjustmentParams{
			ID:                       adjustmentID,
			OrganizationID:           params.Tenant.OrganizationID(),
			OriginalPeriodID:         original.ID,
			TargetPeriodID:           target.ID,
			OriginalFinancialEntryID: originalEntry.ID,
			FinancialEntryID:         entryID,
			ProviderAccountID:        originalEntry.ProviderAccountID,
			AmountMinor:              params.AmountMinor,
			Currency:                 originalEntry.Currency,
			Direction:                string(params.Direction),
			Reason:                   reason,
			Evidence:                 evidence,
			CreatedBy:                nullableUUID(params.Audit.ActorID),
		})
		if err != nil {
			return mapError(err)
		}
		adjustment := priorPeriodAdjustmentFromRow(adjustmentRow)
		after, err := json.Marshal(priorPeriodAdjustmentAuditPayload(adjustment))
		if err != nil {
			return fmt.Errorf("marshal prior-period adjustment audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionPriorPeriodAdjustmentCreate,
			EntityType: auditEntityPriorPeriodAdjustment,
			EntityID:   adjustment.ID,
			After:      after,
			Reason:     reason,
		}); err != nil {
			return err
		}
		result.Classification = domain.LateDataClassificationPriorPeriodAdjustment
		result.Adjustment = &adjustment
		return nil
	})
	if err != nil {
		return ClassifyLateDataResult{}, err
	}
	return result, nil
}

type priorPeriodAdjustmentAudit struct {
	ID                       uuid.UUID       `json:"id"`
	OriginalPeriodID         uuid.UUID       `json:"original_period_id"`
	TargetPeriodID           uuid.UUID       `json:"target_period_id"`
	OriginalFinancialEntryID uuid.UUID       `json:"original_financial_entry_id"`
	FinancialEntryID         uuid.UUID       `json:"financial_entry_id"`
	ProviderAccountID        uuid.UUID       `json:"provider_account_id"`
	AmountMinor              int64           `json:"amount_minor"`
	Currency                 string          `json:"currency"`
	Direction                string          `json:"direction"`
	Reason                   string          `json:"reason"`
	Evidence                 json.RawMessage `json:"evidence"`
	CreatedBy                *uuid.UUID      `json:"created_by,omitempty"`
	CreatedAt                time.Time       `json:"created_at"`
}

func priorPeriodAdjustmentAuditPayload(adjustment domain.PriorPeriodAdjustment) priorPeriodAdjustmentAudit {
	return priorPeriodAdjustmentAudit{
		ID:                       adjustment.ID,
		OriginalPeriodID:         adjustment.OriginalPeriodID,
		TargetPeriodID:           adjustment.TargetPeriodID,
		OriginalFinancialEntryID: adjustment.OriginalFinancialEntryID,
		FinancialEntryID:         adjustment.FinancialEntryID,
		ProviderAccountID:        adjustment.ProviderAccountID,
		AmountMinor:              adjustment.AmountMinor,
		Currency:                 adjustment.Currency,
		Direction:                string(adjustment.Direction),
		Reason:                   adjustment.Reason,
		Evidence:                 adjustment.Evidence,
		CreatedBy:                adjustment.CreatedBy,
		CreatedAt:                adjustment.CreatedAt,
	}
}

func priorPeriodAdjustmentFromRow(row sqlcgen.PriorPeriodAdjustment) domain.PriorPeriodAdjustment {
	return domain.PriorPeriodAdjustment{
		ID:                       row.ID,
		OrganizationID:           row.OrganizationID,
		OriginalPeriodID:         row.OriginalPeriodID,
		TargetPeriodID:           row.TargetPeriodID,
		OriginalFinancialEntryID: row.OriginalFinancialEntryID,
		FinancialEntryID:         row.FinancialEntryID,
		ProviderAccountID:        row.ProviderAccountID,
		AmountMinor:              row.AmountMinor,
		Currency:                 row.Currency,
		Direction:                domain.FinancialDirection(row.Direction),
		Reason:                   row.Reason,
		Evidence:                 json.RawMessage(row.Evidence),
		CreatedBy:                uuidPtr(row.CreatedBy),
		CreatedAt:                row.CreatedAt.Time.UTC(),
	}
}

type periodAudit struct {
	ID           uuid.UUID                  `json:"id"`
	StartDate    string                     `json:"start_date"`
	EndDate      string                     `json:"end_date"`
	Timezone     string                     `json:"timezone"`
	Status       string                     `json:"status"`
	Version      int                        `json:"version"`
	CloseSummary *domain.PeriodCloseSummary `json:"close_summary,omitempty"`
	Note         string                     `json:"note,omitempty"`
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

func periodCloseAuditPayload(period domain.Period, summary domain.PeriodCloseSummary, note string) periodAudit {
	payload := periodAuditPayload(period)
	payload.CloseSummary = &summary
	payload.Note = note
	return payload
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
