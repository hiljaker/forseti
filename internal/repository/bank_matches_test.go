package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
)

type bankFixture struct {
	tenant      repository.Tenant
	account     domain.ProviderAccount
	bankAccount domain.BankAccount
	credit      domain.BankEntry
	payouts     []domain.FinancialEntry
	rule        domain.MatchingRule
}

func newBankFixture(t *testing.T, repo *repository.Repository) bankFixture {
	t.Helper()
	ctx := context.Background()
	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Bank Match Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	bankAccount, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank Demo",
		AccountNumberMasked: "****" + uuid.NewString()[:4],
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}
	creditID := uuid.New()
	now := time.Now().UTC()
	_, err = testPool.Exec(ctx, `INSERT INTO bank_entries (
		id, organization_id, bank_account_id, entry_type, direction, amount_minor,
		currency, effective_date, reference, provenance, status
	) VALUES ($1, $2, $3, 'bank_credit', 'in', $4, 'IDR', $5, $6, '{}'::jsonb, 'active')`,
		creditID, tenant.OrganizationID(), bankAccount.ID, 1_000_000, now, "PAYOUT-1")
	if err != nil {
		t.Fatalf("insert bank entry: %v", err)
	}
	payouts := make([]domain.FinancialEntry, 0, 2)
	for _, amount := range []int64{400_000, 600_000} {
		payout, err := repo.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
			Tenant:            tenant,
			ProviderAccountID: account.ID,
			EntryType:         domain.FinancialEntryPayoutDebit,
			Direction:         domain.FinancialDirectionOut,
			AmountMinor:       amount,
			Currency:          "IDR",
			OccurredAt:        now,
			EffectiveDate:     now,
			Source:            domain.FinancialEntrySourceManual,
			Provenance:        []byte(`{"payout_ref":"PAYOUT-1"}`),
			Status:            domain.FinancialEntryStatusActive,
			SourceKey:         "test:bank-payout:" + uuid.NewString(),
		})
		if err != nil {
			t.Fatalf("CreateFinancialEntry(payout) error = %v", err)
		}
		payouts = append(payouts, payout)
	}
	rule, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:     tenant,
		Layer:      domain.RuleLayerBank,
		Name:       "bank-reference-" + uuid.NewString(),
		Priority:   1,
		Conditions: []byte(`[{"field":"reference_match","operator":"eq","value":true}]`),
		MatchType:  domain.MatchTypeExact,
		Audit:      testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule(bank) error = %v", err)
	}
	return bankFixture{
		tenant:      tenant,
		account:     account,
		bankAccount: bankAccount,
		credit:      domain.BankEntry{ID: creditID, AmountMinor: 1_000_000, Currency: "IDR", Reference: "PAYOUT-1", EffectiveDate: now, EntryType: domain.BankEntryTypeCredit, Direction: domain.BankDirectionIn, Status: "active"},
		payouts:     payouts,
		rule:        rule,
	}
}

func TestBankRunManyPayoutsOneCredit(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBankFixture(t, repo)
	ctx := context.Background()
	service := matching.NewRunService(repo)
	now := time.Now().UTC()
	run, err := service.CreateRun(ctx, fixture.tenant, matching.AuditInfo{ActorType: domain.AuditActorSystem}, matching.CreateRunInput{
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     &fixture.bankAccount.ID,
		Layer:             domain.RuleLayerBank,
		From:              now.AddDate(0, 0, -1),
		To:                now.AddDate(0, 0, 1),
	})
	if err != nil {
		t.Fatalf("CreateRun(bank) error = %v", err)
	}
	if err := service.ProcessRun(ctx, fixture.tenant, run.ID); err != nil {
		t.Fatalf("ProcessRun(bank) error = %v", err)
	}
	matches, err := repo.ListBankMatchesByRun(ctx, fixture.tenant, run.ID)
	if err != nil {
		t.Fatalf("ListBankMatchesByRun() error = %v", err)
	}
	if len(matches) != 2 {
		t.Fatalf("bank matches = %d, want 2", len(matches))
	}
	for _, match := range matches {
		if match.RunID == nil || *match.RunID != run.ID || match.MatchGroupID == nil || match.RuleID == nil {
			t.Errorf("match traceability = %+v", match)
		}
	}
	summary, err := repo.GetRunSummary(ctx, fixture.tenant, run.ID)
	if err != nil {
		t.Fatalf("GetRunSummary() error = %v", err)
	}
	if summary.BankMatchCount != 2 || summary.MatchedGroupCount != 1 {
		t.Errorf("summary = %+v", summary)
	}
}

func TestBankRunCrossTenantBankAccountRejected(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBankFixture(t, repo)
	other, err := repo.CreateOrganization(context.Background(), repository.CreateOrganizationParams{Name: "Other Bank", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(other.ID)
	now := time.Now().UTC()
	_, err = matching.NewRunService(repo).CreateRun(context.Background(), otherTenant, matching.AuditInfo{ActorType: domain.AuditActorUser}, matching.CreateRunInput{
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     &fixture.bankAccount.ID,
		Layer:             domain.RuleLayerBank,
		From:              now.AddDate(0, 0, -1),
		To:                now.AddDate(0, 0, 1),
	})
	if !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("CreateRun(cross-tenant bank) error = %v, want ErrNotFound", err)
	}
}

func TestBankMatchConcurrentOverAllocation(t *testing.T) {
	repo := newTestRepository(t)
	fixture := newBankFixture(t, repo)
	now := time.Now().UTC()
	run, err := repo.CreateReconciliationRun(context.Background(), repository.CreateReconciliationRunParams{
		Tenant:            fixture.tenant,
		ProviderAccountID: fixture.account.ID,
		BankAccountID:     &fixture.bankAccount.ID,
		Layer:             domain.RuleLayerBank,
		RangeFrom:         now.AddDate(0, 0, -1),
		RangeTo:           now.AddDate(0, 0, 1),
		RuleSetHash:       "bank-hash",
		Rules:             []domain.MatchingRule{fixture.rule},
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateReconciliationRun() error = %v", err)
	}
	params := repository.CreateBankMatchGroupParams{
		Tenant:            fixture.tenant,
		RunID:             run.ID,
		ProviderAccountID: fixture.account.ID,
		BankEntryID:       fixture.credit.ID,
		RuleID:            fixture.rule.ID,
		RuleVersion:       fixture.rule.Version,
		Matches: []repository.BankMatchAllocationInput{{
			FinancialEntryID: fixture.payouts[0].ID,
			AmountMinor:      400_000,
		}},
		Audit: repository.AuditInfo{ActorType: domain.AuditActorSystem},
	}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for index := range errs {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			_, errs[index] = repo.CreateBankMatchGroup(context.Background(), params)
		}(index)
	}
	wg.Wait()
	success := 0
	for _, err := range errs {
		if err == nil {
			success++
			continue
		}
		if !errors.Is(err, repository.ErrOverAllocation) {
			t.Errorf("unexpected error = %v", err)
		}
	}
	if success != 1 {
		t.Errorf("success = %d, want 1", success)
	}
}
