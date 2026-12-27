// Package loadgen membuat dataset sintetis deterministik untuk load test.
// Semua data memakai identifier sintetis tanpa PII dan disimpan lewat COPY
// dalam satu transaksi agar cepat dan atomik.
package loadgen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/password"
	"github.com/hiljaker/forsetti/internal/repository"
)

const (
	DefaultOrgSlug                = "load"
	DefaultOrgName                = "Load Test Demo"
	DefaultProviderAccounts       = 20
	DefaultTransactionsPerAccount = 5000
	DefaultExpectedPerAccount     = 500
	DefaultBankAccounts           = 2
	DefaultBankEntriesPerAccount  = 5000
	loadAnalystEmail              = "analyst@example.test"
	loadNamespaceUUID             = "8f3e9c2a-2f1b-4c3d-9c4e-6f0a7b1d2e3f"
)

var (
	// WindowFrom dan WindowTo adalah rentang tanggal tetap dataset load test.
	WindowFrom = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	WindowTo   = time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
)

type Options struct {
	OrganizationSlug       string
	OrganizationName       string
	Password               string
	ProviderAccounts       int
	TransactionsPerAccount int
	ExpectedPerAccount     int
	BankAccounts           int
	BankEntriesPerAccount  int
}

func DefaultOptions() Options {
	return Options{
		OrganizationSlug:       DefaultOrgSlug,
		OrganizationName:       DefaultOrgName,
		Password:               "forsetti-demo",
		ProviderAccounts:       DefaultProviderAccounts,
		TransactionsPerAccount: DefaultTransactionsPerAccount,
		ExpectedPerAccount:     DefaultExpectedPerAccount,
		BankAccounts:           DefaultBankAccounts,
		BankEntriesPerAccount:  DefaultBankEntriesPerAccount,
	}
}

func (o Options) withDefaults() Options {
	if strings.TrimSpace(o.OrganizationSlug) == "" {
		o.OrganizationSlug = DefaultOrgSlug
	}
	if strings.TrimSpace(o.OrganizationName) == "" {
		o.OrganizationName = DefaultOrgName
	}
	if o.Password == "" {
		o.Password = "forsetti-demo"
	}
	if o.ProviderAccounts == 0 {
		o.ProviderAccounts = DefaultProviderAccounts
	}
	if o.TransactionsPerAccount == 0 {
		o.TransactionsPerAccount = DefaultTransactionsPerAccount
	}
	if o.ExpectedPerAccount == 0 {
		o.ExpectedPerAccount = DefaultExpectedPerAccount
	}
	if o.BankAccounts == 0 {
		o.BankAccounts = DefaultBankAccounts
	}
	if o.BankEntriesPerAccount == 0 {
		o.BankEntriesPerAccount = DefaultBankEntriesPerAccount
	}
	return o
}

// Validate memastikan konfigurasi generator aman terhadap batas input run
// (5000 record per sisi) dan tidak membuat data kosong.
func (o Options) Validate() error {
	o = o.withDefaults()
	fields := make([]string, 0, 2)
	if o.ProviderAccounts < 1 {
		fields = append(fields, "provider_accounts must be >= 1")
	}
	if o.BankAccounts < 1 {
		fields = append(fields, "bank_accounts must be >= 1")
	}
	if o.TransactionsPerAccount < 1 || o.TransactionsPerAccount > 5000 {
		fields = append(fields, "transactions_per_account must be between 1 and 5000")
	}
	if o.ExpectedPerAccount < 1 || o.ExpectedPerAccount > 5000 {
		fields = append(fields, "expected_per_account must be between 1 and 5000")
	}
	if o.ExpectedPerAccount > o.TransactionsPerAccount {
		fields = append(fields, "expected_per_account must not exceed transactions_per_account")
	}
	if o.BankEntriesPerAccount < 1 || o.BankEntriesPerAccount > 5000 {
		fields = append(fields, "bank_entries_per_account must be between 1 and 5000")
	}
	if len(fields) > 0 {
		return errors.New("loadgen: " + strings.Join(fields, "; "))
	}
	return nil
}

type Result struct {
	OrganizationID   uuid.UUID
	ProviderAccounts []uuid.UUID
	BankAccounts     []uuid.UUID
	Counts           Counts
	Elapsed          time.Duration
	Reused           bool
}

type Counts struct {
	ExpectedPayments     int64
	ProviderAttempts     int64
	ProviderTransactions int64
	ProviderEvents       int64
	FinancialEntries     int64
	BankEntries          int64
}

// Generate menyiapkan organisasi load test beserta akun, rule, dan data
// sintetis. Jika data transaksi load sudah ada, generator tidak menulis ulang
// dan hanya mengembalikan count yang ada.
func Generate(ctx context.Context, pool *pgxpool.Pool, options Options) (Result, error) {
	options = options.withDefaults()
	if err := options.Validate(); err != nil {
		return Result{}, err
	}
	start := time.Now()
	repo := repository.New(pool)
	org, err := ensureOrganization(ctx, repo, options)
	if err != nil {
		return Result{}, err
	}
	tenant, err := repository.NewTenant(org.ID)
	if err != nil {
		return Result{}, err
	}
	if err := ensureUser(ctx, repo, tenant, options.Password); err != nil {
		return Result{}, err
	}
	providerAccounts, err := ensureProviderAccounts(ctx, repo, tenant, options.ProviderAccounts)
	if err != nil {
		return Result{}, err
	}
	bankAccounts, err := ensureBankAccounts(ctx, repo, tenant, options.BankAccounts)
	if err != nil {
		return Result{}, err
	}
	if err := ensureRules(ctx, repo, tenant); err != nil {
		return Result{}, err
	}

	existing, err := countData(ctx, pool, org.ID)
	if err != nil {
		return Result{}, err
	}
	result := Result{
		OrganizationID:   org.ID,
		ProviderAccounts: make([]uuid.UUID, 0, len(providerAccounts)),
		BankAccounts:     make([]uuid.UUID, 0, len(bankAccounts)),
		Counts:           existing,
	}
	for _, account := range providerAccounts {
		result.ProviderAccounts = append(result.ProviderAccounts, account.ID)
	}
	for _, account := range bankAccounts {
		result.BankAccounts = append(result.BankAccounts, account.ID)
	}
	if existing.ProviderTransactions > 0 {
		result.Reused = true
		result.Elapsed = time.Since(start)
		return result, nil
	}

	if err := insertDataset(ctx, pool, org.ID, providerAccounts, bankAccounts, options); err != nil {
		return Result{}, err
	}
	counts, err := countData(ctx, pool, org.ID)
	if err != nil {
		return Result{}, err
	}
	result.Counts = counts
	result.Elapsed = time.Since(start)
	return result, nil
}

func ensureOrganization(ctx context.Context, repo *repository.Repository, options Options) (domain.Organization, error) {
	organization, err := repo.GetOrganizationBySlug(ctx, options.OrganizationSlug)
	if err == nil {
		return organization, nil
	}
	if !errors.Is(err, repository.ErrNotFound) {
		return domain.Organization{}, fmt.Errorf("loadgen: get organization: %w", err)
	}
	organization, err = repo.CreateOrganization(ctx, repository.CreateOrganizationParams{
		Name: options.OrganizationName,
		Slug: options.OrganizationSlug,
	})
	if err != nil {
		return domain.Organization{}, fmt.Errorf("loadgen: create organization: %w", err)
	}
	return organization, nil
}

func ensureUser(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, plainPassword string) error {
	user, err := repo.GetUserByEmail(ctx, tenant, loadAnalystEmail)
	if errors.Is(err, repository.ErrNotFound) {
		hash, hashErr := password.Hash(plainPassword)
		if hashErr != nil {
			return fmt.Errorf("loadgen: hash password: %w", hashErr)
		}
		user, err = repo.CreateUser(ctx, repository.CreateUserParams{
			Tenant:       tenant,
			Email:        loadAnalystEmail,
			PasswordHash: hash,
			Name:         "Load Analyst",
		})
		if err != nil {
			return fmt.Errorf("loadgen: create analyst: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("loadgen: get analyst: %w", err)
	}
	if err := repo.AssignRole(ctx, tenant, user.ID, domain.RoleAnalyst); err != nil {
		return fmt.Errorf("loadgen: assign analyst role: %w", err)
	}
	return nil
}

func ensureProviderAccounts(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, count int) ([]domain.ProviderAccount, error) {
	existing, err := repo.ListProviderAccounts(ctx, tenant)
	if err != nil {
		return nil, fmt.Errorf("loadgen: list provider accounts: %w", err)
	}
	byRef := make(map[string]domain.ProviderAccount, len(existing))
	for _, account := range existing {
		byRef[account.ExternalAccountRef] = account
	}
	audit := repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "loadgen"}
	accounts := make([]domain.ProviderAccount, 0, count)
	for index := 0; index < count; index++ {
		providerCode := loadProviderCode(index)
		externalRef := loadExternalRef(index)
		if account, ok := byRef[externalRef]; ok {
			accounts = append(accounts, account)
			continue
		}
		account, err := repo.CreateProviderAccount(ctx, repository.CreateProviderAccountParams{
			Tenant:             tenant,
			ProviderCode:       providerCode,
			Name:               fmt.Sprintf("Load %s %02d", strings.ToUpper(providerCode), index+1),
			ExternalAccountRef: externalRef,
			Config:             json.RawMessage(`{}`),
		}, audit)
		if err != nil {
			return nil, fmt.Errorf("loadgen: create provider account %d: %w", index, err)
		}
		accounts = append(accounts, account)
	}
	return accounts, nil
}

func ensureBankAccounts(ctx context.Context, repo *repository.Repository, tenant repository.Tenant, count int) ([]domain.BankAccount, error) {
	existing, err := repo.ListBankAccounts(ctx, tenant)
	if err != nil {
		return nil, fmt.Errorf("loadgen: list bank accounts: %w", err)
	}
	byMasked := make(map[string]domain.BankAccount, len(existing))
	for _, account := range existing {
		byMasked[account.BankName+"|"+account.AccountNumberMasked] = account
	}
	audit := repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "loadgen"}
	accounts := make([]domain.BankAccount, 0, count)
	for index := 0; index < count; index++ {
		name := fmt.Sprintf("Load Bank %02d", index+1)
		masked := fmt.Sprintf("****%04d", 7000+index+1)
		if account, ok := byMasked[name+"|"+masked]; ok {
			accounts = append(accounts, account)
			continue
		}
		account, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
			Tenant:              tenant,
			BankName:            name,
			AccountNumberMasked: masked,
			Currency:            "IDR",
		}, audit)
		if err != nil {
			return nil, fmt.Errorf("loadgen: create bank account %d: %w", index, err)
		}
		accounts = append(accounts, account)
	}
	return accounts, nil
}

func ensureRules(ctx context.Context, repo *repository.Repository, tenant repository.Tenant) error {
	rules := []repository.CreateMatchingRuleParams{
		{
			Tenant:     tenant,
			Layer:      domain.RuleLayerPayment,
			Name:       "load-payment-exact",
			Priority:   1,
			Conditions: json.RawMessage(`[{"field":"reference_match","operator":"eq","value":true},{"field":"amount_match","operator":"eq","value":true}]`),
			MatchType:  domain.MatchTypeExact,
			Audit:      repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "loadgen"},
		},
		{
			Tenant:     tenant,
			Layer:      domain.RuleLayerBank,
			Name:       "load-bank-reference",
			Priority:   1,
			Conditions: json.RawMessage(`[{"field":"reference_match","operator":"eq","value":true}]`),
			MatchType:  domain.MatchTypeExact,
			Audit:      repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "loadgen"},
		},
	}
	for _, params := range rules {
		active, err := repo.ListActiveMatchingRules(ctx, repository.ListMatchingRulesParams{
			Tenant: tenant,
			Layer:  string(params.Layer),
		})
		if err != nil {
			return fmt.Errorf("loadgen: list active rules: %w", err)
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
			return fmt.Errorf("loadgen: create rule %s: %w", params.Name, err)
		}
	}
	return nil
}

func countData(ctx context.Context, pool *pgxpool.Pool, organizationID uuid.UUID) (Counts, error) {
	var counts Counts
	err := pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM expected_payments WHERE organization_id = $1 AND merchant_order_ref LIKE 'LOAD-%'),
			(SELECT count(*) FROM payment_attempts WHERE organization_id = $1 AND attempt_ref LIKE 'LOAD-%'),
			(SELECT count(*) FROM provider_transactions WHERE organization_id = $1 AND provider_transaction_id LIKE 'LOAD-TX-%'),
			(SELECT count(*) FROM provider_events WHERE organization_id = $1 AND provider_event_id LIKE 'LOAD-EVT-%'),
			(SELECT count(*) FROM financial_entries WHERE organization_id = $1 AND source_key LIKE 'load:entry:%'),
			(SELECT count(*) FROM bank_entries WHERE organization_id = $1 AND reference LIKE 'LOAD-BANK-%')`,
		organizationID,
	).Scan(
		&counts.ExpectedPayments,
		&counts.ProviderAttempts,
		&counts.ProviderTransactions,
		&counts.ProviderEvents,
		&counts.FinancialEntries,
		&counts.BankEntries,
	)
	if err != nil {
		return Counts{}, fmt.Errorf("loadgen: count dataset: %w", err)
	}
	return counts, nil
}

func insertDataset(ctx context.Context, pool *pgxpool.Pool, organizationID uuid.UUID, providerAccounts []domain.ProviderAccount, bankAccounts []domain.BankAccount, options Options) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("loadgen: begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := copyExpectedPayments(ctx, tx, organizationID, providerAccounts, options); err != nil {
		return err
	}
	if err := copyPaymentAttempts(ctx, tx, organizationID, options); err != nil {
		return err
	}
	if err := copyProviderTransactions(ctx, tx, organizationID, providerAccounts, options); err != nil {
		return err
	}
	if err := copyProviderEvents(ctx, tx, organizationID, providerAccounts, options); err != nil {
		return err
	}
	if err := copyFinancialEntries(ctx, tx, organizationID, providerAccounts, options); err != nil {
		return err
	}
	if err := copyBankEntries(ctx, tx, organizationID, bankAccounts, options); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("loadgen: commit transaction: %w", err)
	}
	return nil
}

func copyExpectedPayments(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, providerAccounts []domain.ProviderAccount, options Options) error {
	total := len(providerAccounts) * options.ExpectedPerAccount
	source := pgx.CopyFromSlice(total, func(index int) ([]any, error) {
		accountIndex := index / options.ExpectedPerAccount
		rowIndex := index % options.ExpectedPerAccount
		amount := loadExpectedAmount(accountIndex, rowIndex)
		return []any{
			loadUUID("expected", accountIndex, rowIndex),
			organizationID,
			providerAccounts[accountIndex].ID,
			loadExpectedReference(accountIndex, rowIndex),
			amount,
			"IDR",
			"open",
			"unmatched",
			int64(0),
			amount,
			loadDueAt(rowIndex),
			1,
		}, nil
	})
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"expected_payments"}, []string{
		"id", "organization_id", "provider_account_id", "merchant_order_ref",
		"expected_amount_minor", "currency", "status", "reconciliation_status",
		"amount_allocated_minor", "amount_unallocated_minor", "due_at", "version",
	}, source); err != nil {
		return fmt.Errorf("loadgen: copy expected_payments: %w", err)
	}
	return nil
}

func copyPaymentAttempts(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, options Options) error {
	total := options.ProviderAccounts * options.ExpectedPerAccount
	source := pgx.CopyFromSlice(total, func(index int) ([]any, error) {
		accountIndex := index / options.ExpectedPerAccount
		rowIndex := index % options.ExpectedPerAccount
		status := "succeeded"
		var completedAt any
		if !matchesTransaction(accountIndex, rowIndex) {
			status = "failed"
		} else {
			completedAt = loadOccurredAt(rowIndex)
		}
		return []any{
			loadUUID("attempt", accountIndex, rowIndex),
			organizationID,
			loadUUID("expected", accountIndex, rowIndex),
			loadExpectedReference(accountIndex, rowIndex),
			nil,
			"va",
			loadExpectedAmount(accountIndex, rowIndex),
			"IDR",
			status,
			nil,
			loadOccurredAt(rowIndex),
			completedAt,
		}, nil
	})
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"payment_attempts"}, []string{
		"id", "organization_id", "expected_payment_id", "attempt_ref", "provider_intent_ref",
		"payment_method", "requested_amount_minor", "currency", "status",
		"retry_of_attempt_id", "created_at", "completed_at",
	}, source); err != nil {
		return fmt.Errorf("loadgen: copy payment_attempts: %w", err)
	}
	return nil
}

func copyProviderTransactions(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, providerAccounts []domain.ProviderAccount, options Options) error {
	total := len(providerAccounts) * options.TransactionsPerAccount
	source := pgx.CopyFromSlice(total, func(index int) ([]any, error) {
		accountIndex := index / options.TransactionsPerAccount
		rowIndex := index % options.TransactionsPerAccount
		var attemptID any
		amount := loadTransactionAmount(accountIndex, rowIndex)
		if rowIndex < options.ExpectedPerAccount && matchesTransaction(accountIndex, rowIndex) {
			attemptID = loadUUID("attempt", accountIndex, rowIndex)
			amount = loadExpectedAmount(accountIndex, rowIndex)
		}
		occurredAt := loadOccurredAt(rowIndex)
		settledAt := occurredAt.Add(time.Hour)
		return []any{
			loadUUID("transaction", accountIndex, rowIndex),
			organizationID,
			providerAccounts[accountIndex].ID,
			attemptID,
			loadTransactionReference(accountIndex, rowIndex),
			"payment",
			amount,
			"IDR",
			"SUCCEEDED",
			"not_required",
			"captured",
			"settled",
			"unmatched",
			occurredAt,
			settledAt,
			1,
		}, nil
	})
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"provider_transactions"}, []string{
		"id", "organization_id", "provider_account_id", "payment_attempt_id",
		"provider_transaction_id", "type", "amount_minor", "currency", "status_raw",
		"authorization_status", "capture_status", "settlement_status",
		"reconciliation_status", "occurred_at", "settled_at", "version",
	}, source); err != nil {
		return fmt.Errorf("loadgen: copy provider_transactions: %w", err)
	}
	return nil
}

func copyProviderEvents(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, providerAccounts []domain.ProviderAccount, options Options) error {
	total := len(providerAccounts) * options.TransactionsPerAccount
	payload := []byte(`{"event_type":"payment.succeeded","status":"SUCCEEDED"}`)
	source := pgx.CopyFromSlice(total, func(index int) ([]any, error) {
		accountIndex := index / options.TransactionsPerAccount
		rowIndex := index % options.TransactionsPerAccount
		eventID := loadEventReference(accountIndex, rowIndex)
		occurredAt := loadOccurredAt(rowIndex)
		return []any{
			loadUUID("event", accountIndex, rowIndex),
			organizationID,
			providerAccounts[accountIndex].ID,
			eventID,
			"payment.succeeded",
			loadUUID("transaction", accountIndex, rowIndex),
			payload,
			true,
			occurredAt,
			occurredAt,
			occurredAt.Add(time.Minute),
			"processed",
			1,
			eventID,
		}, nil
	})
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"provider_events"}, []string{
		"id", "organization_id", "provider_account_id", "provider_event_id",
		"event_type", "provider_transaction_id", "payload", "signature_valid",
		"occurred_at", "received_at", "processed_at", "processing_status",
		"delivery_count", "dedup_key",
	}, source); err != nil {
		return fmt.Errorf("loadgen: copy provider_events: %w", err)
	}
	return nil
}

func copyFinancialEntries(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, providerAccounts []domain.ProviderAccount, options Options) error {
	total := len(providerAccounts) * options.TransactionsPerAccount
	provenance := []byte(`{}`)
	source := pgx.CopyFromSlice(total, func(index int) ([]any, error) {
		accountIndex := index / options.TransactionsPerAccount
		rowIndex := index % options.TransactionsPerAccount
		occurredAt := loadOccurredAt(rowIndex)
		return []any{
			loadUUID("entry", accountIndex, rowIndex),
			organizationID,
			providerAccounts[accountIndex].ID,
			loadUUID("transaction", accountIndex, rowIndex),
			nil,
			"payment_credit",
			"in",
			loadTransactionAmount(accountIndex, rowIndex),
			"IDR",
			occurredAt,
			occurredAt,
			"provider",
			provenance,
			"active",
			fmt.Sprintf("load:entry:%02d:%05d", accountIndex+1, rowIndex),
		}, nil
	})
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"financial_entries"}, []string{
		"id", "organization_id", "provider_account_id", "provider_transaction_id",
		"modification_id", "entry_type", "direction", "amount_minor", "currency",
		"occurred_at", "effective_date", "source", "provenance", "status", "source_key",
	}, source); err != nil {
		return fmt.Errorf("loadgen: copy financial_entries: %w", err)
	}
	return nil
}

func copyBankEntries(ctx context.Context, tx pgx.Tx, organizationID uuid.UUID, bankAccounts []domain.BankAccount, options Options) error {
	total := len(bankAccounts) * options.BankEntriesPerAccount
	provenance := []byte(`{}`)
	source := pgx.CopyFromSlice(total, func(index int) ([]any, error) {
		accountIndex := index / options.BankEntriesPerAccount
		rowIndex := index % options.BankEntriesPerAccount
		effectiveDate := time.Date(2026, 1, 2+(rowIndex%27), 0, 0, 0, 0, time.UTC)
		return []any{
			loadUUID("bank", accountIndex, rowIndex),
			organizationID,
			bankAccounts[accountIndex].ID,
			nil,
			"bank_credit",
			"in",
			int64(100_000 + (rowIndex%50)*1000),
			"IDR",
			effectiveDate,
			fmt.Sprintf("LOAD-BANK-%02d-%05d", accountIndex+1, rowIndex),
			nil,
			nil,
			nil,
			provenance,
			"active",
		}, nil
	})
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"bank_entries"}, []string{
		"id", "organization_id", "bank_account_id", "statement_entry_id",
		"entry_type", "direction", "amount_minor", "currency", "effective_date",
		"reference", "raw_source_id", "import_batch_id", "raw_row_id", "provenance", "status",
	}, source); err != nil {
		return fmt.Errorf("loadgen: copy bank_entries: %w", err)
	}
	return nil
}

func loadNamespace() uuid.UUID {
	return uuid.MustParse(loadNamespaceUUID)
}

func loadUUID(kind string, accountIndex, rowIndex int) uuid.UUID {
	return uuid.NewSHA1(loadNamespace(), []byte(fmt.Sprintf("%s:%d:%d", kind, accountIndex, rowIndex)))
}

func loadProviderCode(accountIndex int) string {
	if accountIndex%2 == 0 {
		return "alpha"
	}
	return "beta"
}

func loadExternalRef(accountIndex int) string {
	return fmt.Sprintf("LOAD-%s-%02d", strings.ToUpper(loadProviderCode(accountIndex)), accountIndex+1)
}

func loadExpectedReference(accountIndex, rowIndex int) string {
	return fmt.Sprintf("LOAD-%02d-ORD-%04d", accountIndex+1, rowIndex)
}

func loadTransactionReference(accountIndex, rowIndex int) string {
	return fmt.Sprintf("LOAD-TX-%02d-%05d", accountIndex+1, rowIndex)
}

func loadEventReference(accountIndex, rowIndex int) string {
	return fmt.Sprintf("LOAD-EVT-%02d-%05d", accountIndex+1, rowIndex)
}

func matchesTransaction(accountIndex, rowIndex int) bool {
	// Sebagian expected payment punya transaksi dan reference yang cocok;
	// sisanya sengaja tanpa pasangan agar run membuat exception. Rasio 25%
	// match / 75% exception menjaga beban tulis tetap realistis untuk load test.
	_ = accountIndex
	return rowIndex%4 == 0
}

func loadExpectedAmount(accountIndex, rowIndex int) int64 {
	_ = accountIndex
	return int64(100_000 + (rowIndex%50)*10_000)
}

func loadTransactionAmount(accountIndex, rowIndex int) int64 {
	return loadExpectedAmount(accountIndex, rowIndex)
}

func loadDueAt(rowIndex int) time.Time {
	return time.Date(2026, 1, 2+(rowIndex%27), 12, 0, 0, 0, time.UTC)
}

func loadOccurredAt(rowIndex int) time.Time {
	return time.Date(2026, 1, 2+(rowIndex%27), rowIndex%23, rowIndex%59, 0, 0, time.UTC)
}
