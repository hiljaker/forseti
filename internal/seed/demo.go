package seed

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/matching"
	"github.com/hiljaker/forsetti/internal/repository"
	"github.com/hiljaker/forsetti/internal/settlement"
)

const demoOrganizationSlug = "nus"

var (
	demoPeriodStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	demoPeriodEnd   = time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	demoRunFrom     = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	demoRunTo       = time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
)

type DemoResult struct {
	ProviderAccounts     int
	BankAccounts         int
	ExpectedPayments     int
	ProviderTransactions int
	BankEntries          int
	RunsCompleted        int
	Exceptions           int
}

type demoExpectedSpec struct {
	AccountKey string
	Reference  string
	Amount     int64
	Matched    bool
}

// demoExpectedSpecs membuat 20 expected payment sintetis dengan 18 match
// (90%) dan 2 missing provider record sebagai exception demo.
func demoExpectedSpecs() []demoExpectedSpec {
	specs := make([]demoExpectedSpec, 0, 20)
	for index := 1; index <= 12; index++ {
		specs = append(specs, demoExpectedSpec{
			AccountKey: "alpha",
			Reference:  fmt.Sprintf("DEMO-ALPHA-ORD-%03d", index),
			Amount:     500_000 + int64(index-1)*50_000,
			Matched:    index <= 11,
		})
	}
	for index := 1; index <= 8; index++ {
		specs = append(specs, demoExpectedSpec{
			AccountKey: "beta",
			Reference:  fmt.Sprintf("DEMO-BETA-ORD-%03d", index),
			Amount:     400_000 + int64(index-1)*75_000,
			Matched:    index <= 7,
		})
	}
	return specs
}

// RunDemo mengisi organisasi nus dengan dataset domain sintetis yang konsisten
// dan idempotent: akun, konfigurasi, expected payment, transaksi, run, dan
// bank entry. Tidak ada PII nyata.
func RunDemo(ctx context.Context, repo *repository.Repository) (DemoResult, error) {
	organization, err := repo.GetOrganizationBySlug(ctx, demoOrganizationSlug)
	if err != nil {
		return DemoResult{}, fmt.Errorf("seed demo: organization %q: %w", demoOrganizationSlug, err)
	}
	return RunDemoForOrganization(ctx, repo, organization, "seed-demo")
}

// RunDemoForOrganization mengisi organization tertentu dengan dataset demo
// sintetis yang sama. Dipakai seed lokal dan registrasi workspace baru yang
// memilih opsi data contoh.
func RunDemoForOrganization(ctx context.Context, repo *repository.Repository, organization domain.Organization, requestID string) (DemoResult, error) {
	tenant, err := repository.NewTenant(organization.ID)
	if err != nil {
		return DemoResult{}, fmt.Errorf("seed demo: tenant: %w", err)
	}
	audit := repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: requestID}

	providerAccounts, err := ensureDemoProviderAccounts(ctx, repo, tenant, audit)
	if err != nil {
		return DemoResult{}, err
	}
	bankAccount, err := ensureDemoBankAccount(ctx, repo, tenant, audit)
	if err != nil {
		return DemoResult{}, err
	}
	if err := ensureDemoConfiguration(ctx, repo, tenant, providerAccounts, audit); err != nil {
		return DemoResult{}, err
	}
	period, err := ensureDemoPeriod(ctx, repo, tenant, audit)
	if err != nil {
		return DemoResult{}, err
	}
	expectedByRef, err := ensureDemoExpectedPayments(ctx, repo, tenant, providerAccounts)
	if err != nil {
		return DemoResult{}, err
	}
	if err := ensureDemoProviderTransactions(ctx, repo, tenant, providerAccounts, expectedByRef); err != nil {
		return DemoResult{}, err
	}
	if err := applyDemoSettlementFees(ctx, repo, tenant, providerAccounts["alpha"]); err != nil {
		return DemoResult{}, err
	}
	runsCompleted, err := ensureDemoRuns(ctx, repo, tenant, providerAccounts, period, requestID)
	if err != nil {
		return DemoResult{}, err
	}
	if err := ensureDemoBankEntries(ctx, repo, tenant, bankAccount); err != nil {
		return DemoResult{}, err
	}

	exceptions, err := demoExceptionCount(ctx, repo, tenant)
	if err != nil {
		return DemoResult{}, err
	}
	return DemoResult{
		ProviderAccounts:     len(providerAccounts),
		BankAccounts:         1,
		ExpectedPayments:     len(expectedByRef),
		ProviderTransactions: 18,
		BankEntries:          3,
		RunsCompleted:        runsCompleted,
		Exceptions:           exceptions,
	}, nil
}

func ensureDemoProviderAccounts(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, audit repository.AuditInfo) (map[string]domain.ProviderAccount, error) {
	existing, err := repo.ListProviderAccounts(ctx, tenant)
	if err != nil {
		return nil, fmt.Errorf("seed demo: list provider accounts: %w", err)
	}
	accounts := make(map[string]domain.ProviderAccount, 2)
	for _, account := range existing {
		switch account.ExternalAccountRef {
		case "DEMO-ALPHA":
			accounts["alpha"] = account
		case "DEMO-BETA":
			accounts["beta"] = account
		}
	}
	specs := []struct {
		key  string
		code string
		name string
		ref  string
	}{
		{key: "alpha", code: "alpha", name: "Alpha Demo", ref: "DEMO-ALPHA"},
		{key: "beta", code: "beta", name: "Beta Demo", ref: "DEMO-BETA"},
	}
	for _, spec := range specs {
		if _, ok := accounts[spec.key]; ok {
			continue
		}
		account, err := repo.CreateProviderAccount(ctx, repository.CreateProviderAccountParams{
			Tenant:             tenant,
			ProviderCode:       spec.code,
			Name:               spec.name,
			ExternalAccountRef: spec.ref,
		}, audit)
		if err != nil {
			return nil, fmt.Errorf("seed demo: create provider account %s: %w", spec.key, err)
		}
		accounts[spec.key] = account
	}
	return accounts, nil
}

func ensureDemoBankAccount(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, audit repository.AuditInfo) (domain.BankAccount, error) {
	existing, err := repo.ListBankAccounts(ctx, tenant)
	if err != nil {
		return domain.BankAccount{}, fmt.Errorf("seed demo: list bank accounts: %w", err)
	}
	for _, account := range existing {
		if account.BankName == "Bank Demo" && account.AccountNumberMasked == "****4321" {
			return account, nil
		}
	}
	account, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank Demo",
		AccountNumberMasked: "****4321",
		Currency:            "IDR",
	}, audit)
	if err != nil {
		return domain.BankAccount{}, fmt.Errorf("seed demo: create bank account: %w", err)
	}
	return account, nil
}

func ensureDemoConfiguration(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, providerAccounts map[string]domain.ProviderAccount, audit repository.AuditInfo) error {
	effectiveFrom := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	feeSchedules := []struct {
		key    string
		timing domain.FeeTiming
	}{
		{key: "alpha", timing: domain.FeeTimingAtSettlement},
		{key: "beta", timing: domain.FeeTimingAtPayout},
	}
	for _, spec := range feeSchedules {
		account := providerAccounts[spec.key]
		existing, err := repo.ListFeeSchedulesByProvider(ctx, tenant, account.ID)
		if err != nil {
			return fmt.Errorf("seed demo: list fee schedules %s: %w", spec.key, err)
		}
		if len(existing) > 0 {
			continue
		}
		if _, err := repo.CreateFeeSchedule(ctx, repository.CreateFeeScheduleParams{
			Tenant:            tenant,
			ProviderAccountID: account.ID,
			Percentage:        domain.Rate("0.0250"),
			VATRate:           domain.Rate("0.1100"),
			WithholdingRate:   domain.Rate("0.0000"),
			WithholdingBasis:  domain.WithholdingBasisGross,
			FeeTiming:         spec.timing,
			EffectiveFrom:     effectiveFrom,
			Audit:             audit,
		}); err != nil {
			return fmt.Errorf("seed demo: create fee schedule %s: %w", spec.key, err)
		}
	}

	beta := providerAccounts["beta"]
	policies, err := repo.ListReservePoliciesByProvider(ctx, tenant, beta.ID)
	if err != nil {
		return fmt.Errorf("seed demo: list reserve policies: %w", err)
	}
	if len(policies) == 0 {
		if _, err := repo.CreateReservePolicy(ctx, repository.CreateReservePolicyParams{
			Tenant:            tenant,
			ProviderAccountID: beta.ID,
			Basis:             domain.ReserveBasisGross,
			Rate:              domain.Rate("0.0500"),
			ReleaseDelayDays:  90,
			ReleaseFrequency:  domain.ReleaseFrequencyMonthly,
			EffectiveFrom:     effectiveFrom,
			Audit:             audit,
		}); err != nil {
			return fmt.Errorf("seed demo: create reserve policy: %w", err)
		}
	}

	rules := []repository.CreateMatchingRuleParams{
		{
			Tenant:     tenant,
			Layer:      domain.RuleLayerPayment,
			Name:       "demo-payment-exact",
			Priority:   10,
			Conditions: []byte(`[{"field":"reference_match","operator":"eq","value":true},{"field":"amount_match","operator":"eq","value":true}]`),
			MatchType:  domain.MatchTypeExact,
			Audit:      audit,
		},
		{
			Tenant:     tenant,
			Layer:      domain.RuleLayerBank,
			Name:       "demo-bank-reference",
			Priority:   10,
			Conditions: []byte(`[{"field":"reference_match","operator":"eq","value":true}]`),
			MatchType:  domain.MatchTypeExact,
			Audit:      audit,
		},
	}
	for _, params := range rules {
		active, err := repo.ListActiveMatchingRules(ctx, repository.ListMatchingRulesParams{
			Tenant: tenant,
			Layer:  string(params.Layer),
		})
		if err != nil {
			return fmt.Errorf("seed demo: list active rules: %w", err)
		}
		found := false
		for _, rule := range active {
			if rule.Name == params.Name {
				found = true
				break
			}
		}
		if found {
			continue
		}
		if _, err := repo.CreateMatchingRule(ctx, params); err != nil {
			return fmt.Errorf("seed demo: create rule %s: %w", params.Name, err)
		}
	}
	return nil
}

func ensureDemoPeriod(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, audit repository.AuditInfo) (domain.Period, error) {
	periods, err := repo.ListPeriods(ctx, repository.ListPeriodsParams{Tenant: tenant, Limit: 200})
	if err != nil {
		return domain.Period{}, fmt.Errorf("seed demo: list periods: %w", err)
	}
	for _, period := range periods {
		if sameDate(period.StartDate, demoPeriodStart) && sameDate(period.EndDate, demoPeriodEnd) {
			return period, nil
		}
	}
	period, err := repo.CreatePeriod(ctx, repository.CreatePeriodParams{
		Tenant:    tenant,
		StartDate: demoPeriodStart,
		EndDate:   demoPeriodEnd,
		Timezone:  domain.PeriodTimezoneGMTPlus7,
	}, audit)
	if err != nil {
		return domain.Period{}, fmt.Errorf("seed demo: create period: %w", err)
	}
	return period, nil
}

func ensureDemoExpectedPayments(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, providerAccounts map[string]domain.ProviderAccount) (map[string]domain.ExpectedPayment, error) {
	existing, err := repo.ListExpectedPayments(ctx, tenant, "")
	if err != nil {
		return nil, fmt.Errorf("seed demo: list expected payments: %w", err)
	}
	byRef := make(map[string]domain.ExpectedPayment, len(existing))
	for _, payment := range existing {
		if payment.MerchantOrderRef != nil {
			byRef[*payment.MerchantOrderRef] = payment
		}
	}
	dueAt := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)
	for _, spec := range demoExpectedSpecs() {
		if _, ok := byRef[spec.Reference]; ok {
			continue
		}
		account := providerAccounts[spec.AccountKey]
		payment, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
			Tenant:              tenant,
			ProviderAccountID:   account.ID,
			MerchantOrderRef:    spec.Reference,
			ExpectedAmountMinor: spec.Amount,
			Currency:            "IDR",
			DueAt:               dueAt,
		})
		if err != nil {
			return nil, fmt.Errorf("seed demo: create expected payment %s: %w", spec.Reference, err)
		}
		byRef[spec.Reference] = payment
	}
	return byRef, nil
}

func ensureDemoProviderTransactions(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, providerAccounts map[string]domain.ProviderAccount, expectedByRef map[string]domain.ExpectedPayment) error {
	existingByAccount := make(map[string]map[string]struct{}, len(providerAccounts))
	for key, account := range providerAccounts {
		transactions, err := repo.ListProviderTransactionsByAccount(ctx, tenant, account.ID)
		if err != nil {
			return fmt.Errorf("seed demo: list provider transactions %s: %w", key, err)
		}
		known := make(map[string]struct{}, len(transactions))
		for _, transaction := range transactions {
			known[transaction.ProviderTransactionID] = struct{}{}
		}
		existingByAccount[key] = known
	}
	occurredAt := time.Date(2026, 1, 12, 10, 0, 0, 0, time.UTC)
	settledAt := occurredAt.Add(24 * time.Hour)
	for _, spec := range demoExpectedSpecs() {
		if !spec.Matched {
			continue
		}
		account := providerAccounts[spec.AccountKey]
		transactionRef := fmt.Sprintf("DEMO-TX-%s-%s", strings.ToUpper(spec.AccountKey), strings.TrimPrefix(spec.Reference, "DEMO-"+strings.ToUpper(spec.AccountKey)+"-ORD-"))
		if _, ok := existingByAccount[spec.AccountKey][transactionRef]; ok {
			continue
		}
		payment := expectedByRef[spec.Reference]
		if _, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
			Tenant:                      tenant,
			ProviderAccountID:           account.ID,
			ProviderTransactionID:       transactionRef,
			ParentProviderTransactionID: spec.Reference,
			AmountMinor:                 payment.ExpectedAmountMinor,
			Currency:                    "IDR",
			StatusRaw:                   "SUCCEEDED",
			CaptureStatus:               domain.CaptureStatusCaptured,
			SettlementStatus:            domain.SettlementStatusSettled,
			OccurredAt:                  occurredAt,
			SettledAt:                   &settledAt,
		}); err != nil {
			return fmt.Errorf("seed demo: create provider transaction %s: %w", transactionRef, err)
		}
		existingByAccount[spec.AccountKey][transactionRef] = struct{}{}
	}
	return nil
}

func applyDemoSettlementFees(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, alpha domain.ProviderAccount) error {
	transactions, err := repo.ListProviderTransactionsByAccount(ctx, tenant, alpha.ID)
	if err != nil {
		return fmt.Errorf("seed demo: list alpha transactions for fee: %w", err)
	}
	service := settlement.NewService(repo)
	for _, transaction := range transactions {
		if !strings.HasPrefix(transaction.ProviderTransactionID, "DEMO-TX-ALPHA-") {
			continue
		}
		if err := service.ApplyFeeAtSettlement(ctx, tenant, alpha.ID, transaction.ID, transaction.AmountMinor, transaction.Currency, transaction.OccurredAt); err != nil {
			return fmt.Errorf("seed demo: apply fee %s: %w", transaction.ProviderTransactionID, err)
		}
	}
	return nil
}

func ensureDemoRuns(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, providerAccounts map[string]domain.ProviderAccount, period domain.Period, requestID string) (int, error) {
	runService := matching.NewRunService(repo)
	completed := 0
	for _, account := range []domain.ProviderAccount{providerAccounts["alpha"], providerAccounts["beta"]} {
		existing, err := repo.ListReconciliationRuns(ctx, repository.ListReconciliationRunsParams{
			Tenant:            tenant,
			ProviderAccountID: &account.ID,
			Limit:             200,
		})
		if err != nil {
			return 0, fmt.Errorf("seed demo: list runs: %w", err)
		}
		hasCompleted := false
		for _, run := range existing {
			if run.Layer == domain.RuleLayerPayment && run.Status == domain.ReconciliationRunStatusCompleted {
				hasCompleted = true
				break
			}
		}
		if !hasCompleted {
			run, err := runService.CreateRun(ctx, tenant, matching.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: requestID}, matching.CreateRunInput{
				ProviderAccountID: account.ID,
				PeriodID:          &period.ID,
				Layer:             domain.RuleLayerPayment,
				From:              demoRunFrom,
				To:                demoRunTo,
			})
			if err != nil {
				return 0, fmt.Errorf("seed demo: create run: %w", err)
			}
			if err := runService.ProcessRun(ctx, tenant, run.ID); err != nil {
				return 0, fmt.Errorf("seed demo: process run: %w", err)
			}
			existing, err = repo.ListReconciliationRuns(ctx, repository.ListReconciliationRunsParams{
				Tenant:            tenant,
				ProviderAccountID: &account.ID,
				Limit:             200,
			})
			if err != nil {
				return 0, fmt.Errorf("seed demo: list runs after process: %w", err)
			}
		}
		for _, run := range existing {
			if run.Layer == domain.RuleLayerPayment && run.Status == domain.ReconciliationRunStatusCompleted {
				completed++
				break
			}
		}
	}
	return completed, nil
}

func ensureDemoBankEntries(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, bankAccount domain.BankAccount) error {
	entries, err := repo.ListBankEntries(ctx, repository.ListBankEntriesParams{
		Tenant:        tenant,
		BankAccountID: &bankAccount.ID,
		Limit:         200,
	})
	if err != nil {
		return fmt.Errorf("seed demo: list bank entries: %w", err)
	}
	known := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		known[entry.Reference] = struct{}{}
	}
	specs := []struct {
		reference string
		entryType domain.BankEntryType
		direction domain.BankDirection
		amount    int64
		date      time.Time
	}{
		{reference: "DEMO-BANK-CREDIT-001", entryType: domain.BankEntryTypeCredit, direction: domain.BankDirectionIn, amount: 1_972_250, date: time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)},
		{reference: "DEMO-BANK-CREDIT-002", entryType: domain.BankEntryTypeCredit, direction: domain.BankDirectionIn, amount: 922_250, date: time.Date(2026, 1, 21, 0, 0, 0, 0, time.UTC)},
		{reference: "DEMO-BANK-FEE-001", entryType: domain.BankEntryTypeFeeDebit, direction: domain.BankDirectionOut, amount: 5_000, date: time.Date(2026, 1, 20, 0, 0, 0, 0, time.UTC)},
	}
	for _, spec := range specs {
		if _, ok := known[spec.reference]; ok {
			continue
		}
		if _, created, err := repo.CreateBankEntryIfAbsent(ctx, repository.CreateBankEntryParams{
			Tenant:        tenant,
			BankAccountID: bankAccount.ID,
			EntryType:     spec.entryType,
			Direction:     spec.direction,
			AmountMinor:   spec.amount,
			Currency:      "IDR",
			EffectiveDate: spec.date,
			Reference:     spec.reference,
		}); err != nil {
			if errors.Is(err, repository.ErrConflict) {
				continue
			}
			return fmt.Errorf("seed demo: create bank entry %s: %w", spec.reference, err)
		} else if !created {
			continue
		}
		known[spec.reference] = struct{}{}
	}
	return nil
}

func demoExceptionCount(ctx context.Context, repo *repository.Repository, tenant repository.Tenant) (int, error) {
	items, err := repo.ListExceptions(ctx, repository.ListExceptionsParams{Tenant: tenant, Limit: 200})
	if err != nil {
		return 0, fmt.Errorf("seed demo: list exceptions: %w", err)
	}
	count := 0
	for _, item := range items {
		if item.Status == domain.ExceptionStatusOpen || item.Status == domain.ExceptionStatusAssigned || item.Status == domain.ExceptionStatusInReview {
			count++
		}
	}
	return count, nil
}

func sameDate(left, right time.Time) bool {
	left = left.UTC()
	right = right.UTC()
	return left.Year() == right.Year() && left.Month() == right.Month() && left.Day() == right.Day()
}
