package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func dateOnly(offsetDays int) time.Time {
	now := time.Now().UTC().Add(7 * time.Hour)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, offsetDays)
}

// gmtPlus7Date mengikuti effectiveDate repository: tanggal lokal GMT+7
// direpresentasikan sebagai DATE UTC midnight.
func gmtPlus7Date(value time.Time) time.Time {
	local := value.In(time.FixedZone("GMT+7", 7*60*60))
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

func newProviderAccount(t *testing.T, repo *repository.Repository, tenant repository.Tenant) domain.ProviderAccount {
	t.Helper()
	account, err := repo.CreateProviderAccount(context.Background(), repository.CreateProviderAccountParams{
		Tenant:             tenant,
		ProviderCode:       "alpha",
		Name:               "Alpha",
		ExternalAccountRef: "ext-" + uuid.NewString(),
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateProviderAccount() error = %v", err)
	}
	return account
}

func TestFeeScheduleVersioning(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Fee Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	first, err := repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Percentage:        "0.0250",
		VATRate:           "0.1100",
		WithholdingRate:   "0.0000",
		WithholdingBasis:  domain.WithholdingBasisGross,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateFeeSchedule(first) error = %v", err)
	}
	if first.Version != 1 {
		t.Errorf("Version = %d, want 1", first.Version)
	}
	if first.Percentage != "0.0250" {
		t.Errorf("Percentage = %q, want 0.0250", first.Percentage)
	}

	second, err := repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Percentage:        "0.0300",
		VATRate:           "0.1100",
		WithholdingRate:   "0.0000",
		WithholdingBasis:  domain.WithholdingBasisGross,
		EffectiveFrom:     dateOnly(1),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateFeeSchedule(second) error = %v", err)
	}
	if second.Version != 2 {
		t.Errorf("Version = %d, want 2", second.Version)
	}

	schedules, err := repo.ListFeeSchedulesByProvider(ctx, tenant, account.ID)
	if err != nil {
		t.Fatalf("ListFeeSchedulesByProvider() error = %v", err)
	}
	if len(schedules) != 2 {
		t.Fatalf("schedules = %d, want 2", len(schedules))
	}
	var old domain.FeeSchedule
	for _, schedule := range schedules {
		if schedule.ID == first.ID {
			old = schedule
		}
	}
	if old.EffectiveTo == nil || !old.EffectiveTo.Equal(dateOnly(0)) {
		t.Errorf("old EffectiveTo = %v, want %v", old.EffectiveTo, dateOnly(0))
	}

	_, err = repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Percentage:        "0.0400",
		VATRate:           "0.1100",
		WithholdingRate:   "0.0000",
		WithholdingBasis:  domain.WithholdingBasisGross,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if !errors.Is(err, repository.ErrConflict) {
		t.Errorf("overlapping schedule error = %v, want ErrConflict", err)
	}

	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "fee_schedule", second.ID)
	if err != nil || len(events) != 1 {
		t.Errorf("audit events = %d, %v, want 1", len(events), err)
	}
}

func TestReservePolicyActiveUnique(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Reserve Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	first, err := repo.CreateReservePolicy(ctx, repository.CreateReservePolicyParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Basis:             domain.ReserveBasisGross,
		Rate:              "0.0500",
		ReleaseDelayDays:  90,
		ReleaseFrequency:  domain.ReleaseFrequencyMonthly,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy(first) error = %v", err)
	}

	second, err := repo.CreateReservePolicy(ctx, repository.CreateReservePolicyParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Basis:             domain.ReserveBasisGross,
		Rate:              "0.0700",
		ReleaseDelayDays:  90,
		ReleaseFrequency:  domain.ReleaseFrequencyMonthly,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy(second) error = %v", err)
	}
	if second.Version != 2 {
		t.Errorf("Version = %d, want 2", second.Version)
	}

	first, err = repo.GetReservePolicy(ctx, tenant, first.ID)
	if err != nil {
		t.Fatalf("GetReservePolicy(first) error = %v", err)
	}
	if first.Status != domain.ConfigStatusInactive {
		t.Errorf("first Status = %q, want inactive", first.Status)
	}
}

func TestConfigurationCrossOrganization(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	orgA, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Config A", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(A) error = %v", err)
	}
	orgB, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Config B", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(B) error = %v", err)
	}
	tenantA, _ := repository.NewTenant(orgA.ID)
	tenantB, _ := repository.NewTenant(orgB.ID)
	accountA := newProviderAccount(t, repo, tenantA)

	schedule, err := repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenantA,
		ProviderAccountID: accountA.ID,
		Percentage:        "0.0250",
		VATRate:           "0.0000",
		WithholdingRate:   "0.0000",
		WithholdingBasis:  domain.WithholdingBasisGross,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateFeeSchedule() error = %v", err)
	}

	if _, err := repo.GetFeeSchedule(ctx, tenantB, schedule.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetFeeSchedule(cross-org) error = %v, want ErrNotFound", err)
	}
	schedules, err := repo.ListFeeSchedulesByProvider(ctx, tenantB, accountA.ID)
	if err != nil {
		t.Fatalf("ListFeeSchedulesByProvider(cross-org) error = %v", err)
	}
	if len(schedules) != 0 {
		t.Errorf("cross-org schedules = %d, want 0", len(schedules))
	}
}

func TestExpectedWindowVersioning(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Window Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	first, err := repo.CreateExpectedWindow(ctx, repository.CreateExpectedWindowParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		PaymentMethod:     "va",
		WindowDays:        2,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExpectedWindow(first) error = %v", err)
	}
	if first.Version != 1 {
		t.Errorf("Version = %d, want 1", first.Version)
	}

	second, err := repo.CreateExpectedWindow(ctx, repository.CreateExpectedWindowParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		PaymentMethod:     "va",
		WindowDays:        3,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExpectedWindow(second) error = %v", err)
	}
	if second.Version != 2 {
		t.Errorf("Version = %d, want 2", second.Version)
	}

	first, err = repo.GetExpectedWindow(ctx, tenant, first.ID)
	if err != nil {
		t.Fatalf("GetExpectedWindow(first) error = %v", err)
	}
	if first.Status != domain.ConfigStatusInactive {
		t.Errorf("first Status = %q, want inactive", first.Status)
	}

	windows, err := repo.ListExpectedWindows(ctx, repository.ListExpectedWindowsParams{
		Tenant:            tenant,
		ProviderAccountID: &account.ID,
		PaymentMethod:     "va",
	})
	if err != nil {
		t.Fatalf("ListExpectedWindows() error = %v", err)
	}
	if len(windows) != 2 {
		t.Errorf("windows = %d, want 2", len(windows))
	}
}

func TestMatchingRuleVersioning(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Rule Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)

	first, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:         tenant,
		Layer:          domain.RuleLayerPayment,
		Name:           "reference",
		Priority:       1,
		Conditions:     []byte(`[{"field":"merchant_order_ref","operator":"eq","value":"ORD-1"}]`),
		MatchType:      domain.MatchTypeExact,
		ToleranceMinor: 0,
		Audit:          testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule(first) error = %v", err)
	}
	if first.Version != 1 {
		t.Errorf("Version = %d, want 1", first.Version)
	}

	second, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:         tenant,
		Layer:          domain.RuleLayerPayment,
		Name:           "reference",
		Priority:       1,
		Conditions:     []byte(`[{"field":"merchant_order_ref","operator":"eq","value":"ORD-2"}]`),
		MatchType:      domain.MatchTypeExact,
		ToleranceMinor: 0,
		Audit:          testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule(second) error = %v", err)
	}
	if second.Version != 2 {
		t.Errorf("Version = %d, want 2", second.Version)
	}

	first, err = repo.GetMatchingRule(ctx, tenant, first.ID)
	if err != nil {
		t.Fatalf("GetMatchingRule(first) error = %v", err)
	}
	if first.Status != domain.ConfigStatusInactive {
		t.Errorf("first Status = %q, want inactive", first.Status)
	}

	_, err = repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:         tenant,
		Layer:          domain.RuleLayerPayment,
		Name:           "other",
		Priority:       1,
		Conditions:     []byte(`[]`),
		MatchType:      domain.MatchTypeExact,
		ToleranceMinor: 0,
		Audit:          testAuditInfo(),
	})
	if !errors.Is(err, repository.ErrConflict) {
		t.Errorf("duplicate active priority error = %v, want ErrConflict", err)
	}

	rules, err := repo.ListMatchingRules(ctx, repository.ListMatchingRulesParams{Tenant: tenant, Layer: "payment"})
	if err != nil {
		t.Fatalf("ListMatchingRules() error = %v", err)
	}
	if len(rules) != 2 {
		t.Errorf("rules = %d, want 2", len(rules))
	}
	active, err := repo.ListActiveMatchingRules(ctx, repository.ListMatchingRulesParams{Tenant: tenant, Layer: "payment"})
	if err != nil {
		t.Fatalf("ListActiveMatchingRules() error = %v", err)
	}
	if len(active) != 1 || active[0].ID != second.ID {
		t.Errorf("active rules = %+v, want only %s", active, second.ID)
	}
}

func TestConfigurationCrossOrganizationAllResources(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	orgA, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "All A", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(A) error = %v", err)
	}
	orgB, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "All B", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(B) error = %v", err)
	}
	tenantA, _ := repository.NewTenant(orgA.ID)
	tenantB, _ := repository.NewTenant(orgB.ID)
	accountA := newProviderAccount(t, repo, tenantA)

	reserve, err := repo.CreateReservePolicy(ctx, repository.CreateReservePolicyParams{
		Tenant:            tenantA,
		ProviderAccountID: accountA.ID,
		Basis:             domain.ReserveBasisGross,
		Rate:              "0.0500",
		ReleaseDelayDays:  90,
		ReleaseFrequency:  domain.ReleaseFrequencyMonthly,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReservePolicy() error = %v", err)
	}
	window, err := repo.CreateExpectedWindow(ctx, repository.CreateExpectedWindowParams{
		Tenant:            tenantA,
		ProviderAccountID: accountA.ID,
		PaymentMethod:     "va",
		WindowDays:        2,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateExpectedWindow() error = %v", err)
	}
	rule, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:         tenantA,
		Layer:          domain.RuleLayerPayment,
		Name:           "cross-org-rule",
		Priority:       3,
		Conditions:     []byte(`[]`),
		MatchType:      domain.MatchTypeExact,
		ToleranceMinor: 0,
		Audit:          testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule() error = %v", err)
	}

	if _, err := repo.GetReservePolicy(ctx, tenantB, reserve.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetReservePolicy(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetExpectedWindow(ctx, tenantB, window.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetExpectedWindow(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetMatchingRule(ctx, tenantB, rule.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetMatchingRule(cross-org) error = %v, want ErrNotFound", err)
	}

	reserves, err := repo.ListReservePoliciesByProvider(ctx, tenantB, accountA.ID)
	if err != nil || len(reserves) != 0 {
		t.Errorf("cross-org reserves = %d, %v, want 0", len(reserves), err)
	}
	windows, err := repo.ListExpectedWindows(ctx, repository.ListExpectedWindowsParams{Tenant: tenantB, ProviderAccountID: &accountA.ID})
	if err != nil || len(windows) != 0 {
		t.Errorf("cross-org windows = %d, %v, want 0", len(windows), err)
	}
	rules, err := repo.ListMatchingRules(ctx, repository.ListMatchingRulesParams{Tenant: tenantB})
	if err != nil || len(rules) != 0 {
		t.Errorf("cross-org rules = %d, %v, want 0", len(rules), err)
	}

	inactive := domain.ConfigStatusInactive
	if _, err := repo.UpdateReservePolicyStatus(ctx, repository.UpdateReservePolicyStatusParams{Tenant: tenantB, ID: reserve.ID, Status: inactive, Audit: testAuditInfo()}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("UpdateReservePolicyStatus(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.UpdateExpectedWindowMetadata(ctx, repository.UpdateExpectedWindowMetadataParams{Tenant: tenantB, ID: window.ID, Status: inactive, Audit: testAuditInfo()}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("UpdateExpectedWindowMetadata(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.UpdateMatchingRuleStatus(ctx, repository.UpdateMatchingRuleStatusParams{Tenant: tenantB, ID: rule.ID, Status: inactive, Audit: testAuditInfo()}); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("UpdateMatchingRuleStatus(cross-org) error = %v, want ErrNotFound", err)
	}
}

func TestFeeScheduleSameDayReplacement(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Same Day Fee", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	first, err := repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Percentage:        "0.0250",
		VATRate:           "0.0000",
		WithholdingRate:   "0.0000",
		WithholdingBasis:  domain.WithholdingBasisGross,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateFeeSchedule(first) error = %v", err)
	}

	second, err := repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
		Tenant:            tenant,
		ProviderAccountID: account.ID,
		Percentage:        "0.0300",
		VATRate:           "0.0000",
		WithholdingRate:   "0.0000",
		WithholdingBasis:  domain.WithholdingBasisGross,
		EffectiveFrom:     dateOnly(0),
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateFeeSchedule(second same day) error = %v", err)
	}
	if second.Version != 2 {
		t.Errorf("Version = %d, want 2", second.Version)
	}

	first, err = repo.GetFeeSchedule(ctx, tenant, first.ID)
	if err != nil {
		t.Fatalf("GetFeeSchedule(first) error = %v", err)
	}
	if first.Status != domain.ConfigStatusInactive {
		t.Errorf("first Status = %q, want inactive", first.Status)
	}
	if first.EffectiveTo == nil || !first.EffectiveTo.Equal(dateOnly(0)) {
		t.Errorf("first EffectiveTo = %v, want %v", first.EffectiveTo, dateOnly(0))
	}
}
