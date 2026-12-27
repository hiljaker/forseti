package settlement

import (
	"errors"
	"math"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

func entry(organizationID uuid.UUID, currency string, entryType domain.FinancialEntryType, direction domain.FinancialDirection, amount int64) domain.FinancialEntry {
	return domain.FinancialEntry{
		OrganizationID: organizationID,
		EntryType:      entryType,
		Direction:      direction,
		AmountMinor:    amount,
		Currency:       currency,
		Status:         domain.FinancialEntryStatusActive,
	}
}

func TestCalculateNetGrossToNet(t *testing.T) {
	org := uuid.New()
	entries := []domain.FinancialEntry{
		entry(org, "IDR", domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000),
		entry(org, "IDR", domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 25_000),
		entry(org, "IDR", domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 2_750),
	}
	result, err := CalculateNet(entries)
	if err != nil {
		t.Fatalf("CalculateNet() error = %v", err)
	}
	if result.Net != 972_250 {
		t.Errorf("net = %d, want 972250", result.Net)
	}
	if result.PaymentCredits != 1_000_000 || result.Fees != 25_000 || result.Taxes != 2_750 {
		t.Errorf("result = %+v", result)
	}
}

func TestCalculateNetRefundChargebackRounding(t *testing.T) {
	org := uuid.New()
	entries := []domain.FinancialEntry{
		entry(org, "IDR", domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1_000_000),
		entry(org, "IDR", domain.FinancialEntryRefundDebit, domain.FinancialDirectionOut, 100_000),
		entry(org, "IDR", domain.FinancialEntryChargebackDebit, domain.FinancialDirectionOut, 50_000),
		entry(org, "IDR", domain.FinancialEntryChargebackReversalCredit, domain.FinancialDirectionIn, 50_000),
		entry(org, "IDR", domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 10_000),
		entry(org, "IDR", domain.FinancialEntryTaxDebit, domain.FinancialDirectionOut, 1_000),
		entry(org, "IDR", domain.FinancialEntryAdjustmentCredit, domain.FinancialDirectionIn, 5_000),
		entry(org, "IDR", domain.FinancialEntryAdjustmentDebit, domain.FinancialDirectionOut, 2_000),
		entry(org, "IDR", domain.FinancialEntryRoundingAdjustment, domain.FinancialDirectionIn, 500),
		entry(org, "IDR", domain.FinancialEntryRoundingAdjustment, domain.FinancialDirectionOut, 250),
		entry(org, "IDR", domain.FinancialEntryReserveHold, domain.FinancialDirectionOut, 50_000),
		entry(org, "IDR", domain.FinancialEntryPayoutDebit, domain.FinancialDirectionOut, 500_000),
	}
	result, err := CalculateNet(entries)
	if err != nil {
		t.Fatalf("CalculateNet() error = %v", err)
	}
	expected := int64(1_000_000 - 100_000 - 50_000 + 50_000 - 10_000 - 1_000 + 5_000 - 2_000 + 500 - 250)
	if result.Net != expected {
		t.Errorf("net = %d, want %d", result.Net, expected)
	}
	if result.Chargebacks != 50_000 || result.ChargebackReversals != 50_000 {
		t.Errorf("chargeback breakdown = %+v", result)
	}
}

func TestCalculateNetRejectsInvalidEntries(t *testing.T) {
	org := uuid.New()
	if _, err := CalculateNet([]domain.FinancialEntry{
		entry(org, "IDR", domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1000),
		entry(uuid.New(), "IDR", domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 100),
	}); !errors.Is(err, ErrMixedOrganization) {
		t.Errorf("mixed org error = %v, want ErrMixedOrganization", err)
	}
	if _, err := CalculateNet([]domain.FinancialEntry{
		entry(org, "IDR", domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1000),
		entry(org, "USD", domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 100),
	}); !errors.Is(err, ErrMixedCurrency) {
		t.Errorf("mixed currency error = %v, want ErrMixedCurrency", err)
	}
	if _, err := CalculateNet([]domain.FinancialEntry{
		entry(org, "IDR", domain.FinancialEntryPaymentCredit, domain.FinancialDirectionOut, 1000),
	}); !errors.Is(err, ErrInvalidEntry) {
		t.Errorf("invalid direction error = %v, want ErrInvalidEntry", err)
	}
	if _, err := CalculateNet([]domain.FinancialEntry{
		entry(org, "IDR", domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, math.MaxInt64),
		entry(org, "IDR", domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1),
	}); !errors.Is(err, ErrAmountOverflow) {
		t.Errorf("overflow error = %v, want ErrAmountOverflow", err)
	}
}

func TestCalculateNetIgnoresReversed(t *testing.T) {
	org := uuid.New()
	reversed := entry(org, "IDR", domain.FinancialEntryFeeDebit, domain.FinancialDirectionOut, 1000)
	reversed.Status = domain.FinancialEntryStatusReversed
	result, err := CalculateNet([]domain.FinancialEntry{
		entry(org, "IDR", domain.FinancialEntryPaymentCredit, domain.FinancialDirectionIn, 1000),
		reversed,
	})
	if err != nil {
		t.Fatalf("CalculateNet() error = %v", err)
	}
	if result.Net != 1000 {
		t.Errorf("net = %d, want 1000", result.Net)
	}
}
