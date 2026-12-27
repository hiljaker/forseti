package repository_test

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

func TestBankStatementProvenance(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Bank Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	bank, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank Demo",
		AccountNumberMasked: "****9999",
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}

	rawSourceID := uuid.New()
	batch, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:        tenant,
		RawSourceID:   rawSourceID,
		SourceType:    domain.ImportSourceTypeBankStatement,
		BankAccountID: &bank.ID,
		Filename:      "statement.csv",
		Checksum:      "checksum-" + uuid.NewString(),
		StorageURI:    "s3://bucket/statement.csv",
		ContentType:   "text/csv",
		SizeBytes:     100,
		Audit:         testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateImport() error = %v", err)
	}

	period := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	statement, created, err := repo.CreateBankStatementIfAbsent(ctx, repository.CreateBankStatementParams{
		Tenant:        tenant,
		BankAccountID: bank.ID,
		StatementRef:  "statement",
		PeriodStart:   period,
		PeriodEnd:     period,
		Checksum:      batch.Checksum,
		RawSourceID:   rawSourceID,
		ImportBatchID: batch.ID,
		Status:        domain.ImportStatusParsing,
	})
	if err != nil {
		t.Fatalf("CreateBankStatementIfAbsent() error = %v", err)
	}
	if !created {
		t.Fatal("CreateBankStatementIfAbsent() created = false, want true")
	}

	duplicateStatement, created, err := repo.CreateBankStatementIfAbsent(ctx, repository.CreateBankStatementParams{
		Tenant:        tenant,
		BankAccountID: bank.ID,
		StatementRef:  "statement",
		PeriodStart:   period,
		PeriodEnd:     period,
		Checksum:      batch.Checksum,
		RawSourceID:   rawSourceID,
		ImportBatchID: batch.ID,
		Status:        domain.ImportStatusParsing,
	})
	if err != nil {
		t.Fatalf("CreateBankStatementIfAbsent(duplicate) error = %v", err)
	}
	if created || duplicateStatement.ID != statement.ID {
		t.Errorf("duplicate statement = %+v created=%v, want existing %s", duplicateStatement, created, statement.ID)
	}

	bookingDate := period
	balance := int64(1972250)
	entry, created, err := repo.CreateBankStatementEntryIfAbsent(ctx, repository.CreateBankStatementEntryParams{
		Tenant:          tenant,
		BankStatementID: statement.ID,
		RowNumber:       2,
		BookingDate:     &bookingDate,
		EffectiveDate:   period,
		Direction:       domain.BankDirectionIn,
		AmountMinor:     972250,
		Currency:        "IDR",
		Reference:       "PO-1",
		Description:     "PAYOUT ALPHA",
		BalanceMinor:    &balance,
		RowHash:         "row-hash-1",
		RawSourceID:     rawSourceID,
		ImportBatchID:   batch.ID,
		RawRowID:        "row-hash-1",
		Status:          "unmatched",
	})
	if err != nil {
		t.Fatalf("CreateBankStatementEntryIfAbsent() error = %v", err)
	}
	if !created {
		t.Fatal("CreateBankStatementEntryIfAbsent() created = false, want true")
	}

	duplicateEntry, created, err := repo.CreateBankStatementEntryIfAbsent(ctx, repository.CreateBankStatementEntryParams{
		Tenant:          tenant,
		BankStatementID: statement.ID,
		RowNumber:       2,
		BookingDate:     &bookingDate,
		EffectiveDate:   period,
		Direction:       domain.BankDirectionIn,
		AmountMinor:     972250,
		Currency:        "IDR",
		RowHash:         "row-hash-1",
		RawSourceID:     rawSourceID,
		ImportBatchID:   batch.ID,
		RawRowID:        "row-hash-1",
		Status:          "unmatched",
	})
	if err != nil {
		t.Fatalf("CreateBankStatementEntryIfAbsent(duplicate) error = %v", err)
	}
	if created || duplicateEntry.ID != entry.ID {
		t.Errorf("duplicate entry = %+v created=%v, want existing %s", duplicateEntry, created, entry.ID)
	}

	provenance, _ := json.Marshal(map[string]string{
		"raw_source_id":   rawSourceID.String(),
		"import_batch_id": batch.ID.String(),
		"raw_row_id":      "row-hash-1",
	})
	bankEntry, created, err := repo.CreateBankEntryIfAbsent(ctx, repository.CreateBankEntryParams{
		Tenant:           tenant,
		BankAccountID:    bank.ID,
		StatementEntryID: &entry.ID,
		EntryType:        domain.BankEntryTypeCredit,
		Direction:        domain.BankDirectionIn,
		AmountMinor:      972250,
		Currency:         "IDR",
		EffectiveDate:    period,
		Reference:        "PO-1",
		RawSourceID:      &rawSourceID,
		ImportBatchID:    &batch.ID,
		RawRowID:         ptrString("row-hash-1"),
		Provenance:       provenance,
		Status:           "active",
	})
	if err != nil {
		t.Fatalf("CreateBankEntryIfAbsent() error = %v", err)
	}
	if !created || bankEntry.StatementEntryID == nil || *bankEntry.StatementEntryID != entry.ID {
		t.Errorf("bank entry = %+v created=%v", bankEntry, created)
	}

	var importBatchID uuid.UUID
	var rawRowID string
	if err := testPool.QueryRow(ctx, `SELECT import_batch_id, raw_row_id FROM bank_entries WHERE id = $1`, bankEntry.ID).Scan(&importBatchID, &rawRowID); err != nil {
		t.Fatalf("query bank entry provenance: %v", err)
	}
	if importBatchID != batch.ID || rawRowID != "row-hash-1" {
		t.Errorf("bank entry provenance = %s/%s, want %s/%s", importBatchID, rawRowID, batch.ID, "row-hash-1")
	}
}

func ptrString(value string) *string {
	return &value
}

func TestBankProvenanceTenantIsolation(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Bank A", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	otherOrg, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Bank B", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(other) error = %v", err)
	}
	otherTenant, _ := repository.NewTenant(otherOrg.ID)
	bank, err := repo.CreateBankAccount(ctx, repository.CreateBankAccountParams{
		Tenant:              tenant,
		BankName:            "Bank A",
		AccountNumberMasked: "****1111",
		Currency:            "IDR",
	}, testAuditInfo())
	if err != nil {
		t.Fatalf("CreateBankAccount() error = %v", err)
	}
	rawSourceID := uuid.New()
	batch, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:        tenant,
		RawSourceID:   rawSourceID,
		SourceType:    domain.ImportSourceTypeBankStatement,
		BankAccountID: &bank.ID,
		Filename:      "statement.csv",
		Checksum:      "tenant-" + uuid.NewString(),
		StorageURI:    "s3://bucket/statement.csv",
		ContentType:   "text/csv",
		SizeBytes:     10,
		Audit:         testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateImport() error = %v", err)
	}
	period := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	statement, _, err := repo.CreateBankStatementIfAbsent(ctx, repository.CreateBankStatementParams{
		Tenant:        tenant,
		BankAccountID: bank.ID,
		StatementRef:  "statement",
		PeriodStart:   period,
		PeriodEnd:     period,
		Checksum:      batch.Checksum,
		RawSourceID:   rawSourceID,
		ImportBatchID: batch.ID,
		Status:        domain.ImportStatusParsing,
	})
	if err != nil {
		t.Fatalf("CreateBankStatementIfAbsent() error = %v", err)
	}
	if _, err := repo.GetBankStatementByImport(ctx, otherTenant, batch.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetBankStatementByImport(other org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetBankStatementEntryByRow(ctx, otherTenant, statement.ID, 2); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetBankStatementEntryByRow(other org) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.GetBankEntryByStatementEntry(ctx, otherTenant, uuid.New()); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("GetBankEntryByStatementEntry(other org) error = %v, want ErrNotFound", err)
	}
}
