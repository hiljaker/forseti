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

// TestCrossOrgParentChildReferencesRejected memastikan anak (expected payment,
// attempt, transaksi, import, financial entry, bank statement) tidak bisa
// mereferensikan parent milik organisasi lain, dan read lintas organisasi
// mengembalikan data kosong/not found.
func TestCrossOrgParentChildReferencesRejected(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	orgA, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Security A", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(A) error = %v", err)
	}
	orgB, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Security B", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(B) error = %v", err)
	}
	tenantA, _ := repository.NewTenant(orgA.ID)
	tenantB, _ := repository.NewTenant(orgB.ID)
	accountA := newProviderAccount(t, repo, tenantA)
	bankAccountA, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenantA,
		BankName:            "Bank A",
		AccountNumberMasked: "****1111",
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount(A) error = %v", err)
	}

	expectedA, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenantA,
		ProviderAccountID:   accountA.ID,
		MerchantOrderRef:    "ORD-SEC-A",
		ExpectedAmountMinor: 100_000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment(A) error = %v", err)
	}
	attemptA, err := repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenantA,
		ExpectedPaymentID:    expectedA.ID,
		AttemptRef:           "attempt-a",
		PaymentMethod:        "va",
		RequestedAmountMinor: 100_000,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("CreatePaymentAttempt(A) error = %v", err)
	}
	transactionA, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenantA,
		ProviderAccountID:     accountA.ID,
		PaymentAttemptID:      &attemptA.ID,
		ProviderTransactionID: "tx-sec-a-" + uuid.NewString(),
		AmountMinor:           100_000,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction(A) error = %v", err)
	}
	importA, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:            tenantA,
		RawSourceID:       uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: &accountA.ID,
		Filename:          "report-a.csv",
		Checksum:          "checksum-a-" + uuid.NewString(),
		StorageURI:        "s3://bucket/report-a.csv",
		ContentType:       "text/csv",
		SizeBytes:         10,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateImport(A) error = %v", err)
	}

	if _, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenantB,
		ProviderAccountID:   accountA.ID,
		ExpectedAmountMinor: 100_000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(time.Hour),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreateExpectedPayment(foreign provider account) error = %v, want ErrInvalidReference", err)
	}

	if _, err := repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenantB,
		ExpectedPaymentID:    expectedA.ID,
		AttemptRef:           "attempt-cross",
		PaymentMethod:        "va",
		RequestedAmountMinor: 100_000,
		Currency:             "IDR",
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreatePaymentAttempt(foreign expected payment) error = %v, want ErrInvalidReference", err)
	}

	if _, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenantB,
		ProviderAccountID:     accountA.ID,
		ProviderTransactionID: "tx-cross-" + uuid.NewString(),
		AmountMinor:           100_000,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreateProviderTransaction(foreign provider account) error = %v, want ErrInvalidReference", err)
	}

	if _, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:            tenantB,
		RawSourceID:       uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: &accountA.ID,
		Filename:          "cross.csv",
		Checksum:          "cross-" + uuid.NewString(),
		StorageURI:        "s3://bucket/cross.csv",
		ContentType:       "text/csv",
		SizeBytes:         10,
		Audit:             testAuditInfo(),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreateImport(foreign provider account) error = %v, want ErrInvalidReference", err)
	}

	now := time.Now().UTC()
	if _, err := repo.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
		Tenant:            tenantB,
		ProviderAccountID: accountA.ID,
		EntryType:         domain.FinancialEntryPayoutDebit,
		Direction:         domain.FinancialDirectionOut,
		AmountMinor:       10_000,
		Currency:          "IDR",
		OccurredAt:        now,
		EffectiveDate:     now,
		Source:            domain.FinancialEntrySourceManual,
		Provenance:        []byte(`{}`),
		Status:            domain.FinancialEntryStatusActive,
		SourceKey:         "cross-entry-" + uuid.NewString(),
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreateFinancialEntry(foreign provider account) error = %v, want ErrInvalidReference", err)
	}

	if _, _, err := repo.CreateBankStatementIfAbsent(ctx, repository.CreateBankStatementParams{
		Tenant:        tenantB,
		BankAccountID: bankAccountA.ID,
		StatementRef:  "statement-cross",
		PeriodStart:   now,
		PeriodEnd:     now,
		Checksum:      "statement-cross-" + uuid.NewString(),
		RawSourceID:   importA.RawSourceID,
		ImportBatchID: importA.ID,
		Status:        domain.ImportStatusParsing,
	}); !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("CreateBankStatementIfAbsent(foreign bank account) error = %v, want ErrInvalidReference", err)
	}

	if _, err := repo.GetExpectedPayment(ctx, tenantB, expectedA.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetExpectedPayment(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetProviderTransaction(ctx, tenantB, transactionA.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetProviderTransaction(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetImport(ctx, tenantB, importA.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetImport(cross-org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetRawSource(ctx, tenantB, importA.RawSourceID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetRawSource(cross-org) error = %v, want ErrNotFound", err)
	}
	attempts, err := repo.ListPaymentAttemptsByExpectedPayment(ctx, tenantB, expectedA.ID)
	if err != nil || len(attempts) != 0 {
		t.Errorf("ListPaymentAttemptsByExpectedPayment(cross-org) = %v, %v, want empty", attempts, err)
	}
	imports, err := repo.ListImports(ctx, tenantB, "", "")
	if err != nil || len(imports) != 0 {
		t.Errorf("ListImports(cross-org) = %v, %v, want empty", imports, err)
	}
}
