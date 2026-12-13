package ingestion

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository"
)

type fakeProcessorStore struct {
	batch        domain.ImportBatch
	rawSource    domain.RawSource
	account      domain.ProviderAccount
	transactions map[string]domain.ProviderTransaction
	rowErrors    []repository.CreateImportRowErrorParams
	statuses     []repository.UpdateImportStatusParams
}

func newFakeProcessorStore() *fakeProcessorStore {
	return &fakeProcessorStore{transactions: make(map[string]domain.ProviderTransaction)}
}

func (s *fakeProcessorStore) GetImport(context.Context, repository.Tenant, uuid.UUID) (domain.ImportBatch, error) {
	return s.batch, nil
}

func (s *fakeProcessorStore) GetRawSource(context.Context, repository.Tenant, uuid.UUID) (domain.RawSource, error) {
	return s.rawSource, nil
}

func (s *fakeProcessorStore) GetProviderAccount(context.Context, repository.Tenant, uuid.UUID) (domain.ProviderAccount, error) {
	return s.account, nil
}

func (s *fakeProcessorStore) UpdateImportStatus(_ context.Context, params repository.UpdateImportStatusParams) (domain.ImportBatch, error) {
	s.statuses = append(s.statuses, params)
	s.batch.Status = params.Status
	s.batch.TotalRows = params.TotalRows
	s.batch.ValidRows = params.ValidRows
	s.batch.InvalidRows = params.InvalidRows
	s.batch.CompletedAt = params.CompletedAt
	return s.batch, nil
}

func (s *fakeProcessorStore) CreateImportRowError(_ context.Context, params repository.CreateImportRowErrorParams) error {
	for _, existing := range s.rowErrors {
		if existing.ImportBatchID == params.ImportBatchID && existing.RowNumber == params.RowNumber && existing.Field == params.Field && existing.ErrorCode == params.ErrorCode {
			return nil
		}
	}
	s.rowErrors = append(s.rowErrors, params)
	return nil
}

func (s *fakeProcessorStore) CreateProviderTransaction(_ context.Context, params repository.CreateProviderTransactionParams) (domain.ProviderTransaction, error) {
	if _, exists := s.transactions[params.ProviderTransactionID]; exists {
		return domain.ProviderTransaction{}, repository.ErrConflict
	}
	transaction := domain.ProviderTransaction{
		ID:                    uuid.New(),
		ProviderAccountID:     params.ProviderAccountID,
		ProviderTransactionID: params.ProviderTransactionID,
		AmountMinor:           params.AmountMinor,
		RawSourceID:           params.RawSourceID,
	}
	if params.RawRowID != "" {
		rowID := params.RawRowID
		transaction.RawRowID = &rowID
	}
	s.transactions[params.ProviderTransactionID] = transaction
	return transaction, nil
}

func (s *fakeProcessorStore) GetProviderTransactionByExternalID(_ context.Context, _ repository.Tenant, _ uuid.UUID, externalID string) (domain.ProviderTransaction, error) {
	transaction, ok := s.transactions[externalID]
	if !ok {
		return domain.ProviderTransaction{}, repository.ErrNotFound
	}
	return transaction, nil
}

func (s *fakeProcessorStore) GetProviderTransactionByRawRow(_ context.Context, _ repository.Tenant, rawSourceID uuid.UUID, rawRowID string) (domain.ProviderTransaction, error) {
	for _, transaction := range s.transactions {
		if transaction.RawSourceID != nil && *transaction.RawSourceID == rawSourceID && transaction.RawRowID != nil && *transaction.RawRowID == rawRowID {
			return transaction, nil
		}
	}
	return domain.ProviderTransaction{}, repository.ErrNotFound
}

type fakeProcessorStorage struct {
	content string
	err     error
}

func (s *fakeProcessorStorage) Get(context.Context, string) (io.ReadCloser, error) {
	if s.err != nil {
		return nil, s.err
	}
	return io.NopCloser(strings.NewReader(s.content)), nil
}

func (s *fakeProcessorStorage) Put(context.Context, string, io.Reader, int64, string) error {
	return nil
}

func (s *fakeProcessorStorage) URI(key string) string {
	return "s3://bucket/" + key
}

func TestProcessImportPartialAcceptance(t *testing.T) {
	store := newFakeProcessorStore()
	rawSourceID := uuid.New()
	store.batch = domain.ImportBatch{
		ID:                uuid.New(),
		OrganizationID:    uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: ptrUUID(uuid.New()),
		Status:            domain.ImportStatusReceived,
		RawSourceID:       rawSourceID,
	}
	store.rawSource = domain.RawSource{ID: rawSourceID, StorageURI: "s3://bucket/key"}
	store.account = domain.ProviderAccount{ID: *store.batch.ProviderAccountID, ProviderCode: "beta", Status: domain.ProviderAccountStatusActive}
	storage := &fakeProcessorStorage{content: providerHeader +
		"py_1,1000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n" +
		"py_2,0,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n"}
	processor := NewProcessor(store, storage, 100)
	tenant, _ := repository.NewTenant(store.batch.OrganizationID)

	if err := processor.ProcessImport(context.Background(), tenant, store.batch.ID); err != nil {
		t.Fatalf("ProcessImport() error = %v", err)
	}
	if store.batch.Status != domain.ImportStatusCompletedWithErrors {
		t.Errorf("status = %q, want completed_with_errors", store.batch.Status)
	}
	if store.batch.TotalRows != 2 || store.batch.ValidRows != 1 || store.batch.InvalidRows != 1 {
		t.Errorf("counters = total %d valid %d invalid %d", store.batch.TotalRows, store.batch.ValidRows, store.batch.InvalidRows)
	}
	if len(store.transactions) != 1 {
		t.Errorf("transactions = %d, want 1", len(store.transactions))
	}
	if len(store.rowErrors) != 1 || store.rowErrors[0].ErrorCode != "INVALID_AMOUNT" {
		t.Errorf("row errors = %+v", store.rowErrors)
	}

	// Retry harus idempotent.
	if err := processor.ProcessImport(context.Background(), tenant, store.batch.ID); err != nil {
		t.Fatalf("ProcessImport(retry) error = %v", err)
	}
	if len(store.transactions) != 1 {
		t.Errorf("transactions after retry = %d, want 1", len(store.transactions))
	}
}

func TestProcessImportFileFailure(t *testing.T) {
	store := newFakeProcessorStore()
	rawSourceID := uuid.New()
	store.batch = domain.ImportBatch{
		ID:                uuid.New(),
		OrganizationID:    uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: ptrUUID(uuid.New()),
		Status:            domain.ImportStatusReceived,
		RawSourceID:       rawSourceID,
	}
	store.rawSource = domain.RawSource{ID: rawSourceID, StorageURI: "s3://bucket/key"}
	store.account = domain.ProviderAccount{ID: *store.batch.ProviderAccountID, ProviderCode: "beta", Status: domain.ProviderAccountStatusActive}
	processor := NewProcessor(store, &fakeProcessorStorage{content: "wrong,header\n"}, 100)
	tenant, _ := repository.NewTenant(store.batch.OrganizationID)

	if err := processor.ProcessImport(context.Background(), tenant, store.batch.ID); err != nil {
		t.Fatalf("ProcessImport() error = %v", err)
	}
	if store.batch.Status != domain.ImportStatusFailed {
		t.Errorf("status = %q, want failed", store.batch.Status)
	}
	if len(store.rowErrors) != 1 || store.rowErrors[0].ErrorCode != "PARSE_FAILED" {
		t.Errorf("row errors = %+v", store.rowErrors)
	}
}

func TestProcessImportChecksumMismatch(t *testing.T) {
	store := newFakeProcessorStore()
	rawSourceID := uuid.New()
	store.batch = domain.ImportBatch{
		ID:                uuid.New(),
		OrganizationID:    uuid.New(),
		SourceType:        domain.ImportSourceTypeProviderReport,
		ProviderAccountID: ptrUUID(uuid.New()),
		Status:            domain.ImportStatusReceived,
		RawSourceID:       rawSourceID,
	}
	store.rawSource = domain.RawSource{ID: rawSourceID, StorageURI: "s3://bucket/key", Checksum: "deadbeef"}
	store.account = domain.ProviderAccount{ID: *store.batch.ProviderAccountID, ProviderCode: "beta", Status: domain.ProviderAccountStatusActive}
	processor := NewProcessor(store, &fakeProcessorStorage{content: providerHeader + "py_1,1000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n"}, 100)
	tenant, _ := repository.NewTenant(store.batch.OrganizationID)

	if err := processor.ProcessImport(context.Background(), tenant, store.batch.ID); err != nil {
		t.Fatalf("ProcessImport() error = %v", err)
	}
	if store.batch.Status != domain.ImportStatusFailed {
		t.Errorf("status = %q, want failed", store.batch.Status)
	}
	if len(store.rowErrors) != 1 || store.rowErrors[0].ErrorCode != "CHECKSUM_MISMATCH" {
		t.Errorf("row errors = %+v", store.rowErrors)
	}
	if len(store.transactions) != 0 {
		t.Errorf("transactions = %d, want 0", len(store.transactions))
	}
}

func TestProcessImportSkipsCompleted(t *testing.T) {
	store := newFakeProcessorStore()
	store.batch = domain.ImportBatch{ID: uuid.New(), OrganizationID: uuid.New(), Status: domain.ImportStatusCompleted}
	processor := NewProcessor(store, &fakeProcessorStorage{}, 100)
	tenant, _ := repository.NewTenant(store.batch.OrganizationID)

	if err := processor.ProcessImport(context.Background(), tenant, store.batch.ID); err != nil {
		t.Fatalf("ProcessImport() error = %v", err)
	}
	if len(store.statuses) != 0 {
		t.Errorf("status updates = %d, want 0", len(store.statuses))
	}
}

func ptrUUID(value uuid.UUID) *uuid.UUID {
	return &value
}

func TestProcessorStorageKey(t *testing.T) {
	if got := storageKey("s3://bucket/org/1/file/key"); got != "org/1/file/key" {
		t.Errorf("storageKey() = %q", got)
	}
	if got := storageKey("fake://key"); got != "fake://key" {
		t.Errorf("storageKey() = %q", got)
	}
}
