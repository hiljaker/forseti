package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository"
)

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
