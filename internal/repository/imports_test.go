package repository_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestCreateImportWithRawSourceAndOutbox(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Import Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)
	rawSourceID := uuid.New()
	checksum := "checksum-" + uuid.NewString()

	batch, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:            tenant,
		RawSourceID:       rawSourceID,
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: &account.ID,
		Filename:          "report.csv",
		Checksum:          checksum,
		StorageURI:        "s3://bucket/key",
		ContentType:       "text/csv",
		SizeBytes:         123,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateImport() error = %v", err)
	}
	if batch.Status != domain.ImportStatusReceived {
		t.Errorf("Status = %q, want received", batch.Status)
	}
	if batch.RawSourceID != rawSourceID {
		t.Errorf("RawSourceID = %s, want %s", batch.RawSourceID, rawSourceID)
	}

	rawSource, err := repo.GetRawSource(ctx, tenant, rawSourceID)
	if err != nil {
		t.Fatalf("GetRawSource() error = %v", err)
	}
	if rawSource.Checksum != checksum {
		t.Errorf("Checksum = %q", rawSource.Checksum)
	}

	var outboxStatus string
	if err := testPool.QueryRow(ctx, `SELECT status FROM outbox_events WHERE aggregate_id = $1`, batch.ID).Scan(&outboxStatus); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if outboxStatus != "pending" {
		t.Errorf("outbox status = %q, want pending", outboxStatus)
	}

	events, err := repo.ListAuditEventsByEntity(ctx, tenant, "import_batch", batch.ID)
	if err != nil || len(events) != 1 || events[0].Action != "import.create" {
		t.Errorf("audit events = %+v, %v", events, err)
	}

	if _, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:            tenant,
		RawSourceID:       uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: &account.ID,
		Filename:          "report-2.csv",
		Checksum:          checksum,
		StorageURI:        "s3://bucket/key-2",
		ContentType:       "text/csv",
		SizeBytes:         123,
		Audit:             testAuditInfo(),
	}); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("duplicate import error = %v, want ErrConflict", err)
	}

	if _, err := testPool.Exec(ctx, `UPDATE raw_sources SET checksum = 'tampered' WHERE id = $1`, rawSourceID); err == nil {
		t.Error("UPDATE raw_sources succeeded, want error")
	}
	if _, err := testPool.Exec(ctx, `DELETE FROM raw_sources WHERE id = $1`, rawSourceID); err == nil {
		t.Error("DELETE raw_sources succeeded, want error")
	}
}

func TestWithImportLock(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	importID := uuid.New()

	started := make(chan struct{})
	release := make(chan struct{})
	lockErr := make(chan error, 1)
	var waitGroup sync.WaitGroup

	waitGroup.Add(1)
	go func() {
		defer waitGroup.Done()
		locked, err := repo.WithImportLock(ctx, importID, func() error {
			close(started)
			<-release
			return nil
		})
		if err != nil {
			lockErr <- err
			return
		}
		if !locked {
			lockErr <- errors.New("first caller did not acquire lock")
		}
	}()

	<-started
	acquired, err := repo.WithImportLock(ctx, importID, func() error {
		return errors.New("second caller must not run")
	})
	if err != nil {
		t.Fatalf("WithImportLock(second) error = %v", err)
	}
	if acquired {
		t.Error("WithImportLock(second) acquired lock, want false")
	}

	close(release)
	waitGroup.Wait()
	select {
	case err := <-lockErr:
		t.Fatalf("WithImportLock(first) error = %v", err)
	default:
	}

	acquired, err = repo.WithImportLock(ctx, importID, func() error { return nil })
	if err != nil {
		t.Fatalf("WithImportLock(after release) error = %v", err)
	}
	if !acquired {
		t.Error("WithImportLock(after release) = false, want true")
	}
}

func TestProcessPendingOutbox(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	org, err := repo.CreateOrganization(ctx, repository.CreateOrganizationParams{Name: "Outbox Org", Slug: "org-" + uuid.NewString()})
	if err != nil {
		t.Fatalf("CreateOrganization() error = %v", err)
	}
	tenant, _ := repository.NewTenant(org.ID)
	account := newProviderAccount(t, repo, tenant)

	batch, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:            tenant,
		RawSourceID:       uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: &account.ID,
		Filename:          "outbox.csv",
		Checksum:          "outbox-" + uuid.NewString(),
		StorageURI:        "s3://bucket/outbox",
		ContentType:       "text/csv",
		SizeBytes:         10,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateImport() error = %v", err)
	}

	published := 0
	count, err := repo.ProcessPendingOutbox(ctx, 10, func(event domain.OutboxEvent) error {
		if event.AggregateID != batch.ID {
			t.Errorf("aggregate id = %s, want %s", event.AggregateID, batch.ID)
		}
		published++
		return nil
	})
	if err != nil {
		t.Fatalf("ProcessPendingOutbox() error = %v", err)
	}
	if count != 1 || published != 1 {
		t.Errorf("published = %d, count = %d, want 1", published, count)
	}

	var status string
	if err := testPool.QueryRow(ctx, `SELECT status FROM outbox_events WHERE aggregate_id = $1`, batch.ID).Scan(&status); err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	if status != "published" {
		t.Errorf("outbox status = %q, want published", status)
	}

	second, err := repo.CreateImport(ctx, repository.CreateImportParams{
		Tenant:            tenant,
		RawSourceID:       uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: &account.ID,
		Filename:          "outbox-2.csv",
		Checksum:          "outbox-2-" + uuid.NewString(),
		StorageURI:        "s3://bucket/outbox-2",
		ContentType:       "text/csv",
		SizeBytes:         10,
		Audit:             testAuditInfo(),
	})
	if err != nil {
		t.Fatalf("CreateImport(second) error = %v", err)
	}
	count, err = repo.ProcessPendingOutbox(ctx, 10, func(domain.OutboxEvent) error {
		return errors.New("publish failed")
	})
	if err != nil {
		t.Fatalf("ProcessPendingOutbox(fail) error = %v", err)
	}
	if count != 0 {
		t.Errorf("published = %d, want 0", count)
	}
	var retryCount int
	if err := testPool.QueryRow(ctx, `SELECT retry_count FROM outbox_events WHERE aggregate_id = $1`, second.ID).Scan(&retryCount); err != nil {
		t.Fatalf("query outbox retry: %v", err)
	}
	if retryCount != 1 {
		t.Errorf("retry_count = %d, want 1", retryCount)
	}
}
