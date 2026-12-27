package bank

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	account domain.BankAccount
	totals  []repository.BankEntryTotal
	entries []domain.BankEntry
	entry   domain.BankEntry
	err     error

	lastList repository.ListBankEntriesParams
}

func (f *fakeStore) GetBankAccount(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.BankAccount, error) {
	return f.account, f.err
}
func (f *fakeStore) ListBankEntries(_ context.Context, params repository.ListBankEntriesParams) ([]domain.BankEntry, error) {
	f.lastList = params
	return f.entries, f.err
}
func (f *fakeStore) GetBankEntry(_ context.Context, _ repository.Tenant, _ uuid.UUID) (domain.BankEntry, error) {
	return f.entry, f.err
}
func (f *fakeStore) SumBankEntriesByType(_ context.Context, _ repository.Tenant, _ uuid.UUID, _, _ time.Time) ([]repository.BankEntryTotal, error) {
	return f.totals, f.err
}
func (f *fakeStore) ClassifyBankEntry(_ context.Context, _ repository.ClassifyBankEntryParams) (domain.BankEntry, error) {
	return f.entry, f.err
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func TestNetBankCredit(t *testing.T) {
	bankAccountID := uuid.New()
	store := &fakeStore{
		account: domain.BankAccount{ID: bankAccountID, Currency: "IDR"},
		totals: []repository.BankEntryTotal{
			{EntryType: domain.BankEntryTypeCredit, Direction: domain.BankDirectionIn, Total: 1_000_000},
			{EntryType: domain.BankEntryTypeFeeDebit, Direction: domain.BankDirectionOut, Total: 5_000},
			{EntryType: domain.BankEntryTypeReturnDebit, Direction: domain.BankDirectionOut, Total: 100_000},
			{EntryType: domain.BankEntryTypeAdjustmentCredit, Direction: domain.BankDirectionIn, Total: 10_000},
			{EntryType: domain.BankEntryTypeAdjustmentDebit, Direction: domain.BankDirectionOut, Total: 2_000},
		},
	}
	service := NewService(store)
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	summary, err := service.NetBankCredit(context.Background(), testTenant(t), bankAccountID, from, to)
	if err != nil {
		t.Fatalf("NetBankCredit() error = %v", err)
	}
	if summary.NetBankCreditMinor != 903_000 {
		t.Errorf("net = %d, want 903000", summary.NetBankCreditMinor)
	}
	if summary.Currency != "IDR" || summary.BankCreditMinor != 1_000_000 {
		t.Errorf("summary = %+v", summary)
	}
}

func TestNetBankCreditValidatesRange(t *testing.T) {
	service := NewService(&fakeStore{})
	from := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := service.NetBankCredit(context.Background(), testTenant(t), uuid.New(), from, to); err == nil {
		t.Error("NetBankCredit(reversed range) error = nil, want validation error")
	}
}
