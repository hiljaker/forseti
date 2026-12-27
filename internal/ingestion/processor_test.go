package ingestion

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeProcessorStore struct {
	batch              domain.ImportBatch
	rawSource          domain.RawSource
	account            domain.ProviderAccount
	bankAccount        domain.BankAccount
	bankStatement      domain.BankStatement
	bankStatementEntry map[int]domain.BankStatementEntry
	bankEntries        map[uuid.UUID]domain.BankEntry
	transactions       map[string]domain.ProviderTransaction
	rowErrors          []repository.CreateImportRowErrorParams
	statuses           []repository.UpdateImportStatusParams
}

func newFakeProcessorStore() *fakeProcessorStore {
	return &fakeProcessorStore{
		transactions:       make(map[string]domain.ProviderTransaction),
		bankStatementEntry: make(map[int]domain.BankStatementEntry),
		bankEntries:        make(map[uuid.UUID]domain.BankEntry),
	}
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

func (s *fakeProcessorStore) GetBankAccount(context.Context, repository.Tenant, uuid.UUID) (domain.BankAccount, error) {
	return s.bankAccount, nil
}

func (s *fakeProcessorStore) GetBankStatementByImport(context.Context, repository.Tenant, uuid.UUID) (domain.BankStatement, error) {
	return s.bankStatement, nil
}

func (s *fakeProcessorStore) CreateBankStatementIfAbsent(_ context.Context, params repository.CreateBankStatementParams) (domain.BankStatement, bool, error) {
	if s.bankStatement.ID != uuid.Nil {
		return s.bankStatement, false, nil
	}
	s.bankStatement = domain.BankStatement{
		ID:             uuid.New(),
		OrganizationID: params.Tenant.OrganizationID(),
		BankAccountID:  params.BankAccountID,
		StatementRef:   params.StatementRef,
		PeriodStart:    params.PeriodStart,
		PeriodEnd:      params.PeriodEnd,
		Checksum:       params.Checksum,
		RawSourceID:    params.RawSourceID,
		ImportBatchID:  params.ImportBatchID,
		Status:         params.Status,
	}
	return s.bankStatement, true, nil
}

func (s *fakeProcessorStore) UpdateBankStatementStatus(_ context.Context, _ repository.Tenant, _ uuid.UUID, status domain.ImportStatus) (domain.BankStatement, error) {
	s.bankStatement.Status = status
	return s.bankStatement, nil
}

func (s *fakeProcessorStore) CheckBankStatementBalances(_ context.Context, _ repository.Tenant, _ uuid.UUID) (*domain.ExceptionCase, error) {
	return nil, nil
}

func (s *fakeProcessorStore) CreateBankStatementEntryIfAbsent(_ context.Context, params repository.CreateBankStatementEntryParams) (domain.BankStatementEntry, bool, error) {
	if entry, ok := s.bankStatementEntry[params.RowNumber]; ok {
		return entry, false, nil
	}
	entry := domain.BankStatementEntry{
		ID:              uuid.New(),
		OrganizationID:  params.Tenant.OrganizationID(),
		BankStatementID: params.BankStatementID,
		RowNumber:       params.RowNumber,
		ValueDate:       params.ValueDate,
		BookingDate:     params.BookingDate,
		EffectiveDate:   params.EffectiveDate,
		Direction:       params.Direction,
		AmountMinor:     params.AmountMinor,
		Currency:        params.Currency,
		Reference:       params.Reference,
		Description:     params.Description,
		BalanceMinor:    params.BalanceMinor,
		RowHash:         params.RowHash,
		RawSourceID:     params.RawSourceID,
		ImportBatchID:   params.ImportBatchID,
		RawRowID:        params.RawRowID,
		Status:          params.Status,
	}
	s.bankStatementEntry[params.RowNumber] = entry
	return entry, true, nil
}

func (s *fakeProcessorStore) CreateBankEntryIfAbsent(_ context.Context, params repository.CreateBankEntryParams) (domain.BankEntry, bool, error) {
	key := uuid.Nil
	if params.StatementEntryID != nil {
		key = *params.StatementEntryID
	}
	if entry, ok := s.bankEntries[key]; ok {
		return entry, false, nil
	}
	entry := domain.BankEntry{
		ID:               uuid.New(),
		OrganizationID:   params.Tenant.OrganizationID(),
		BankAccountID:    params.BankAccountID,
		StatementEntryID: params.StatementEntryID,
		EntryType:        params.EntryType,
		Direction:        params.Direction,
		AmountMinor:      params.AmountMinor,
		Currency:         params.Currency,
		EffectiveDate:    params.EffectiveDate,
		Reference:        params.Reference,
		RawSourceID:      params.RawSourceID,
		ImportBatchID:    params.ImportBatchID,
		RawRowID:         params.RawRowID,
		Provenance:       params.Provenance,
		Status:           params.Status,
	}
	s.bankEntries[key] = entry
	return entry, true, nil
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

func TestProcessBankStatement(t *testing.T) {
	store := newFakeProcessorStore()
	rawSourceID := uuid.New()
	bankAccountID := uuid.New()
	store.batch = domain.ImportBatch{
		ID:             uuid.New(),
		OrganizationID: uuid.New(),
		SourceType:     domain.ImportSourceTypeBankStatement,
		BankAccountID:  &bankAccountID,
		Filename:       "statement.csv",
		Checksum:       "",
		Status:         domain.ImportStatusReceived,
		RawSourceID:    rawSourceID,
	}
	store.rawSource = domain.RawSource{ID: rawSourceID, StorageURI: "s3://bucket/key"}
	store.bankAccount = domain.BankAccount{ID: bankAccountID, Status: domain.BankAccountStatusActive}
	storage := &fakeProcessorStorage{content: validBankCSV +
		"2026-12-12,,BAD,BAD-1,0,in,,IDR\n"}
	processor := NewProcessor(store, storage, 100)
	tenant, _ := repository.NewTenant(store.batch.OrganizationID)

	if err := processor.ProcessImport(context.Background(), tenant, store.batch.ID); err != nil {
		t.Fatalf("ProcessImport() error = %v", err)
	}
	if store.batch.Status != domain.ImportStatusCompletedWithErrors {
		t.Errorf("status = %q, want completed_with_errors", store.batch.Status)
	}
	if store.batch.TotalRows != 3 || store.batch.ValidRows != 2 || store.batch.InvalidRows != 1 {
		t.Errorf("counters = total %d valid %d invalid %d", store.batch.TotalRows, store.batch.ValidRows, store.batch.InvalidRows)
	}
	if len(store.bankStatementEntry) != 2 || len(store.bankEntries) != 2 {
		t.Fatalf("entries = %d bank entries = %d, want 2/2", len(store.bankStatementEntry), len(store.bankEntries))
	}
	if store.bankStatement.Status != domain.ImportStatusCompletedWithErrors {
		t.Errorf("statement status = %q", store.bankStatement.Status)
	}
	var credit, debit bool
	for _, entry := range store.bankEntries {
		if entry.EntryType == domain.BankEntryTypeCredit {
			credit = true
		}
		if entry.EntryType == domain.BankEntryTypeAdjustmentDebit {
			debit = true
		}
		if len(entry.Provenance) == 0 || entry.RawSourceID == nil || entry.ImportBatchID == nil || entry.RawRowID == nil {
			t.Errorf("entry provenance incomplete: %+v", entry)
		}
	}
	if !credit || !debit {
		t.Errorf("entry types credit=%v debit=%v", credit, debit)
	}
	if len(store.rowErrors) != 1 || store.rowErrors[0].ErrorCode != "INVALID_AMOUNT" {
		t.Errorf("row errors = %+v", store.rowErrors)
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
