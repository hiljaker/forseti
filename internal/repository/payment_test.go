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

func TestPaymentIdentityLifecycle(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Payment Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenant,
		ProviderAccountID:   account.ID,
		MerchantOrderRef:    "ORD-1001",
		MerchantExpectedRef: "EXP-1001",
		ExpectedAmountMinor: 1000000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}
	if expected.AmountUnallocatedMinor != 1000000 {
		t.Errorf("AmountUnallocatedMinor = %d, want 1000000", expected.AmountUnallocatedMinor)
	}

	firstAttempt, err := repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenant,
		ExpectedPaymentID:    expected.ID,
		AttemptRef:           "attempt-1",
		ProviderIntentRef:    "pi_1",
		PaymentMethod:        "va",
		RequestedAmountMinor: 1000000,
		Currency:             "IDR",
		Status:               domain.PaymentAttemptStatusFailed,
	})
	if err != nil {
		t.Fatalf("CreatePaymentAttempt(first) error = %v", err)
	}

	secondAttempt, err := repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenant,
		ExpectedPaymentID:    expected.ID,
		AttemptRef:           "attempt-2",
		ProviderIntentRef:    "pi_2",
		PaymentMethod:        "qris",
		RequestedAmountMinor: 1000000,
		Currency:             "IDR",
		Status:               domain.PaymentAttemptStatusSucceeded,
		RetryOfAttemptID:     &firstAttempt.ID,
	})
	if err != nil {
		t.Fatalf("CreatePaymentAttempt(second) error = %v", err)
	}
	if secondAttempt.RetryOfAttemptID == nil || *secondAttempt.RetryOfAttemptID != firstAttempt.ID {
		t.Errorf("RetryOfAttemptID = %v, want %s", secondAttempt.RetryOfAttemptID, firstAttempt.ID)
	}

	attempts, err := repo.ListPaymentAttemptsByExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("ListPaymentAttemptsByExpectedPayment() error = %v", err)
	}
	if len(attempts) != 2 {
		t.Fatalf("attempts = %d, want 2", len(attempts))
	}

	if _, err := repo.GetProviderTransactionByAttempt(ctx, tenant, firstAttempt.ID); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("failed attempt transaction error = %v, want ErrNotFound", err)
	}

	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		PaymentAttemptID:      &secondAttempt.ID,
		ProviderTransactionID: "py_1",
		AmountMinor:           1000000,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		AuthorizationStatus:   domain.AuthorizationStatusAuthorized,
		CaptureStatus:         domain.CaptureStatusCaptured,
		SettlementStatus:      domain.SettlementStatusSettled,
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}

	byAttempt, err := repo.GetProviderTransactionByAttempt(ctx, tenant, secondAttempt.ID)
	if err != nil {
		t.Fatalf("GetProviderTransactionByAttempt() error = %v", err)
	}
	if byAttempt.ID != transaction.ID {
		t.Errorf("transaction id = %s, want %s", byAttempt.ID, transaction.ID)
	}

	_, err = repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		PaymentAttemptID:      &secondAttempt.ID,
		ProviderTransactionID: "py_2",
		AmountMinor:           1000000,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if !errors.Is(err, repository.ErrConflict) {
		t.Errorf("second transaction per attempt error = %v, want ErrConflict", err)
	}

	modification, err := repo.CreateModification(ctx, repository.CreateModificationParams{
		Tenant:                 tenant,
		ProviderAccountID:      account.ID,
		ProviderTransactionID:  transaction.ID,
		ProviderModificationID: "mod_1",
		Type:                   domain.ModificationTypeRefund,
		AmountMinor:            100000,
		Currency:               "IDR",
		Status:                 domain.ModificationStatusSucceeded,
		OccurredAt:             time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateModification() error = %v", err)
	}
	if modification.ProviderTransactionID != transaction.ID {
		t.Errorf("modification transaction = %s, want %s", modification.ProviderTransactionID, transaction.ID)
	}

	event, err := repo.CreateProviderEvent(ctx, repository.CreateProviderEventParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		ProviderEventID:       "evt_1",
		EventType:             "payment.succeeded",
		ProviderTransactionID: &transaction.ID,
		Payload:               []byte(`{"status":"SUCCEEDED"}`),
		SignatureValid:        true,
		OccurredAt:            time.Now().UTC(),
		DedupKey:              "evt_1",
	})
	if err != nil {
		t.Fatalf("CreateProviderEvent() error = %v", err)
	}

	event, err = repo.IncrementProviderEventDelivery(ctx, tenant, event.ID)
	if err != nil {
		t.Fatalf("IncrementProviderEventDelivery() error = %v", err)
	}
	if event.DeliveryCount != 2 {
		t.Errorf("DeliveryCount = %d, want 2", event.DeliveryCount)
	}

	if _, err := testPool.Exec(ctx, `UPDATE provider_events SET payload = '{"status":"FAILED"}' WHERE id = $1`, event.ID); err == nil {
		t.Error("UPDATE provider_events payload succeeded, want error")
	}
	if _, err := testPool.Exec(ctx, `DELETE FROM provider_events WHERE id = $1`, event.ID); err == nil {
		t.Error("DELETE provider_events succeeded, want error")
	}

	rule, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:         tenant,
		Layer:          domain.RuleLayerPayment,
		Name:           "allocation-rule",
		Priority:       2,
		Conditions:     []byte(`[]`),
		MatchType:      domain.MatchTypeExact,
		ToleranceMinor: 0,
		Audit:          testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule() error = %v", err)
	}
	ruleVersion := rule.Version

	allocation, err := repo.CreateAllocation(ctx, repository.CreateAllocationParams{
		Tenant:                tenant,
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           1000000,
		RuleID:                &rule.ID,
		RuleVersion:           &ruleVersion,
		Evidence:              []byte(`{"reference":"ORD-1001"}`),
		ActorType:             domain.ActorTypeSystem,
		Status:                domain.AllocationStatusActive,
	})
	if err != nil {
		t.Fatalf("CreateAllocation() error = %v", err)
	}
	if allocation.RuleVersion == nil || *allocation.RuleVersion != ruleVersion {
		t.Errorf("RuleVersion = %v, want %d", allocation.RuleVersion, ruleVersion)
	}

	allocations, err := repo.ListAllocationsByExpectedPayment(ctx, tenant, expected.ID)
	if err != nil {
		t.Fatalf("ListAllocationsByExpectedPayment() error = %v", err)
	}
	if len(allocations) != 1 {
		t.Errorf("allocations = %d, want 1", len(allocations))
	}

	_, err = repo.CreateAllocation(ctx, repository.CreateAllocationParams{
		Tenant:                tenant,
		ExpectedPaymentID:     expected.ID,
		ProviderTransactionID: transaction.ID,
		AmountMinor:           1000000,
		ActorType:             domain.ActorTypeSystem,
	})
	if !errors.Is(err, repository.ErrConflict) {
		t.Errorf("duplicate allocation error = %v, want ErrConflict", err)
	}
}

func TestPaymentCrossOrganizationReference(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	orgA, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Pay A", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(A) error = %v", err)
	}
	orgB, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Pay B", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(B) error = %v", err)
	}
	tenantA, _ := repository.NewTenant(orgA.ID)
	tenantB, _ := repository.NewTenant(orgB.ID)
	accountA := newProviderAccount(t, repo, tenantA)

	expected, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenantA,
		ProviderAccountID:   accountA.ID,
		ExpectedAmountMinor: 100000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}

	_, err = repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenantB,
		ExpectedPaymentID:    expected.ID,
		AttemptRef:           "cross-org",
		PaymentMethod:        "va",
		RequestedAmountMinor: 100000,
		Currency:             "IDR",
	})
	if !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("cross-org attempt error = %v, want ErrInvalidReference", err)
	}
}

func TestPaymentStatusDictionary(t *testing.T) {
	statuses := map[domain.ReconciliationStatus]struct{}{
		domain.ReconciliationStatusUnmatched:        {},
		domain.ReconciliationStatusPartiallyMatched: {},
		domain.ReconciliationStatusMatched:          {},
		domain.ReconciliationStatusException:        {},
	}
	if len(statuses) != 4 {
		t.Errorf("reconciliation statuses = %d, want 4", len(statuses))
	}

	count := 0
	for _, value := range []domain.CaptureStatus{
		domain.CaptureStatusNotCaptured,
		domain.CaptureStatusPending,
		domain.CaptureStatusPartiallyCaptured,
		domain.CaptureStatusCaptured,
		domain.CaptureStatusFailed,
		domain.CaptureStatusReversed,
	} {
		if value == "" {
			t.Error("capture status is empty")
		}
		count++
	}
	if count != 6 {
		t.Errorf("capture statuses = %d, want 6", count)
	}
}

func TestAllocationRuleCrossOrganization(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	orgA, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Rule A", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(A) error = %v", err)
	}
	orgB, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Rule B", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization(B) error = %v", err)
	}
	tenantA, _ := repository.NewTenant(orgA.ID)
	tenantB, _ := repository.NewTenant(orgB.ID)
	accountB := newProviderAccount(t, repo, tenantB)

	ruleA, err := repo.CreateMatchingRule(ctx, repository.CreateMatchingRuleParams{
		Tenant:         tenantA,
		Layer:          domain.RuleLayerPayment,
		Name:           "org-a-rule",
		Priority:       4,
		Conditions:     []byte(`[]`),
		MatchType:      domain.MatchTypeExact,
		ToleranceMinor: 0,
		Audit:          testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateMatchingRule(A) error = %v", err)
	}

	expectedB, err := repo.CreateExpectedPayment(ctx, repository.CreateExpectedPaymentParams{
		Tenant:              tenantB,
		ProviderAccountID:   accountB.ID,
		ExpectedAmountMinor: 100000,
		Currency:            "IDR",
		DueAt:               time.Now().UTC().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment(B) error = %v", err)
	}
	attemptB, err := repo.CreatePaymentAttempt(ctx, repository.CreatePaymentAttemptParams{
		Tenant:               tenantB,
		ExpectedPaymentID:    expectedB.ID,
		AttemptRef:           "b-attempt",
		PaymentMethod:        "va",
		RequestedAmountMinor: 100000,
		Currency:             "IDR",
	})
	if err != nil {
		t.Fatalf("CreatePaymentAttempt(B) error = %v", err)
	}
	transactionB, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenantB,
		ProviderAccountID:     accountB.ID,
		PaymentAttemptID:      &attemptB.ID,
		ProviderTransactionID: "b-transaction",
		AmountMinor:           100000,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction(B) error = %v", err)
	}

	ruleVersion := ruleA.Version
	_, err = repo.CreateAllocation(ctx, repository.CreateAllocationParams{
		Tenant:                tenantB,
		ExpectedPaymentID:     expectedB.ID,
		ProviderTransactionID: transactionB.ID,
		AmountMinor:           100000,
		RuleID:                &ruleA.ID,
		RuleVersion:           &ruleVersion,
		ActorType:             domain.ActorTypeSystem,
	})
	if !errors.Is(err, repository.ErrInvalidReference) {
		t.Errorf("cross-org rule allocation error = %v, want ErrInvalidReference", err)
	}
}

func TestProviderTransactionRawRowProvenance(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Provenance Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	importBatch, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:            tenant,
		RawSourceID:       uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: &account.ID,
		Filename:          "report.csv",
		Checksum:          "checksum-" + uuid.NewString(),
		StorageURI:        "s3://bucket/key",
		ContentType:       "text/csv",
		SizeBytes:         10,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateImport() error = %v", err)
	}

	rawRowID := "row-hash"
	transaction, err := repo.CreateProviderTransaction(ctx, repository.CreateProviderTransactionParams{
		Tenant:                tenant,
		ProviderAccountID:     account.ID,
		ProviderTransactionID: "provenance-tx",
		AmountMinor:           1000,
		Currency:              "IDR",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
		RawSourceID:           &importBatch.RawSourceID,
		RawRowID:              rawRowID,
	})
	if err != nil {
		t.Fatalf("CreateProviderTransaction() error = %v", err)
	}
	if transaction.RawRowID == nil || *transaction.RawRowID != rawRowID {
		t.Errorf("RawRowID = %v, want %s", transaction.RawRowID, rawRowID)
	}

	byRow, err := repo.GetProviderTransactionByRawRow(ctx, tenant, importBatch.RawSourceID, rawRowID)
	if err != nil {
		t.Fatalf("GetProviderTransactionByRawRow() error = %v", err)
	}
	if byRow.ID != transaction.ID {
		t.Errorf("by row id = %s, want %s", byRow.ID, transaction.ID)
	}

	byExternal, err := repo.GetProviderTransactionByExternalID(ctx, tenant, account.ID, "provenance-tx")
	if err != nil {
		t.Fatalf("GetProviderTransactionByExternalID() error = %v", err)
	}
	if byExternal.ID != transaction.ID {
		t.Errorf("by external id = %s, want %s", byExternal.ID, transaction.ID)
	}
}
