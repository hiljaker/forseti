// Package settlement berisi perhitungan finansial murni.
package settlement

import (
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
)

var (
	ErrMixedOrganization = errors.New("settlement: mixed organizations")
	ErrMixedCurrency     = errors.New("settlement: mixed currencies")
	ErrInvalidEntry      = errors.New("settlement: invalid financial entry")
	ErrAmountOverflow    = errors.New("settlement: amount overflow")
)

type NetSettlement struct {
	PaymentCredits      int64
	Refunds             int64
	Chargebacks         int64
	ChargebackReversals int64
	Fees                int64
	Taxes               int64
	AdjustmentCredits   int64
	AdjustmentDebits    int64
	RoundingCredits     int64
	RoundingDebits      int64
	Net                 int64
}

// CalculateNet menerapkan formula net settlement Domain A.A.5. Hanya entry
// aktif yang dihitung; reserve dan payout tidak memengaruhi net settlement.
func CalculateNet(entries []domain.FinancialEntry) (NetSettlement, error) {
	var result NetSettlement
	var organizationID uuid.UUID
	var currency string
	first := true

	for _, entry := range entries {
		if entry.Status == domain.FinancialEntryStatusReversed {
			continue
		}
		if entry.AmountMinor <= 0 {
			return NetSettlement{}, fmt.Errorf("%w: amount must be positive", ErrInvalidEntry)
		}
		if !domain.FinancialEntryDirectionValid(entry.EntryType, entry.Direction) {
			return NetSettlement{}, fmt.Errorf("%w: direction %q invalid for %s", ErrInvalidEntry, entry.Direction, entry.EntryType)
		}
		if first {
			organizationID = entry.OrganizationID
			currency = entry.Currency
			first = false
		} else if entry.OrganizationID != organizationID {
			return NetSettlement{}, ErrMixedOrganization
		} else if entry.Currency != currency {
			return NetSettlement{}, ErrMixedCurrency
		}
		if !domain.FinancialEntryAffectsNetSettlement(entry.EntryType) {
			continue
		}

		var err error
		switch entry.EntryType {
		case domain.FinancialEntryPaymentCredit:
			result.PaymentCredits, err = checkedAdd(result.PaymentCredits, entry.AmountMinor)
		case domain.FinancialEntryRefundDebit:
			result.Refunds, err = checkedAdd(result.Refunds, entry.AmountMinor)
		case domain.FinancialEntryChargebackDebit:
			result.Chargebacks, err = checkedAdd(result.Chargebacks, entry.AmountMinor)
		case domain.FinancialEntryChargebackReversalCredit:
			result.ChargebackReversals, err = checkedAdd(result.ChargebackReversals, entry.AmountMinor)
		case domain.FinancialEntryFeeDebit:
			result.Fees, err = checkedAdd(result.Fees, entry.AmountMinor)
		case domain.FinancialEntryTaxDebit:
			result.Taxes, err = checkedAdd(result.Taxes, entry.AmountMinor)
		case domain.FinancialEntryAdjustmentCredit:
			result.AdjustmentCredits, err = checkedAdd(result.AdjustmentCredits, entry.AmountMinor)
		case domain.FinancialEntryAdjustmentDebit:
			result.AdjustmentDebits, err = checkedAdd(result.AdjustmentDebits, entry.AmountMinor)
		case domain.FinancialEntryRoundingAdjustment:
			if entry.Direction == domain.FinancialDirectionIn {
				result.RoundingCredits, err = checkedAdd(result.RoundingCredits, entry.AmountMinor)
			} else {
				result.RoundingDebits, err = checkedAdd(result.RoundingDebits, entry.AmountMinor)
			}
		default:
			return NetSettlement{}, fmt.Errorf("%w: unsupported type %s", ErrInvalidEntry, entry.EntryType)
		}
		if err != nil {
			return NetSettlement{}, err
		}
	}

	net := int64(0)
	for _, value := range []int64{
		result.PaymentCredits,
		result.ChargebackReversals,
		result.AdjustmentCredits,
		result.RoundingCredits,
	} {
		var err error
		net, err = checkedAdd(net, value)
		if err != nil {
			return NetSettlement{}, err
		}
	}
	for _, value := range []int64{
		result.Refunds,
		result.Chargebacks,
		result.Fees,
		result.Taxes,
		result.AdjustmentDebits,
		result.RoundingDebits,
	} {
		var err error
		net, err = checkedSub(net, value)
		if err != nil {
			return NetSettlement{}, err
		}
	}
	result.Net = net
	return result, nil
}

func checkedAdd(left, right int64) (int64, error) {
	if right > 0 && left > math.MaxInt64-right {
		return 0, ErrAmountOverflow
	}
	if right < 0 && left < math.MinInt64-right {
		return 0, ErrAmountOverflow
	}
	return left + right, nil
}

func checkedSub(left, right int64) (int64, error) {
	if right > 0 && left < math.MinInt64+right {
		return 0, ErrAmountOverflow
	}
	if right < 0 && left > math.MaxInt64+right {
		return 0, ErrAmountOverflow
	}
	return left - right, nil
}
