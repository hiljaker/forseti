package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func newExpectedPaymentParams(tenant repository.Tenant, providerID uuid.UUID, key, hash string) repository.CreateExpectedPaymentIdempotentParams {
	return repository.CreateExpectedPaymentIdempotentParams{
		CreateExpectedPaymentParams: repository.CreateExpectedPaymentParams{
			Tenant:              tenant,
			ProviderAccountID:   providerID,
			MerchantOrderRef:    "ORD-1001",
			ExpectedAmountMinor: 1000000,
			Currency:            "IDR",
			DueAt:               time.Now().UTC().Add(24 * time.Hour),
		},
		Key:         key,
		RequestHash: hash,
		ExpiresAt:   time.Now().UTC().Add(24 * time.Hour),
		Audit:       testAuditInfo(),
		BuildResponse: func(payment domain.ExpectedPayment) (int, []byte) {
			return 201, []byte(`{"id":"` + payment.ID.String() + `"}`)
		},
	}
}

func TestExpectedPaymentIdempotency(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Idem Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	key := "key-" + uuid.NewString()
	hash := "hash-" + uuid.NewString()

	first, err := repo.CreateExpectedPaymentIdempotent(ctx, newExpectedPaymentParams(tenant, account.ID, key, hash))
	if err != nil {
		t.Fatalf("CreateExpectedPaymentIdempotent(first) error = %v", err)
	}
	if first.Replayed {
		t.Error("first Replayed = true, want false")
	}
	if first.Status != 201 || len(first.Body) == 0 {
		t.Errorf("first result = %+v", first)
	}

	second, err := repo.CreateExpectedPaymentIdempotent(ctx, newExpectedPaymentParams(tenant, account.ID, key, hash))
	if err != nil {
		t.Fatalf("CreateExpectedPaymentIdempotent(second) error = %v", err)
	}
	if !second.Replayed {
		t.Error("second Replayed = false, want true")
	}
	if expectedPaymentIDFromBody(t, second.Body) != first.Payment.ID {
		t.Errorf("replayed body = %s, want payment %s", second.Body, first.Payment.ID)
	}

	var count int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM expected_payments WHERE organization_id = $1`, org.ID).Scan(&count); err != nil {
		t.Fatalf("count expected payments: %v", err)
	}
	if count != 1 {
		t.Errorf("expected payments = %d, want 1", count)
	}

	_, err = repo.CreateExpectedPaymentIdempotent(ctx, newExpectedPaymentParams(tenant, account.ID, key, "different-hash"))
	if !errors.Is(err, repository.ErrIdempotencyConflict) {
		t.Errorf("conflict error = %v, want ErrIdempotencyConflict", err)
	}

	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "expected_payment", first.Payment.ID)
	if err != nil || len(events) != 1 || events[0].Action != "expected_payment.create" {
		t.Errorf("audit events = %+v, %v", events, err)
	}
}

func TestExpectedPaymentIdempotencyConcurrent(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Idem Concurrent", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	key := "concurrent-" + uuid.NewString()
	hash := "hash-" + uuid.NewString()

	var wg sync.WaitGroup
	results := make([]repository.ExpectedPaymentIdempotentResult, 2)
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index], errs[index] = repo.CreateExpectedPaymentIdempotent(ctx, newExpectedPaymentParams(tenant, account.ID, key, hash))
		}(i)
	}
	wg.Wait()

	for i := 0; i < 2; i++ {
		if errs[i] != nil {
			t.Fatalf("result %d error = %v", i, errs[i])
		}
	}
	if expectedPaymentIDFromBody(t, results[0].Body) != expectedPaymentIDFromBody(t, results[1].Body) {
		t.Errorf("bodies differ: %s vs %s", results[0].Body, results[1].Body)
	}
	var count int
	if err := testPool.QueryRow(ctx, `SELECT count(*) FROM expected_payments WHERE organization_id = $1`, org.ID).Scan(&count); err != nil {
		t.Fatalf("count expected payments: %v", err)
	}
	if count != 1 {
		t.Errorf("expected payments = %d, want 1", count)
	}
}

func expectedPaymentIDFromBody(t *testing.T, body []byte) uuid.UUID {
	t.Helper()
	var payload struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	return payload.ID
}
