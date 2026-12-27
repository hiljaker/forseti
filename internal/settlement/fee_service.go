package settlement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

// ApplyFeeAtSettlement mencatat fee provider ketika transaksi mencapai
// settlement. Idempotent lewat source key. Provider tanpa fee schedule atau
// dengan timing at_payout tidak menghasilkan entry.
func (s *Service) ApplyFeeAtSettlement(ctx context.Context, tenant repository.Tenant, providerAccountID, providerTransactionID uuid.UUID, grossMinor int64, currency string, occurredAt time.Time) error {
	return s.applyFee(ctx, tenant, feeApplication{
		providerAccountID:     providerAccountID,
		providerTransactionID: &providerTransactionID,
		sourceRef:             providerTransactionID.String(),
		grossMinor:            grossMinor,
		currency:              currency,
		occurredAt:            occurredAt,
		timing:                domain.FeeTimingAtSettlement,
	})
}

// ApplyFeeAtPayout mencatat fee provider ketika payout_debit dicatat. Caller
// payout (T9.1) wajib menyediakan gross payment yang mendasari payout.
func (s *Service) ApplyFeeAtPayout(ctx context.Context, tenant repository.Tenant, payout domain.FinancialEntry, grossMinor int64) error {
	if payout.EntryType != domain.FinancialEntryPayoutDebit || payout.Direction != domain.FinancialDirectionOut {
		return fmt.Errorf("%w: payout entry must be payout_debit out", ErrInvalidFeeInput)
	}
	return s.applyFee(ctx, tenant, feeApplication{
		providerAccountID:     payout.ProviderAccountID,
		providerTransactionID: payout.ProviderTransactionID,
		sourceRef:             payout.ID.String(),
		grossMinor:            grossMinor,
		currency:              payout.Currency,
		occurredAt:            payout.OccurredAt,
		timing:                domain.FeeTimingAtPayout,
		payoutEntryID:         &payout.ID,
	})
}

type feeApplication struct {
	providerAccountID     uuid.UUID
	providerTransactionID *uuid.UUID
	sourceRef             string
	grossMinor            int64
	currency              string
	occurredAt            time.Time
	timing                domain.FeeTiming
	payoutEntryID         *uuid.UUID
}

func (s *Service) applyFee(ctx context.Context, tenant repository.Tenant, input feeApplication) error {
	schedule, err := s.store.GetActiveFeeScheduleAtDate(ctx, tenant, input.providerAccountID, input.occurredAt)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if schedule.FeeTiming != input.timing {
		return nil
	}
	calculation, err := CalculateFee(schedule, input.grossMinor)
	if err != nil {
		return err
	}
	if calculation.FeeMinor == 0 {
		return nil
	}
	provenance, err := json.Marshal(map[string]any{
		"fee_schedule_id":      schedule.ID,
		"fee_schedule_version": schedule.Version,
		"fee_timing":           string(schedule.FeeTiming),
		"gross_minor":          calculation.GrossMinor,
		"percentage_fee_minor": calculation.PercentageFeeMinor,
		"fixed_fee_minor":      calculation.FixedFeeMinor,
		"payout_entry_id":      input.payoutEntryID,
	})
	if err != nil {
		return fmt.Errorf("marshal fee provenance: %w", err)
	}
	_, err = s.store.CreateFinancialEntryIfAbsent(ctx, repository.CreateFinancialEntryParams{
		Tenant:                tenant,
		ProviderAccountID:     input.providerAccountID,
		ProviderTransactionID: input.providerTransactionID,
		EntryType:             domain.FinancialEntryFeeDebit,
		Direction:             domain.FinancialDirectionOut,
		AmountMinor:           calculation.FeeMinor,
		Currency:              input.currency,
		OccurredAt:            input.occurredAt.UTC(),
		EffectiveDate:         effectiveDate(input.occurredAt),
		Source:                domain.FinancialEntrySourceProvider,
		Provenance:            provenance,
		Status:                domain.FinancialEntryStatusActive,
		SourceKey:             feeSourceKey(input.sourceRef, schedule.ID, domain.FinancialEntryFeeDebit),
	})
	if err != nil {
		return err
	}

	taxes, err := CalculateTaxes(schedule, calculation.GrossMinor, calculation.FeeMinor)
	if err != nil {
		return err
	}
	for _, tax := range []struct {
		kind   string
		amount int64
	}{
		{kind: "vat_on_fee", amount: taxes.VATMinor},
		{kind: "withholding_tax", amount: taxes.PPhMinor},
	} {
		if tax.amount == 0 {
			continue
		}
		taxProvenance, err := json.Marshal(map[string]any{
			"fee_schedule_id":      schedule.ID,
			"fee_schedule_version": schedule.Version,
			"kind":                 tax.kind,
			"gross_minor":          calculation.GrossMinor,
			"fee_minor":            calculation.FeeMinor,
			"pph_basis_minor":      taxes.PPhBasisMinor,
		})
		if err != nil {
			return fmt.Errorf("marshal tax provenance: %w", err)
		}
		_, err = s.store.CreateFinancialEntryIfAbsent(ctx, repository.CreateFinancialEntryParams{
			Tenant:                tenant,
			ProviderAccountID:     input.providerAccountID,
			ProviderTransactionID: input.providerTransactionID,
			EntryType:             domain.FinancialEntryTaxDebit,
			Direction:             domain.FinancialDirectionOut,
			AmountMinor:           tax.amount,
			Currency:              input.currency,
			OccurredAt:            input.occurredAt.UTC(),
			EffectiveDate:         effectiveDate(input.occurredAt),
			Source:                domain.FinancialEntrySourceProvider,
			Provenance:            taxProvenance,
			Status:                domain.FinancialEntryStatusActive,
			SourceKey:             taxSourceKey(input.sourceRef, schedule.ID, tax.kind),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func taxSourceKey(sourceRef string, scheduleID uuid.UUID, kind string) string {
	return "tax:" + sourceRef + ":" + scheduleID.String() + ":" + kind
}

func feeSourceKey(sourceRef string, scheduleID uuid.UUID, entryType domain.FinancialEntryType) string {
	return "fee:" + sourceRef + ":" + scheduleID.String() + ":" + string(entryType)
}
