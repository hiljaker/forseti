package ingestion

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository"
)

type fakeStore struct {
	provider    domain.ProviderAccount
	providerErr error
	imports     map[string]domain.ImportBatch
	created     repository.CreateImportParams
	rowErrors   []domain.ImportRowError
}

func newFakeStore() *fakeStore {
	return &fakeStore{imports: make(map[string]domain.ImportBatch)}
}

func (s *fakeStore) GetProviderAccount(context.Context, repository.Tenant, uuid.UUID) (domain.ProviderAccount, error) {
	if s.providerErr != nil {
		return domain.ProviderAccount{}, s.providerErr
	}
	return s.provider, nil
}

func (s *fakeStore) GetImportByChecksum(_ context.Context, _ repository.Tenant, sourceType domain.ImportSourceType, checksum string) (domain.ImportBatch, error) {
	key := string(sourceType) + "|" + checksum
	batch, ok := s.imports[key]
	if !ok {
		return domain.ImportBatch{}, repository.ErrNotFound
	}
	return batch, nil
}

func (s *fakeStore) CreateImport(_ context.Context, params repository.CreateImportParams) (domain.ImportBatch, error) {
	s.created = params
	batch := domain.ImportBatch{
		ID:                uuid.New(),
		OrganizationID:    params.Tenant.OrganizationID(),
		SourceType:        params.SourceType,
		ProviderAccountID: params.ProviderAccountID,
		Filename:          params.Filename,
		Checksum:          params.Checksum,
		Status:            domain.ImportStatusReceived,
		RawSourceID:       params.RawSourceID,
	}
	s.imports[string(params.SourceType)+"|"+params.Checksum] = batch
	return batch, nil
}

func (s *fakeStore) GetImport(_ context.Context, _ repository.Tenant, importID uuid.UUID) (domain.ImportBatch, error) {
	for _, batch := range s.imports {
		if batch.ID == importID {
			return batch, nil
		}
	}
	return domain.ImportBatch{}, repository.ErrNotFound
}

func (s *fakeStore) ListImports(context.Context, repository.Tenant, string, string) ([]domain.ImportBatch, error) {
	items := make([]domain.ImportBatch, 0, len(s.imports))
	for _, batch := range s.imports {
		items = append(items, batch)
	}
	return items, nil
}

func (s *fakeStore) ListImportErrors(context.Context, repository.Tenant, uuid.UUID) ([]domain.ImportRowError, error) {
	return s.rowErrors, nil
}

type fakeObjectStore struct {
	key    string
	body   []byte
	size   int64
	putErr error
}

func (s *fakeObjectStore) Put(_ context.Context, key string, reader io.Reader, size int64, _ string) error {
	if s.putErr != nil {
		return s.putErr
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		return err
	}
	s.key = key
	s.body = body
	s.size = size
	return nil
}

func (s *fakeObjectStore) Get(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader("")), nil
}

func (s *fakeObjectStore) URI(key string) string {
	return "fake://" + key
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func testProviderAccount() domain.ProviderAccount {
	return domain.ProviderAccount{
		ID:           uuid.New(),
		ProviderCode: "beta",
		Name:         "Beta",
		Status:       domain.ProviderAccountStatusActive,
	}
}

func TestUploadImport(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	objects := &fakeObjectStore{}
	service := NewService(store, objects, 1<<20)
	providerID := store.provider.ID

	result, err := service.Upload(context.Background(), testTenant(t), UploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "../report.csv",
		Reader:            strings.NewReader("provider_transaction_id,amount_minor,currency,status_raw,occurred_at,settled_at,parent_provider_transaction_id\npy_1,1000,IDR,SUCCEEDED,2026-12-12T10:00:00Z,,\n"),
		Audit:             AuditInfo{ActorType: domain.AuditActorUser},
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.Duplicate {
		t.Error("Duplicate = true, want false")
	}
	if result.Batch.Filename != "report.csv" {
		t.Errorf("Filename = %q, want report.csv", result.Batch.Filename)
	}
	if result.Batch.Status != domain.ImportStatusReceived {
		t.Errorf("Status = %q, want received", result.Batch.Status)
	}
	if len(objects.body) == 0 {
		t.Error("object body is empty")
	}
	if !strings.HasPrefix(objects.key, "org/") || !strings.Contains(objects.key, "/provider_report/") {
		t.Errorf("key = %q", objects.key)
	}
	if store.created.StorageURI != "fake://"+objects.key {
		t.Errorf("StorageURI = %q", store.created.StorageURI)
	}
	if store.created.Audit.ActorType != domain.AuditActorUser {
		t.Errorf("audit actor = %q", store.created.Audit.ActorType)
	}
}

func TestUploadDuplicateChecksum(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	objects := &fakeObjectStore{}
	service := NewService(store, objects, 1<<20)
	providerID := store.provider.ID
	input := UploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "report.csv",
		Reader:            strings.NewReader("header\nrow\n"),
	}

	first, err := service.Upload(context.Background(), testTenant(t), input)
	if err != nil {
		t.Fatalf("Upload(first) error = %v", err)
	}
	objects.body = nil

	second, err := service.Upload(context.Background(), testTenant(t), UploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "report-again.csv",
		Reader:            strings.NewReader("header\nrow\n"),
	})
	if err != nil {
		t.Fatalf("Upload(second) error = %v", err)
	}
	if !second.Duplicate {
		t.Error("Duplicate = false, want true")
	}
	if second.Batch.ID != first.Batch.ID {
		t.Errorf("duplicate import id = %s, want %s", second.Batch.ID, first.Batch.ID)
	}
	if len(objects.body) != 0 {
		t.Error("duplicate upload stored object again")
	}
}

func TestUploadValidation(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	service := NewService(store, &fakeObjectStore{}, 1<<20)
	providerID := store.provider.ID

	tests := []struct {
		name      string
		input     UploadInput
		wantField string
	}{
		{name: "unsupported source", input: UploadInput{SourceType: "bank_statement", ProviderAccountID: &providerID, Filename: "a.csv", Reader: strings.NewReader("x")}, wantField: "source_type"},
		{name: "missing provider", input: UploadInput{SourceType: "provider_report", Filename: "a.csv", Reader: strings.NewReader("x")}, wantField: "provider_account_id"},
		{name: "wrong extension", input: UploadInput{SourceType: "provider_report", ProviderAccountID: &providerID, Filename: "a.xlsx", Reader: strings.NewReader("x")}, wantField: "file"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Upload(context.Background(), testTenant(t), test.input)
			var validation *ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			found := false
			for _, field := range validation.Fields {
				if field.Field == test.wantField {
					found = true
				}
			}
			if !found {
				t.Errorf("fields = %+v, want %s", validation.Fields, test.wantField)
			}
		})
	}
}

func TestUploadFileTooLargeAndEmpty(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	service := NewService(store, &fakeObjectStore{}, 4)
	providerID := store.provider.ID

	_, err := service.Upload(context.Background(), testTenant(t), UploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "a.csv",
		Reader:            strings.NewReader("12345"),
	})
	if !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("error = %v, want ErrFileTooLarge", err)
	}

	_, err = service.Upload(context.Background(), testTenant(t), UploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "a.csv",
		Reader:            strings.NewReader(""),
	})
	if !errors.Is(err, ErrEmptyFile) {
		t.Errorf("error = %v, want ErrEmptyFile", err)
	}
}

func TestUploadStorageUnavailable(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	service := NewService(store, &fakeObjectStore{putErr: errors.New("storage: not configured")}, 1<<20)
	providerID := store.provider.ID

	_, err := service.Upload(context.Background(), testTenant(t), UploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "a.csv",
		Reader:            strings.NewReader("x"),
	})
	if err == nil {
		t.Fatal("error = nil, want storage error")
	}
}
