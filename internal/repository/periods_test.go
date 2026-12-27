package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestClosePeriodGateAndIdempotency(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Close Period Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Close Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	period, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod() error = %v", err)
	}
	createException := func(reason string, evaluatedAt time.Time) domain.ExceptionCase {
		t.Helper()
		created, _, err := repo.CreateExceptionIfAbsent(ctx, repository.CreateExceptionParams{
			Tenant:      tenant,
			ReasonCode:  reason,
			EntityType:  "bank_statement",
			EntityID:    uuid.New(),
			Currency:    "IDR",
			EvaluatedAt: evaluatedAt,
			Audit:       testAuditInfo(),
		})
		if err != nil {
			t.Fatalf("CreateExceptionIfAbsent(%s) error = %v", reason, err)
		}
		return created
	}
	resolve := func(exceptionID uuid.UUID) {
		t.Helper()
		if _, err := repo.SubmitExceptionResolution(ctx, repository.SubmitExceptionResolutionParams{
			Tenant: tenant, ID: exceptionID, ResolutionType: domain.ExceptionResolutionAutoMatched,
			ReasonCode: "BANK_FEE", Note: "selesai", Evidence: json.RawMessage(`{"ref":"1"}`), Audit: testAuditInfo(),
		}); err != nil {
			t.Fatalf("SubmitExceptionResolution() error = %v", err)
		}
	}
	jan10 := time.Date(2026, 1, 10, 10, 0, 0, 0, time.UTC)
	critical := createException("DUPLICATE_TRANSACTION", jan10)
	audit := testAuditInfo()
	_, err = repo.ClosePeriod(ctx, repository.ClosePeriodParams{Tenant: tenant, ID: period.ID, Audit: audit})
	var blocked *repository.PeriodCloseBlockedError
	if !errors.As(err, &blocked) || blocked.Summary.OpenCritical != 1 {
		t.Fatalf("ClosePeriod(critical) error = %v, want blocked OpenCritical=1", err)
	}
	current, _ := repo.GetPeriod(ctx, tenant, period.ID)
	if current.Status != domain.PeriodStatusOpen {
		t.Errorf("period status after blocked close = %s", current.Status)
	}

	high := createException("MISSING_PROVIDER_RECORD", jan10.Add(24*time.Hour))
	resolve(critical.ID)
	_, err = repo.ClosePeriod(ctx, repository.ClosePeriodParams{Tenant: tenant, ID: period.ID, Audit: audit})
	if !errors.As(err, &blocked) || blocked.Summary.OpenHigh != 1 || blocked.Summary.OpenCritical != 0 {
		t.Fatalf("ClosePeriod(high) error = %v, want blocked OpenHigh=1", err)
	}

	resolve(high.ID)
	medium := createException("BANK_FEE", jan10.Add(48*time.Hour))
	if _, err := repo.ClosePeriod(ctx, repository.ClosePeriodParams{Tenant: tenant, ID: period.ID, Audit: audit}); !errors.Is(err, repository.ErrPeriodCloseNoteRequired) {
		t.Fatalf("ClosePeriod(medium without note) error = %v, want ErrPeriodCloseNoteRequired", err)
	}
	closed, err := repo.ClosePeriod(ctx, repository.ClosePeriodParams{
		Tenant: tenant, ID: period.ID, Note: "bawa medium", Audit: audit,
	})
	if err != nil {
		t.Fatalf("ClosePeriod() error = %v", err)
	}
	if closed.Period.Status != domain.PeriodStatusClosed || closed.Period.ClosedAt == nil || closed.Period.ClosedBy == nil ||
		*closed.Period.ClosedBy != *audit.ActorID || closed.Period.Version != 2 {
		t.Errorf("closed period = %+v", closed.Period)
	}
	if closed.Summary.OpenMedium != 1 || closed.Summary.OpenTotal != 1 || closed.Summary.ResolvedTotal != 2 ||
		closed.Summary.RunCount != 0 || closed.Summary.LastRunID != nil {
		t.Errorf("summary = %+v", closed.Summary)
	}
	var exceptionCount int
	if err := testPool.QueryRow(ctx, `SELECT COUNT(*)::int FROM exception_cases WHERE organization_id = $1`, tenant.OrganizationID()).Scan(&exceptionCount); err != nil {
		t.Fatalf("count exceptions: %v", err)
	}
	if exceptionCount != 3 {
		t.Errorf("exceptions after close = %d, want 3", exceptionCount)
	}
	loaded, err := repo.GetExceptionCase(ctx, tenant, medium.ID)
	if err != nil || loaded.ID != medium.ID {
		t.Errorf("medium exception missing after close: %+v err=%v", loaded, err)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "period", period.ID)
	if err != nil || len(events) != 2 || events[1].Action != "period.close" {
		t.Fatalf("period audit events = %+v err=%v", events, err)
	}
	var closeAfter map[string]any
	if err := json.Unmarshal(events[1].After, &closeAfter); err != nil {
		t.Fatalf("unmarshal close audit: %v", err)
	}
	if closeAfter["status"] != "closed" || closeAfter["close_summary"] == nil || closeAfter["note"] != "bawa medium" {
		t.Errorf("close audit after = %v", closeAfter)
	}

	idempotent, err := repo.ClosePeriod(ctx, repository.ClosePeriodParams{Tenant: tenant, ID: period.ID, Note: "again", Audit: audit})
	if err != nil {
		t.Fatalf("ClosePeriod(idempotent) error = %v", err)
	}
	if idempotent.Period.ClosedAt == nil || !idempotent.Period.ClosedAt.Equal(*closed.Period.ClosedAt) ||
		idempotent.Period.Version != closed.Period.Version {
		t.Errorf("idempotent close changed period: before=%+v after=%+v", closed.Period, idempotent.Period)
	}
	events, _ = repo.ListAuditEventsByEntity(ctx, tenant, "period", period.ID)
	if len(events) != 2 {
		t.Errorf("idempotent close added audit event: %+v", events)
	}
	if _, err := repo.ClosePeriod(ctx, repository.ClosePeriodParams{Tenant: otherTenant, ID: period.ID, Audit: audit}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("cross-org close error = %v, want ErrNotFound", err)
	}

	reopening, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(second) error = %v", err)
	}
	if _, err := testPool.Exec(ctx, `UPDATE periods SET status = 'pending_reopen' WHERE organization_id = $1 AND id = $2`,
		tenant.OrganizationID(), reopening.ID); err != nil {
		t.Fatalf("set pending_reopen: %v", err)
	}
	if _, err := repo.ClosePeriod(ctx, repository.ClosePeriodParams{Tenant: tenant, ID: reopening.ID, Audit: audit}); !errors.Is(err, repository.ErrPeriodCloseNotAllowed) {
		t.Errorf("ClosePeriod(pending_reopen) error = %v, want ErrPeriodCloseNotAllowed", err)
	}
}

func TestCreateAndListPeriodsWithOverlapExclusion(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Period Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Other Period Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	dec25 := time.Date(2025, 12, 25, 0, 0, 0, 0, time.UTC)
	jan1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	jan15 := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	jan31 := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	feb1 := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	feb15 := time.Date(2026, 2, 15, 0, 0, 0, 0, time.UTC)
	feb28 := time.Date(2026, 2, 28, 0, 0, 0, 0, time.UTC)

	daily, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: tenant, StartDate: dec25, EndDate: dec25,
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(daily) error = %v", err)
	}
	if daily.Status != domain.PeriodStatusOpen || daily.Timezone != "GMT+7" || daily.Version != 1 {
		t.Errorf("daily = %+v", daily)
	}
	if !daily.StartDate.Equal(dec25) || !daily.EndDate.Equal(dec25) {
		t.Errorf("daily dates = %s..%s", daily.StartDate, daily.EndDate)
	}
	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "period", daily.ID)
	if err != nil || len(events) != 1 || events[0].Action != "period.create" {
		t.Fatalf("period audit events = %+v, err=%v", events, err)
	}
	var auditAfter map[string]any
	if err := json.Unmarshal(events[0].After, &auditAfter); err != nil {
		t.Fatalf("unmarshal period audit: %v", err)
	}
	if auditAfter["start_date"] != "2025-12-25" || auditAfter["timezone"] != "GMT+7" || auditAfter["status"] != "open" {
		t.Errorf("audit after = %v", auditAfter)
	}

	january, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: tenant, StartDate: jan1, EndDate: jan31, Timezone: "GMT+7",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(January) error = %v", err)
	}
	if _, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: tenant, StartDate: jan15, EndDate: feb15,
	}, testAuditInfo()); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("CreatePeriod(partial overlap) error = %v, want ErrConflict", err)
	}
	if _, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: tenant, StartDate: jan1, EndDate: jan31,
	}, testAuditInfo()); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("CreatePeriod(duplicate) error = %v, want ErrConflict", err)
	}
	february, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: tenant, StartDate: feb1, EndDate: feb28,
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(adjacent February) error = %v", err)
	}
	if _, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: tenant, StartDate: feb15, EndDate: feb28,
	}, testAuditInfo()); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("CreatePeriod(overlap February) error = %v, want ErrConflict", err)
	}
	if _, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: tenant, StartDate: feb28, EndDate: feb1,
	}, testAuditInfo()); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreatePeriod(reversed) error = %v, want ErrInvalidReference", err)
	}
	other, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant: otherTenant, StartDate: jan1, EndDate: jan31,
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreatePeriod(other org) error = %v", err)
	}

	periods, err := repo.ListPeriods(ctx, repository.ListPeriodsParams{Tenant: tenant, Limit: 10})
	if err != nil {
		t.Fatalf("ListPeriods() error = %v", err)
	}
	if len(periods) != 3 || periods[0].ID != february.ID || periods[1].ID != january.ID || periods[2].ID != daily.ID {
		t.Errorf("periods = %+v", periods)
	}
	closed := domain.PeriodStatusClosed
	open := domain.PeriodStatusOpen
	openPeriods, err := repo.ListPeriods(ctx, repository.ListPeriodsParams{Tenant: tenant, Status: &open, Limit: 10})
	if err != nil {
		t.Fatalf("ListPeriods(open) error = %v", err)
	}
	if len(openPeriods) != 3 || openPeriods[0].ID != february.ID || openPeriods[1].ID != january.ID || openPeriods[2].ID != daily.ID {
		t.Errorf("open periods = %+v", openPeriods)
	}
	if _, err := testPool.Exec(ctx, `UPDATE periods SET status = 'closed' WHERE organization_id = $1 AND id = $2`, tenant.OrganizationID(), february.ID); err != nil {
		t.Fatalf("update period status: %v", err)
	}
	closedPeriods, err := repo.ListPeriods(ctx, repository.ListPeriodsParams{Tenant: tenant, Status: &closed, Limit: 10})
	if err != nil {
		t.Fatalf("ListPeriods(closed) error = %v", err)
	}
	if len(closedPeriods) != 1 || closedPeriods[0].ID != february.ID {
		t.Errorf("closed periods = %+v", closedPeriods)
	}
	loaded, err := repo.GetPeriod(ctx, tenant, january.ID)
	if err != nil || loaded.ID != january.ID {
		t.Fatalf("GetPeriod() = %+v, err=%v", loaded, err)
	}
	if _, err := repo.GetPeriod(ctx, tenant, other.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetPeriod(cross-org) error = %v, want ErrNotFound", err)
	}
	if !strings.Contains(string(events[0].After), "2025-12-25") {
		t.Errorf("audit after raw = %s", events[0].After)
	}
}
