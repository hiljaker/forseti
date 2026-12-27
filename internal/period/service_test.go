package period

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	createParams repository.CreatePeriodParams
	created      domain.Period
	createErr    error
	createCalled bool

	getPeriod domain.Period
	getErr    error

	listParams repository.ListPeriodsParams
	listItems  []domain.Period
	listErr    error

	reopenParams repository.RequestPeriodReopenParams
	reopenResult repository.RequestPeriodReopenResult
	reopenErr    error
	reopenCalled bool

	closeParams repository.ClosePeriodParams
	closeResult repository.ClosePeriodResult
	closeErr    error
	closeCalled bool

	lateDataParams repository.ClassifyLateDataParams
	lateDataResult repository.ClassifyLateDataResult
	lateDataErr    error
	lateDataCalled bool
}

func (f *fakeStore) CreatePeriod(_ context.Context, params repository.CreatePeriodParams, _ repository.AuditInfo) (domain.Period, error) {
	f.createParams = params
	f.createCalled = true
	return f.created, f.createErr
}

func (f *fakeStore) GetPeriod(context.Context, repository.Tenant, uuid.UUID) (domain.Period, error) {
	return f.getPeriod, f.getErr
}

func (f *fakeStore) ListPeriods(_ context.Context, params repository.ListPeriodsParams) ([]domain.Period, error) {
	f.listParams = params
	return f.listItems, f.listErr
}

func (f *fakeStore) RequestPeriodReopen(_ context.Context, params repository.RequestPeriodReopenParams) (repository.RequestPeriodReopenResult, error) {
	f.reopenParams = params
	f.reopenCalled = true
	return f.reopenResult, f.reopenErr
}

func (f *fakeStore) ClosePeriod(_ context.Context, params repository.ClosePeriodParams) (repository.ClosePeriodResult, error) {
	f.closeParams = params
	f.closeCalled = true
	return f.closeResult, f.closeErr
}

func (f *fakeStore) ClassifyLateData(_ context.Context, params repository.ClassifyLateDataParams) (repository.ClassifyLateDataResult, error) {
	f.lateDataParams = params
	f.lateDataCalled = true
	return f.lateDataResult, f.lateDataErr
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func TestCreatePeriodValidation(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, Config{})
	tenant := testTenant(t)
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser, ActorID: func() *uuid.UUID { id := uuid.New(); return &id }()}

	_, err := service.Create(context.Background(), tenant, audit, CreateInput{
		StartDate: "2026-01-31",
		EndDate:   "2026-01-01",
		Timezone:  "UTC",
	})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("Create() error = %v, want ValidationError", err)
	}
	fields := make(map[string]bool, len(validation.Fields))
	for _, field := range validation.Fields {
		fields[field.Field] = true
	}
	for _, expected := range []string{"end_date", "timezone"} {
		if !fields[expected] {
			t.Errorf("missing validation field %q; fields=%+v", expected, validation.Fields)
		}
	}
	if store.createCalled {
		t.Error("store should not be called on validation error")
	}

	_, err = service.Create(context.Background(), tenant, audit, CreateInput{StartDate: "not-a-date", EndDate: "2026-01-01"})
	if !errors.As(err, &validation) || len(validation.Fields) != 1 || validation.Fields[0].Field != "start_date" {
		t.Fatalf("invalid start error = %v", err)
	}
}

func TestCreatePeriodDailyMonthlyAndTimezone(t *testing.T) {
	store := &fakeStore{created: domain.Period{ID: uuid.New(), Status: domain.PeriodStatusOpen}}
	service := NewService(store, Config{})
	tenant := testTenant(t)
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser}
	daily, err := service.Create(context.Background(), tenant, audit, CreateInput{
		StartDate: "2026-01-15",
		EndDate:   "2026-01-15",
		Timezone:  "gmt+7",
	})
	if err != nil {
		t.Fatalf("Create(daily) error = %v", err)
	}
	if daily.Status != domain.PeriodStatusOpen {
		t.Errorf("daily = %+v", daily)
	}
	if store.createParams.Timezone != domain.PeriodTimezoneGMTPlus7 {
		t.Errorf("timezone = %q, want GMT+7", store.createParams.Timezone)
	}
	if !store.createParams.StartDate.Equal(time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)) ||
		!store.createParams.EndDate.Equal(time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("dates = %s..%s", store.createParams.StartDate, store.createParams.EndDate)
	}

	if _, err := service.Create(context.Background(), tenant, audit, CreateInput{
		StartDate: "2026-01-01",
		EndDate:   "2026-01-31",
	}); err != nil {
		t.Fatalf("Create(monthly) error = %v", err)
	}
	if store.createParams.Timezone != domain.PeriodTimezoneGMTPlus7 {
		t.Errorf("default timezone = %q, want GMT+7", store.createParams.Timezone)
	}
	if !store.createParams.StartDate.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) ||
		!store.createParams.EndDate.Equal(time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("monthly dates = %s..%s", store.createParams.StartDate, store.createParams.EndDate)
	}

	store.createErr = repository.ErrConflict
	if _, err := service.Create(context.Background(), tenant, audit, CreateInput{
		StartDate: "2026-01-15", EndDate: "2026-02-15",
	}); !errors.Is(err, repository.ErrConflict) {
		t.Fatalf("Create(overlap) error = %v, want ErrConflict", err)
	}
}

func TestClassifyLateDataValidationAndPolicy(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, Config{
		MaterialityAmountMinor: 5_000_000,
		MaterialityPercentBps:  250,
		MaterialityRecordCount: 7,
	})
	tenant := testTenant(t)
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser}
	periodID := uuid.New()
	_, err := service.ClassifyLateData(context.Background(), tenant, audit, periodID, LateDataInput{})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("ClassifyLateData() error = %v, want ValidationError", err)
	}
	fields := make(map[string]bool, len(validation.Fields))
	for _, field := range validation.Fields {
		fields[field.Field] = true
	}
	for _, expected := range []string{"original_financial_entry_id", "amount_minor", "direction", "reason"} {
		if !fields[expected] {
			t.Errorf("missing validation field %q; fields=%+v", expected, validation.Fields)
		}
	}
	entryID := uuid.New()
	store.lateDataResult = repository.ClassifyLateDataResult{
		Classification: domain.LateDataClassificationReopenCandidate,
		Materiality:    domain.LateDataMateriality{AmountMinor: 6_000_000, Material: true},
		OriginalPeriod: domain.Period{ID: periodID},
		TargetPeriod:   domain.Period{ID: uuid.New()},
		Reopen: &repository.RequestPeriodReopenResult{
			Period:   domain.Period{ID: periodID, Status: domain.PeriodStatusPendingReopen},
			Approval: domain.Approval{ID: uuid.New(), Status: domain.ApprovalStatusPending},
		},
	}
	result, err := service.ClassifyLateData(context.Background(), tenant, audit, periodID, LateDataInput{
		OriginalFinancialEntryID: entryID,
		AmountMinor:              6_000_000,
		Direction:                " IN ",
		RecordCount:              0,
		Reason:                   "  data terlambat  ",
		Evidence:                 json.RawMessage(`{"ref":"1"}`),
	})
	if err != nil {
		t.Fatalf("ClassifyLateData() error = %v", err)
	}
	if !store.lateDataCalled || store.lateDataParams.OriginalPeriodID != periodID ||
		store.lateDataParams.OriginalFinancialEntryID != entryID || store.lateDataParams.Direction != domain.FinancialDirectionIn ||
		store.lateDataParams.RecordCount != 1 || store.lateDataParams.Reason != "data terlambat" ||
		store.lateDataParams.Policy.AmountMinor != 5_000_000 || store.lateDataParams.Policy.PercentBps != 250 ||
		store.lateDataParams.Policy.RecordCount != 7 {
		t.Errorf("late data params = %+v", store.lateDataParams)
	}
	if result.ReopenPeriod == nil || result.Approval == nil || result.Classification != domain.LateDataClassificationReopenCandidate {
		t.Errorf("result = %+v", result)
	}

	store.lateDataErr = repository.ErrNoOpenPeriodForLateData
	if _, err := service.ClassifyLateData(context.Background(), tenant, audit, periodID, LateDataInput{
		OriginalFinancialEntryID: entryID, AmountMinor: 1000, Direction: "out", Reason: "x", Evidence: json.RawMessage(`[]`),
	}); !errors.As(err, &validation) {
		t.Fatalf("invalid evidence error = %v, want ValidationError", err)
	}
}

func TestClosePeriodValidationAndNoteRequired(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store, Config{})
	tenant := testTenant(t)
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser}
	_, err := service.Close(context.Background(), tenant, audit, uuid.New(), CloseInput{Note: string(make([]byte, 1001))})
	var validation *ValidationError
	if !errors.As(err, &validation) || len(validation.Fields) != 1 || validation.Fields[0].Field != "note" {
		t.Fatalf("Close(long note) error = %v", err)
	}
	store.closeErr = repository.ErrPeriodCloseNoteRequired
	_, err = service.Close(context.Background(), tenant, audit, uuid.New(), CloseInput{})
	if !errors.As(err, &validation) || validation.Fields[0].Field != "note" {
		t.Fatalf("Close(note required) error = %v", err)
	}
	store.closeErr = nil
	store.closeResult = repository.ClosePeriodResult{
		Period:  domain.Period{ID: uuid.New(), Status: domain.PeriodStatusClosed, Version: 2},
		Summary: domain.PeriodCloseSummary{OpenMedium: 1, OpenTotal: 1},
	}
	result, err := service.Close(context.Background(), tenant, audit, uuid.New(), CloseInput{Note: "  bawa medium  "})
	if err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if !store.closeCalled || store.closeParams.Note != "bawa medium" || result.Period.Status != domain.PeriodStatusClosed {
		t.Errorf("close params=%+v result=%+v", store.closeParams, result)
	}
}

func TestRequestPeriodReopen(t *testing.T) {
	store := &fakeStore{reopenResult: repository.RequestPeriodReopenResult{
		Period:   domain.Period{ID: uuid.New(), Status: domain.PeriodStatusPendingReopen},
		Approval: domain.Approval{ID: uuid.New(), Status: domain.ApprovalStatusPending},
	}}
	service := NewService(store, Config{})
	tenant := testTenant(t)
	audit := repository.AuditInfo{ActorType: domain.AuditActorUser}
	_, err := service.RequestReopen(context.Background(), tenant, audit, uuid.New(), ReopenInput{Reason: "  "})
	var validation *ValidationError
	if !errors.As(err, &validation) || len(validation.Fields) != 1 || validation.Fields[0].Field != "reason" {
		t.Fatalf("RequestReopen(empty) error = %v", err)
	}
	result, err := service.RequestReopen(context.Background(), tenant, audit, uuid.New(), ReopenInput{Reason: "  data terlambat  "})
	if err != nil {
		t.Fatalf("RequestReopen() error = %v", err)
	}
	if !store.reopenCalled || store.reopenParams.Reason != "data terlambat" || result.Approval.ID == uuid.Nil {
		t.Errorf("reopen params=%+v result=%+v", store.reopenParams, result)
	}
}

func TestListPeriodsValidationAndFilter(t *testing.T) {
	store := &fakeStore{listItems: []domain.Period{{ID: uuid.New()}}}
	service := NewService(store, Config{})
	tenant := testTenant(t)

	_, err := service.List(context.Background(), tenant, ListInput{Status: "invalid", Limit: 500})
	var validation *ValidationError
	if !errors.As(err, &validation) || len(validation.Fields) != 2 {
		t.Fatalf("List() error = %v, want 2 validation fields", err)
	}

	items, err := service.List(context.Background(), tenant, ListInput{Status: "CLOSED"})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(items) != 1 {
		t.Errorf("items = %+v", items)
	}
	if store.listParams.Status == nil || *store.listParams.Status != domain.PeriodStatusClosed {
		t.Errorf("status filter = %v", store.listParams.Status)
	}
	if store.listParams.Limit != 50 {
		t.Errorf("default limit = %d, want 50", store.listParams.Limit)
	}
}
