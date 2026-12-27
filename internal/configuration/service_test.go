package configuration

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	feeSchedules    []domain.FeeSchedule
	reservePolicies []domain.ReservePolicy
	expectedWindows []domain.ExpectedWindow
	matchingRules   []domain.MatchingRule
	feeSchedule     domain.FeeSchedule
	reservePolicy   domain.ReservePolicy
	expectedWindow  domain.ExpectedWindow
	matchingRule    domain.MatchingRule
	err             error

	lastFeeCreate     repository.CreateFeeScheduleParams
	lastFeeUpdate     repository.UpdateFeeScheduleMetadataParams
	lastReserveCreate repository.CreateReservePolicyParams
	lastReserveUpdate repository.UpdateReservePolicyStatusParams
	lastWindowCreate  repository.CreateExpectedWindowParams
	lastWindowUpdate  repository.UpdateExpectedWindowMetadataParams
	lastRuleCreate    repository.CreateMatchingRuleParams
	lastRuleUpdate    repository.UpdateMatchingRuleStatusParams
}

func (s *fakeStore) CreateFeeSchedule(_ context.Context, params repository.CreateFeeScheduleParams) (domain.FeeSchedule, error) {
	s.lastFeeCreate = params
	return s.feeSchedule, s.err
}

func (s *fakeStore) GetFeeSchedule(context.Context, repository.Tenant, uuid.UUID) (domain.FeeSchedule, error) {
	return s.feeSchedule, s.err
}

func (s *fakeStore) ListFeeSchedulesByProvider(context.Context, repository.Tenant, uuid.UUID) ([]domain.FeeSchedule, error) {
	return s.feeSchedules, s.err
}

func (s *fakeStore) UpdateFeeScheduleMetadata(_ context.Context, params repository.UpdateFeeScheduleMetadataParams) (domain.FeeSchedule, error) {
	s.lastFeeUpdate = params
	return s.feeSchedule, s.err
}

func (s *fakeStore) CreateReservePolicy(_ context.Context, params repository.CreateReservePolicyParams) (domain.ReservePolicy, error) {
	s.lastReserveCreate = params
	return s.reservePolicy, s.err
}

func (s *fakeStore) GetReservePolicy(context.Context, repository.Tenant, uuid.UUID) (domain.ReservePolicy, error) {
	return s.reservePolicy, s.err
}

func (s *fakeStore) ListReservePoliciesByProvider(context.Context, repository.Tenant, uuid.UUID) ([]domain.ReservePolicy, error) {
	return s.reservePolicies, s.err
}

func (s *fakeStore) UpdateReservePolicyStatus(_ context.Context, params repository.UpdateReservePolicyStatusParams) (domain.ReservePolicy, error) {
	s.lastReserveUpdate = params
	return s.reservePolicy, s.err
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func today() string {
	return time.Now().UTC().Add(7 * time.Hour).Format("2006-01-02")
}

func tomorrow() string {
	return time.Now().UTC().Add(7*time.Hour + 24*time.Hour).Format("2006-01-02")
}

func yesterday() string {
	return time.Now().UTC().Add(7*time.Hour - 24*time.Hour).Format("2006-01-02")
}

func TestCreateFeeScheduleValidation(t *testing.T) {
	service := NewService(&fakeStore{})
	providerID := uuid.New()

	tests := []struct {
		name      string
		input     CreateFeeScheduleInput
		wantField string
	}{
		{
			name:      "invalid percentage",
			input:     CreateFeeScheduleInput{Percentage: "1.5", EffectiveFrom: today()},
			wantField: "percentage",
		},
		{
			name:      "negative fixed fee",
			input:     CreateFeeScheduleInput{Percentage: "0.025", FixedFeeMinor: -1, EffectiveFrom: today()},
			wantField: "fixed_fee_minor",
		},
		{
			name:      "invalid vat",
			input:     CreateFeeScheduleInput{Percentage: "0.025", VATRate: "abc", EffectiveFrom: today()},
			wantField: "vat_rate",
		},
		{
			name:      "invalid basis",
			input:     CreateFeeScheduleInput{Percentage: "0.025", WithholdingBasis: "net", EffectiveFrom: today()},
			wantField: "withholding_basis",
		},
		{
			name:      "past effective date",
			input:     CreateFeeScheduleInput{Percentage: "0.025", EffectiveFrom: yesterday()},
			wantField: "effective_from",
		},
		{
			name:      "effective to before from",
			input:     CreateFeeScheduleInput{Percentage: "0.025", EffectiveFrom: tomorrow(), EffectiveTo: today()},
			wantField: "effective_to",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateFeeSchedule(context.Background(), testTenant(t), AuditInfo{}, providerID, test.input)
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			found := false
			for _, field := range validation.Fields {
				if field.Field == test.wantField {
					found = true
				}
			}
			if !found {
				t.Errorf("fields = %+v, want %s", validation.Fields, test.wantField)
			}
		})
	}
}

func TestCreateFeeScheduleDefaults(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	providerID := uuid.New()

	_, err := service.CreateFeeSchedule(context.Background(), testTenant(t), AuditInfo{}, providerID, CreateFeeScheduleInput{
		Percentage:    "0.025",
		EffectiveFrom: today(),
	})
	if err != nil {
		t.Fatalf("CreateFeeSchedule() error = %v", err)
	}
	if store.lastFeeCreate.VATRate != "0.0000" {
		t.Errorf("VATRate = %q, want 0.0000", store.lastFeeCreate.VATRate)
	}
	if store.lastFeeCreate.WithholdingBasis != domain.WithholdingBasisGross {
		t.Errorf("WithholdingBasis = %q, want gross", store.lastFeeCreate.WithholdingBasis)
	}
	if store.lastFeeCreate.EffectiveTo != nil {
		t.Errorf("EffectiveTo = %v, want nil", store.lastFeeCreate.EffectiveTo)
	}
}

func TestUpdateFeeScheduleImmutable(t *testing.T) {
	service := NewService(&fakeStore{})
	percentage := "0.05"
	_, err := service.UpdateFeeSchedule(context.Background(), testTenant(t), AuditInfo{}, uuid.New(), UpdateFeeScheduleInput{
		Percentage: &percentage,
	})
	if !errors.Is(err, ErrImmutable) {
		t.Fatalf("error = %v, want ErrImmutable", err)
	}
}

func TestUpdateFeeScheduleMetadata(t *testing.T) {
	effectiveFrom := time.Now().UTC().Add(7 * time.Hour).Truncate(24 * time.Hour)
	store := &fakeStore{feeSchedule: domain.FeeSchedule{EffectiveFrom: effectiveFrom}}
	service := NewService(store)
	status := "inactive"
	effectiveTo := effectiveFrom.Add(30 * 24 * time.Hour).Format("2006-01-02")

	_, err := service.UpdateFeeSchedule(context.Background(), testTenant(t), AuditInfo{}, uuid.New(), UpdateFeeScheduleInput{
		Status:      &status,
		EffectiveTo: &effectiveTo,
	})
	if err != nil {
		t.Fatalf("UpdateFeeSchedule() error = %v", err)
	}
	if store.lastFeeUpdate.Status != domain.ConfigStatusInactive {
		t.Errorf("Status = %q, want inactive", store.lastFeeUpdate.Status)
	}
	if store.lastFeeUpdate.EffectiveTo == nil {
		t.Error("EffectiveTo is nil")
	}
}

func TestCreateReservePolicyValidation(t *testing.T) {
	service := NewService(&fakeStore{})
	providerID := uuid.New()

	tests := []struct {
		name      string
		input     CreateReservePolicyInput
		wantField string
	}{
		{
			name:      "invalid rate",
			input:     CreateReservePolicyInput{Rate: "2", EffectiveFrom: today()},
			wantField: "rate",
		},
		{
			name:      "invalid basis",
			input:     CreateReservePolicyInput{Basis: "neto", Rate: "0.05", EffectiveFrom: today()},
			wantField: "basis",
		},
		{
			name:      "invalid frequency",
			input:     CreateReservePolicyInput{Rate: "0.05", ReleaseFrequency: "yearly", EffectiveFrom: today()},
			wantField: "release_frequency",
		},
		{
			name:      "negative delay",
			input:     CreateReservePolicyInput{Rate: "0.05", ReleaseDelayDays: -1, EffectiveFrom: today()},
			wantField: "release_delay_days",
		},
		{
			name:      "future effective date",
			input:     CreateReservePolicyInput{Rate: "0.05", EffectiveFrom: tomorrow()},
			wantField: "effective_from",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateReservePolicy(context.Background(), testTenant(t), AuditInfo{}, providerID, test.input)
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			found := false
			for _, field := range validation.Fields {
				if field.Field == test.wantField {
					found = true
				}
			}
			if !found {
				t.Errorf("fields = %+v, want %s", validation.Fields, test.wantField)
			}
		})
	}
}

func TestCreateReservePolicyDefaults(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	_, err := service.CreateReservePolicy(context.Background(), testTenant(t), AuditInfo{}, uuid.New(), CreateReservePolicyInput{
		Rate:          "0.05",
		EffectiveFrom: today(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy() error = %v", err)
	}
	if store.lastReserveCreate.Basis != domain.ReserveBasisGross {
		t.Errorf("Basis = %q, want gross", store.lastReserveCreate.Basis)
	}
	if store.lastReserveCreate.ReleaseFrequency != domain.ReleaseFrequencyDaily {
		t.Errorf("ReleaseFrequency = %q, want daily", store.lastReserveCreate.ReleaseFrequency)
	}
}

func TestUpdateReservePolicyImmutable(t *testing.T) {
	service := NewService(&fakeStore{})
	rate := "0.1"
	_, err := service.UpdateReservePolicy(context.Background(), testTenant(t), AuditInfo{}, uuid.New(), UpdateReservePolicyInput{
		Rate: &rate,
	})
	if !errors.Is(err, ErrImmutable) {
		t.Fatalf("error = %v, want ErrImmutable", err)
	}
}

func (s *fakeStore) CreateExpectedWindow(_ context.Context, params repository.CreateExpectedWindowParams) (domain.ExpectedWindow, error) {
	s.lastWindowCreate = params
	return s.expectedWindow, s.err
}

func (s *fakeStore) GetExpectedWindow(context.Context, repository.Tenant, uuid.UUID) (domain.ExpectedWindow, error) {
	return s.expectedWindow, s.err
}

func (s *fakeStore) ListExpectedWindows(context.Context, repository.ListExpectedWindowsParams) ([]domain.ExpectedWindow, error) {
	return s.expectedWindows, s.err
}

func (s *fakeStore) UpdateExpectedWindowMetadata(_ context.Context, params repository.UpdateExpectedWindowMetadataParams) (domain.ExpectedWindow, error) {
	s.lastWindowUpdate = params
	return s.expectedWindow, s.err
}

func (s *fakeStore) CreateMatchingRule(_ context.Context, params repository.CreateMatchingRuleParams) (domain.MatchingRule, error) {
	s.lastRuleCreate = params
	return s.matchingRule, s.err
}

func (s *fakeStore) GetMatchingRule(context.Context, repository.Tenant, uuid.UUID) (domain.MatchingRule, error) {
	return s.matchingRule, s.err
}

func (s *fakeStore) ListMatchingRules(context.Context, repository.ListMatchingRulesParams) ([]domain.MatchingRule, error) {
	return s.matchingRules, s.err
}

func (s *fakeStore) UpdateMatchingRuleStatus(_ context.Context, params repository.UpdateMatchingRuleStatusParams) (domain.MatchingRule, error) {
	s.lastRuleUpdate = params
	return s.matchingRule, s.err
}

func TestCreateExpectedWindowValidation(t *testing.T) {
	service := NewService(&fakeStore{})
	providerID := uuid.New()

	tests := []struct {
		name      string
		input     CreateExpectedWindowInput
		wantField string
	}{
		{
			name:      "missing payment method",
			input:     CreateExpectedWindowInput{ProviderAccountID: providerID, WindowDays: 2, EffectiveFrom: today()},
			wantField: "payment_method",
		},
		{
			name:      "negative window",
			input:     CreateExpectedWindowInput{ProviderAccountID: providerID, PaymentMethod: "va", WindowDays: -1, EffectiveFrom: today()},
			wantField: "window_days",
		},
		{
			name:      "future effective date",
			input:     CreateExpectedWindowInput{ProviderAccountID: providerID, PaymentMethod: "va", WindowDays: 2, EffectiveFrom: tomorrow()},
			wantField: "effective_from",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateExpectedWindow(context.Background(), testTenant(t), AuditInfo{}, test.input)
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			found := false
			for _, field := range validation.Fields {
				if field.Field == test.wantField {
					found = true
				}
			}
			if !found {
				t.Errorf("fields = %+v, want %s", validation.Fields, test.wantField)
			}
		})
	}
}

func TestCreateExpectedWindowNormalizesMethod(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	_, err := service.CreateExpectedWindow(context.Background(), testTenant(t), AuditInfo{}, CreateExpectedWindowInput{
		ProviderAccountID: uuid.New(),
		PaymentMethod:     " VA ",
		WindowDays:        2,
		EffectiveFrom:     today(),
	})
	if err != nil {
		t.Fatalf("CreateExpectedWindow() error = %v", err)
	}
	if store.lastWindowCreate.PaymentMethod != "va" {
		t.Errorf("PaymentMethod = %q, want va", store.lastWindowCreate.PaymentMethod)
	}
}

func TestUpdateExpectedWindowImmutable(t *testing.T) {
	service := NewService(&fakeStore{})
	windowDays := 3
	_, err := service.UpdateExpectedWindow(context.Background(), testTenant(t), AuditInfo{}, uuid.New(), UpdateExpectedWindowInput{
		WindowDays: &windowDays,
	})
	if !errors.Is(err, ErrImmutable) {
		t.Fatalf("error = %v, want ErrImmutable", err)
	}
}

func TestCreateMatchingRuleValidation(t *testing.T) {
	service := NewService(&fakeStore{})

	tests := []struct {
		name      string
		input     CreateMatchingRuleInput
		wantField string
	}{
		{
			name:      "invalid layer",
			input:     CreateMatchingRuleInput{Layer: "paymentz", Name: "rule", Priority: 1, MatchType: "exact"},
			wantField: "layer",
		},
		{
			name:      "missing name",
			input:     CreateMatchingRuleInput{Layer: "payment", Priority: 1, MatchType: "exact"},
			wantField: "name",
		},
		{
			name:      "invalid priority",
			input:     CreateMatchingRuleInput{Layer: "payment", Name: "rule", Priority: 0, MatchType: "exact"},
			wantField: "priority",
		},
		{
			name:      "invalid match type",
			input:     CreateMatchingRuleInput{Layer: "payment", Name: "rule", Priority: 1, MatchType: "fuzzy"},
			wantField: "match_type",
		},
		{
			name:      "invalid conditions",
			input:     CreateMatchingRuleInput{Layer: "payment", Name: "rule", Priority: 1, MatchType: "exact", Conditions: []byte(`[{"field":"amount","operator":"between","value":1}]`)},
			wantField: "conditions",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateMatchingRule(context.Background(), testTenant(t), AuditInfo{}, test.input)
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			found := false
			for _, field := range validation.Fields {
				if field.Field == test.wantField {
					found = true
				}
			}
			if !found {
				t.Errorf("fields = %+v, want %s", validation.Fields, test.wantField)
			}
		})
	}
}

func TestCreateMatchingRuleCanonicalConditions(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)

	_, err := service.CreateMatchingRule(context.Background(), testTenant(t), AuditInfo{}, CreateMatchingRuleInput{
		Layer:      "payment",
		Name:       " Reference match ",
		Priority:   1,
		MatchType:  "exact",
		Conditions: []byte(`[{"value":"ORD-1","operator":"eq","field":"merchant_order_ref"}]`),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule() error = %v", err)
	}
	if store.lastRuleCreate.Name != "Reference match" {
		t.Errorf("Name = %q, want trimmed", store.lastRuleCreate.Name)
	}
	if string(store.lastRuleCreate.Conditions) != `[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]` {
		t.Errorf("Conditions = %s", store.lastRuleCreate.Conditions)
	}
}

func TestUpdateMatchingRuleImmutable(t *testing.T) {
	service := NewService(&fakeStore{})
	priority := 2
	_, err := service.UpdateMatchingRule(context.Background(), testTenant(t), AuditInfo{}, uuid.New(), UpdateMatchingRuleInput{
		Priority: &priority,
	})
	if !errors.Is(err, ErrImmutable) {
		t.Fatalf("error = %v, want ErrImmutable", err)
	}
}
