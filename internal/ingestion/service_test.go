package ingestion

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/platform/storage"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	provider         domain.ProviderAccount
	providerErr      error
	bankAccount      domain.BankAccount
	bankErr          error
	imports          map[string]domain.ImportBatch
	created          repository.CreateImportParams
	rowErrors        []domain.ImportRowError
	idempotentParams repository.CreateExpectedPaymentIdempotentParams
	idempotentResult repository.ExpectedPaymentIdempotentResult
	idempotentErr    error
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

func (s *fakeStore) GetBankAccount(context.Context, repository.Tenant, uuid.UUID) (domain.BankAccount, error) {
	if s.bankErr != nil {
		return domain.BankAccount{}, s.bankErr
	}
	return s.bankAccount, nil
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
		BankAccountID:     params.BankAccountID,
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
	key           string
	body          []byte
	size          int64
	putErr        error
	presignKey    string
	presignExpiry time.Duration
	presignErr    error
	getErr        error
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

func (s *fakeObjectStore) PresignPut(_ context.Context, key string, expires time.Duration) (string, error) {
	if s.presignErr != nil {
		return "", s.presignErr
	}
	s.presignKey = key
	s.presignExpiry = expires
	return "https://storage.example/" + key + "?sig=test", nil
}

func (s *fakeObjectStore) Get(context.Context, string) (io.ReadCloser, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return io.NopCloser(strings.NewReader(string(s.body))), nil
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
		{name: "unsupported source", input: UploadInput{SourceType: "expected_payment", ProviderAccountID: &providerID, Filename: "a.csv", Reader: strings.NewReader("x")}, wantField: "source_type"},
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

func TestUploadBankStatement(t *testing.T) {
	store := newFakeStore()
	bankID := uuid.New()
	store.bankAccount = domain.BankAccount{ID: bankID, OrganizationID: uuid.New(), Currency: "IDR", Status: domain.BankAccountStatusActive}
	objects := &fakeObjectStore{}
	service := NewService(store, objects, 1<<20)

	result, err := service.Upload(context.Background(), testTenant(t), UploadInput{
		SourceType:    "bank_statement",
		BankAccountID: &bankID,
		Filename:      "statement.csv",
		Reader:        strings.NewReader(validBankCSV),
	})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if result.Batch.SourceType != domain.ImportSourceTypeBankStatement {
		t.Errorf("source type = %q", result.Batch.SourceType)
	}
	if store.created.BankAccountID == nil || *store.created.BankAccountID != bankID {
		t.Errorf("bank account = %v, want %s", store.created.BankAccountID, bankID)
	}
	if store.created.ContentType != "text/csv" {
		t.Errorf("content type = %q, want text/csv", store.created.ContentType)
	}
	if len(objects.body) == 0 {
		t.Error("raw source was not stored")
	}
}

func TestUploadBankStatementValidation(t *testing.T) {
	store := newFakeStore()
	bankID := uuid.New()
	store.bankAccount = domain.BankAccount{ID: bankID, Status: domain.BankAccountStatusActive}
	service := NewService(store, &fakeObjectStore{}, 1<<20)
	providerID := uuid.New()

	tests := []struct {
		name      string
		input     UploadInput
		wantField string
	}{
		{name: "missing bank account", input: UploadInput{SourceType: "bank_statement", Filename: "a.csv", Reader: strings.NewReader("x")}, wantField: "bank_account_id"},
		{name: "provider account not allowed", input: UploadInput{SourceType: "bank_statement", BankAccountID: &bankID, ProviderAccountID: &providerID, Filename: "a.csv", Reader: strings.NewReader("x")}, wantField: "provider_account_id"},
		{name: "wrong extension", input: UploadInput{SourceType: "bank_statement", BankAccountID: &bankID, Filename: "a.txt", Reader: strings.NewReader("x")}, wantField: "file"},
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

func (s *fakeStore) CreateExpectedPaymentIdempotent(_ context.Context, params repository.CreateExpectedPaymentIdempotentParams) (repository.ExpectedPaymentIdempotentResult, error) {
	s.idempotentParams = params
	if s.idempotentErr != nil {
		return repository.ExpectedPaymentIdempotentResult{}, s.idempotentErr
	}
	if s.idempotentResult.Body == nil && params.BuildResponse != nil {
		status, body := params.BuildResponse(s.idempotentResult.Payment)
		s.idempotentResult.Status = status
		s.idempotentResult.Body = body
	}
	return s.idempotentResult, nil
}

func TestCreateExpectedPaymentValidation(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	service := NewService(store, &fakeObjectStore{}, 1<<20)

	tests := []struct {
		name      string
		key       string
		input     CreateExpectedPaymentInput
		wantField string
	}{
		{name: "missing key", input: CreateExpectedPaymentInput{ProviderAccountID: store.provider.ID.String(), ExpectedAmountMinor: 1000, Currency: "IDR", DueAt: "2026-12-12T00:00:00Z"}, wantField: "Idempotency-Key"},
		{name: "invalid provider", key: "k", input: CreateExpectedPaymentInput{ProviderAccountID: "bad", ExpectedAmountMinor: 1000, Currency: "IDR", DueAt: "2026-12-12T00:00:00Z"}, wantField: "provider_account_id"},
		{name: "zero amount", key: "k", input: CreateExpectedPaymentInput{ProviderAccountID: store.provider.ID.String(), Currency: "IDR", DueAt: "2026-12-12T00:00:00Z"}, wantField: "expected_amount_minor"},
		{name: "invalid currency", key: "k", input: CreateExpectedPaymentInput{ProviderAccountID: store.provider.ID.String(), ExpectedAmountMinor: 1000, Currency: "RUPIAH", DueAt: "2026-12-12T00:00:00Z"}, wantField: "currency"},
		{name: "invalid due date", key: "k", input: CreateExpectedPaymentInput{ProviderAccountID: store.provider.ID.String(), ExpectedAmountMinor: 1000, Currency: "IDR", DueAt: "besok"}, wantField: "due_at"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CreateExpectedPayment(context.Background(), testTenant(t), AuditInfo{}, test.key, test.input)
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

func TestCreateExpectedPayment(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	store.idempotentResult.Payment = domain.ExpectedPayment{
		ID:                     uuid.New(),
		ProviderAccountID:      store.provider.ID,
		ExpectedAmountMinor:    1000000,
		Currency:               "IDR",
		Status:                 domain.ExpectedPaymentStatusOpen,
		ReconciliationStatus:   domain.ReconciliationStatusUnmatched,
		AmountUnallocatedMinor: 1000000,
		DueAt:                  time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		Version:                1,
		CreatedAt:              time.Now().UTC(),
	}
	service := NewService(store, &fakeObjectStore{}, 1<<20)

	result, err := service.CreateExpectedPayment(context.Background(), testTenant(t), AuditInfo{}, " key-1 ", CreateExpectedPaymentInput{
		ProviderAccountID:   store.provider.ID.String(),
		MerchantOrderRef:    " ORD-1 ",
		ExpectedAmountMinor: 1000000,
		Currency:            "idr",
		DueAt:               "2026-12-12T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("CreateExpectedPayment() error = %v", err)
	}
	if result.Status != 201 || len(result.Body) == 0 {
		t.Errorf("result = %+v", result)
	}
	if store.idempotentParams.Key != "key-1" {
		t.Errorf("key = %q, want key-1", store.idempotentParams.Key)
	}
	if store.idempotentParams.Currency != "IDR" {
		t.Errorf("currency = %q, want IDR", store.idempotentParams.Currency)
	}
	if store.idempotentParams.MerchantOrderRef != "ORD-1" {
		t.Errorf("order ref = %q", store.idempotentParams.MerchantOrderRef)
	}
	if store.idempotentParams.RequestHash == "" {
		t.Error("request hash is empty")
	}
	if store.idempotentParams.ExpiresAt.Before(time.Now()) {
		t.Error("expires_at is in the past")
	}
}

func TestCreateExpectedPaymentIdempotencyConflict(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	store.idempotentErr = repository.ErrIdempotencyConflict
	service := NewService(store, &fakeObjectStore{}, 1<<20)

	_, err := service.CreateExpectedPayment(context.Background(), testTenant(t), AuditInfo{}, "key", CreateExpectedPaymentInput{
		ProviderAccountID:   store.provider.ID.String(),
		ExpectedAmountMinor: 1000,
		Currency:            "IDR",
		DueAt:               "2026-12-12T00:00:00Z",
	})
	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Errorf("error = %v, want ErrIdempotencyConflict", err)
	}
}

func TestExpectedPaymentRequestHashStable(t *testing.T) {
	providerID := uuid.New()
	dueAt := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	first, err := expectedPaymentRequestHash(providerID, "ORD-1", "", "", 1000, "IDR", dueAt)
	if err != nil {
		t.Fatalf("hash() error = %v", err)
	}
	second, err := expectedPaymentRequestHash(providerID, "ORD-1", "", "", 1000, "IDR", dueAt)
	if err != nil {
		t.Fatalf("hash() error = %v", err)
	}
	if first != second {
		t.Error("hash is not stable")
	}
	third, err := expectedPaymentRequestHash(providerID, "ORD-1", "", "", 2000, "IDR", dueAt)
	if err != nil {
		t.Fatalf("hash() error = %v", err)
	}
	if first == third {
		t.Error("hash did not change with amount")
	}
}

func TestPresignAndCompleteUpload(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	objects := &fakeObjectStore{}
	service := NewService(store, objects, 1<<20)
	tenant := testTenant(t)
	providerID := store.provider.ID
	body := "provider_transaction_id,amount_minor,currency,status_raw,occurred_at,settled_at,parent_provider_transaction_id\npy_1,1000,IDR,SETTLED,2026-12-12T10:00:00Z,,\n"
	audit := AuditInfo{ActorType: domain.AuditActorUser}

	presign, err := service.PresignUpload(context.Background(), tenant, PresignUploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "../report.csv",
		Size:              int64(len(body)),
		Audit:             audit,
	})
	if err != nil {
		t.Fatalf("PresignUpload() error = %v", err)
	}
	expectedPrefix := "org/" + tenant.OrganizationID().String() + "/provider_report/"
	if !strings.HasPrefix(presign.ObjectKey, expectedPrefix) {
		t.Errorf("ObjectKey = %q, want prefix %q", presign.ObjectKey, expectedPrefix)
	}
	if !strings.HasPrefix(presign.UploadURL, "https://storage.example/"+presign.ObjectKey) {
		t.Errorf("UploadURL = %q", presign.UploadURL)
	}
	if presign.ContentType != "text/csv" {
		t.Errorf("ContentType = %q, want text/csv", presign.ContentType)
	}
	if objects.presignKey != presign.ObjectKey || objects.presignExpiry != presignedUploadTTL {
		t.Errorf("presign = key %q expiry %v", objects.presignKey, objects.presignExpiry)
	}
	if !presign.ExpiresAt.After(time.Now().UTC()) {
		t.Errorf("ExpiresAt = %v, want future time", presign.ExpiresAt)
	}

	objects.body = []byte(body)
	complete, err := service.CompletePresignedUpload(context.Background(), tenant, CompletePresignedUploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "report.csv",
		Size:              int64(len(body)),
		ObjectKey:         presign.ObjectKey,
		Audit:             audit,
	})
	if err != nil {
		t.Fatalf("CompletePresignedUpload() error = %v", err)
	}
	if complete.Duplicate {
		t.Error("Duplicate = true, want false")
	}
	if complete.Batch.Filename != "report.csv" || complete.Batch.Status != domain.ImportStatusReceived {
		t.Errorf("batch = %+v", complete.Batch)
	}
	if store.created.StorageURI != "fake://"+presign.ObjectKey {
		t.Errorf("StorageURI = %q", store.created.StorageURI)
	}
	if store.created.ContentType != "text/csv" || store.created.SizeBytes != int64(len(body)) {
		t.Errorf("created = %+v", store.created)
	}
	rawID, err := parsePresignedObjectKey(tenant.OrganizationID(), domain.ImportSourceTypeProviderReport, presign.ObjectKey)
	if err != nil {
		t.Fatalf("parse key: %v", err)
	}
	if store.created.RawSourceID != rawID {
		t.Errorf("RawSourceID = %s, want %s", store.created.RawSourceID, rawID)
	}

	duplicate, err := service.CompletePresignedUpload(context.Background(), tenant, CompletePresignedUploadInput{
		SourceType:        "provider_report",
		ProviderAccountID: &providerID,
		Filename:          "report-copy.csv",
		Size:              int64(len(body)),
		ObjectKey:         presign.ObjectKey,
		Audit:             audit,
	})
	if err != nil {
		t.Fatalf("CompletePresignedUpload(duplicate) error = %v", err)
	}
	if !duplicate.Duplicate || duplicate.Batch.ID != complete.Batch.ID {
		t.Errorf("duplicate = %+v, want duplicate of %s", duplicate, complete.Batch.ID)
	}
}

func TestPresignUploadValidation(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	providerID := store.provider.ID
	tenant := testTenant(t)

	tests := []struct {
		name      string
		service   *Service
		input     PresignUploadInput
		wantErr   error
		wantField string
	}{
		{
			name:      "zero size",
			service:   NewService(store, &fakeObjectStore{}, 1<<20),
			input:     PresignUploadInput{SourceType: "provider_report", ProviderAccountID: &providerID, Filename: "report.csv"},
			wantField: "size_bytes",
		},
		{
			name:    "too large",
			service: NewService(store, &fakeObjectStore{}, 4),
			input:   PresignUploadInput{SourceType: "provider_report", ProviderAccountID: &providerID, Filename: "report.csv", Size: 10},
			wantErr: ErrFileTooLarge,
		},
		{
			name:    "storage nil",
			service: NewService(store, nil, 1<<20),
			input:   PresignUploadInput{SourceType: "provider_report", ProviderAccountID: &providerID, Filename: "report.csv", Size: 10},
			wantErr: ErrStorageUnavailable,
		},
		{
			name:    "presign error",
			service: NewService(store, &fakeObjectStore{presignErr: errors.New("boom")}, 1<<20),
			input:   PresignUploadInput{SourceType: "provider_report", ProviderAccountID: &providerID, Filename: "report.csv", Size: 10},
			wantErr: nil,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.service.PresignUpload(context.Background(), tenant, test.input)
			if err == nil {
				t.Fatal("PresignUpload() error = nil, want error")
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Fatalf("error = %v, want %v", err, test.wantErr)
			}
			if test.wantField != "" {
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
			}
		})
	}
}

func TestCompletePresignedUploadValidation(t *testing.T) {
	store := newFakeStore()
	store.provider = testProviderAccount()
	providerID := store.provider.ID
	tenant := testTenant(t)
	body := "a,b\n1,2\n"
	validKey := "org/" + tenant.OrganizationID().String() + "/provider_report/2026/12/" + uuid.NewString()

	tests := []struct {
		name      string
		objects   *fakeObjectStore
		objectKey string
		size      int64
		wantErr   error
		wantField string
	}{
		{
			name:      "other organization key",
			objects:   &fakeObjectStore{body: []byte(body)},
			objectKey: "org/" + uuid.NewString() + "/provider_report/2026/12/" + uuid.NewString(),
			size:      int64(len(body)),
			wantField: "object_key",
		},
		{
			name:      "wrong source key",
			objects:   &fakeObjectStore{body: []byte(body)},
			objectKey: strings.Replace(validKey, "provider_report", "bank_statement", 1),
			size:      int64(len(body)),
			wantField: "object_key",
		},
		{
			name:      "malformed key",
			objects:   &fakeObjectStore{body: []byte(body)},
			objectKey: "org/" + tenant.OrganizationID().String() + "/provider_report/2026/12/not-a-uuid",
			size:      int64(len(body)),
			wantField: "object_key",
		},
		{
			name:      "object not found",
			objects:   &fakeObjectStore{getErr: storage.ErrNotFound},
			objectKey: validKey,
			size:      int64(len(body)),
			wantField: "object_key",
		},
		{
			name:      "size mismatch",
			objects:   &fakeObjectStore{body: []byte(body)},
			objectKey: validKey,
			size:      int64(len(body)) + 1,
			wantField: "size_bytes",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(store, test.objects, 1<<20)
			_, err := service.CompletePresignedUpload(context.Background(), tenant, CompletePresignedUploadInput{
				SourceType:        "provider_report",
				ProviderAccountID: &providerID,
				Filename:          "report.csv",
				Size:              test.size,
				ObjectKey:         test.objectKey,
			})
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
