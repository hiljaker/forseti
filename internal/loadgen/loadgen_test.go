package loadgen

import (
	"strings"
	"testing"
)

func TestOptionsValidate(t *testing.T) {
	if err := DefaultOptions().Validate(); err != nil {
		t.Fatalf("DefaultOptions().Validate() error = %v", err)
	}
	tests := []struct {
		name    string
		options Options
		wantErr string
	}{
		{name: "transactions above run limit", options: Options{ProviderAccounts: 1, TransactionsPerAccount: 5001, ExpectedPerAccount: 1, BankAccounts: 1, BankEntriesPerAccount: 1}, wantErr: "transactions_per_account"},
		{name: "expected above transactions", options: Options{ProviderAccounts: 1, TransactionsPerAccount: 10, ExpectedPerAccount: 11, BankAccounts: 1, BankEntriesPerAccount: 1}, wantErr: "expected_per_account"},
		{name: "bank entries above run limit", options: Options{ProviderAccounts: 1, TransactionsPerAccount: 10, ExpectedPerAccount: 1, BankAccounts: 1, BankEntriesPerAccount: 5001}, wantErr: "bank_entries_per_account"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.options.Validate()
			if err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("Validate() error = %v, want containing %q", err, test.wantErr)
			}
		})
	}
}

func TestDeterministicReferencesAreUniqueAndSynthetic(t *testing.T) {
	first := loadUUID("transaction", 0, 1)
	if first != loadUUID("transaction", 0, 1) {
		t.Error("loadUUID is not deterministic")
	}
	if first == loadUUID("transaction", 0, 2) || first == loadUUID("expected", 0, 1) {
		t.Error("loadUUID collides across rows/kinds")
	}
	ref := loadExpectedReference(0, 1)
	if ref != "LOAD-01-ORD-0001" || strings.Contains(ref, "@") {
		t.Errorf("reference = %q", ref)
	}
	if loadProviderCode(0) != "alpha" || loadProviderCode(1) != "beta" {
		t.Error("provider code sequence changed")
	}
	if !matchesTransaction(0, 0) || matchesTransaction(0, 1) {
		t.Error("match ratio changed")
	}
}

func TestDefaultCounts(t *testing.T) {
	options := DefaultOptions()
	if options.ProviderAccounts*options.TransactionsPerAccount != 100_000 {
		t.Errorf("provider transactions = %d, want 100000", options.ProviderAccounts*options.TransactionsPerAccount)
	}
	if options.ProviderAccounts*options.ExpectedPerAccount != 10_000 {
		t.Errorf("expected payments = %d, want 10000", options.ProviderAccounts*options.ExpectedPerAccount)
	}
	if options.BankAccounts*options.BankEntriesPerAccount != 10_000 {
		t.Errorf("bank entries = %d, want 10000", options.BankAccounts*options.BankEntriesPerAccount)
	}
}
