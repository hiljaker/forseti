package settlement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var (
	ErrBatchNetMismatch  = errors.New("settlement: batch net does not match components")
	ErrBatchLineMismatch = errors.New("settlement: batch lines do not match totals")
)

type BatchLineInput struct {
	FinancialEntryID uuid.UUID
	AmountMinor      int64
	Type             domain.SettlementLineType
	Direction        domain.FinancialDirection
}

type CreateBatchInput struct {
	ProviderAccountID uuid.UUID
	BatchRef          string
	PeriodStart       time.Time
	PeriodEnd         time.Time
	Currency          string
	GrossMinor        int64
	FeeMinor          int64
	TaxMinor          int64
	NetMinor          int64
	CarryForwardMinor int64
	OccurredAt        time.Time
	Lines             []BatchLineInput
}

func (s *Service) CreateBatch(ctx context.Context, tenant repository.Tenant, audit repository.AuditInfo, input CreateBatchInput) (repository.CreateSettlementBatchResult, error) {
	if input.GrossMinor <= 0 || input.FeeMinor < 0 || input.TaxMinor < 0 || len(input.Lines) == 0 {
		return repository.CreateSettlementBatchResult{}, fmt.Errorf("%w: invalid batch amounts or empty lines", ErrInvalidFeeInput)
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(currency) != 3 || input.ProviderAccountID == uuid.Nil {
		return repository.CreateSettlementBatchResult{}, fmt.Errorf("%w: invalid provider or currency", ErrInvalidFeeInput)
	}

	lineGross := int64(0)
	lineFee := int64(0)
	lineTax := int64(0)
	for _, line := range input.Lines {
		switch line.Type {
		case domain.SettlementLinePaymentCredit:
			lineGross += line.AmountMinor
		case domain.SettlementLineFeeDebit:
			lineFee += line.AmountMinor
		case domain.SettlementLineTaxDebit:
			lineTax += line.AmountMinor
		}
	}
	if lineGross != input.GrossMinor || lineFee != input.FeeMinor || lineTax != input.TaxMinor {
		return repository.CreateSettlementBatchResult{}, fmt.Errorf("%w: header/lines gross=%d/%d fee=%d/%d tax=%d/%d", ErrBatchLineMismatch, input.GrossMinor, lineGross, input.FeeMinor, lineFee, input.TaxMinor, lineTax)
	}

	computedNet, err := checkedSub(input.GrossMinor, input.FeeMinor)
	if err != nil {
		return repository.CreateSettlementBatchResult{}, err
	}
	computedNet, err = checkedSub(computedNet, input.TaxMinor)
	if err != nil {
		return repository.CreateSettlementBatchResult{}, err
	}
	var rounding *repository.SettlementBatchRounding
	roundingAmount, roundingDirection, applied, err := RoundingAdjustmentFor(computedNet, input.NetMinor)
	if err != nil {
		return repository.CreateSettlementBatchResult{}, err
	}
	if applied {
		if roundingAmount > 1 {
			return repository.CreateSettlementBatchResult{}, ErrBatchNetMismatch
		}
		rounding = &repository.SettlementBatchRounding{AmountMinor: roundingAmount, Direction: roundingDirection}
	}

	var discrepancy *repository.SettlementBatchDiscrepancy
	schedule, err := s.store.GetActiveFeeScheduleAtDate(ctx, tenant, input.ProviderAccountID, input.OccurredAt)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		// Tanpa fee schedule tidak ada expected fee untuk dibandingkan.
	case err != nil:
		return repository.CreateSettlementBatchResult{}, err
	default:
		expected, err := CalculateFee(schedule, input.GrossMinor)
		if err != nil {
			return repository.CreateSettlementBatchResult{}, err
		}
		variance, outside, err := FeeVariance(expected.FeeMinor, input.FeeMinor, schedule.FeeToleranceMinor)
		if err != nil {
			return repository.CreateSettlementBatchResult{}, err
		}
		if outside {
			evidence, err := json.Marshal(map[string]any{
				"expected_fee_minor":   expected.FeeMinor,
				"actual_fee_minor":     input.FeeMinor,
				"variance_minor":       variance,
				"tolerance_minor":      schedule.FeeToleranceMinor,
				"fee_schedule_id":      schedule.ID,
				"fee_schedule_version": schedule.Version,
			})
			if err != nil {
				return repository.CreateSettlementBatchResult{}, err
			}
			absolute := variance
			if absolute < 0 {
				absolute = -absolute
			}
			discrepancy = &repository.SettlementBatchDiscrepancy{
				ExpectedFeeMinor: expected.FeeMinor,
				ActualFeeMinor:   input.FeeMinor,
				VarianceMinor:    absolute,
				ToleranceMinor:   schedule.FeeToleranceMinor,
				Evidence:         evidence,
			}
		}
	}

	var reserveHold *repository.SettlementReserveHold
	policy, err := s.store.GetReservePolicyAtDate(ctx, tenant, input.ProviderAccountID, input.OccurredAt)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		// Tanpa reserve policy tidak ada hold.
	case err != nil:
		return repository.CreateSettlementBatchResult{}, err
	default:
		calculation, err := CalculateReserveHold(policy, input.GrossMinor, input.NetMinor)
		if err != nil {
			return repository.CreateSettlementBatchResult{}, err
		}
		if calculation.HoldMinor > 0 {
			eligible, err := ReserveReleaseEligibleDate(input.OccurredAt, policy.ReleaseDelayDays)
			if err != nil {
				return repository.CreateSettlementBatchResult{}, err
			}
			reserveHold = &repository.SettlementReserveHold{
				ReservePolicyID:   policy.ID,
				PolicyVersion:     policy.Version,
				Basis:             calculation.Basis,
				BasisMinor:        calculation.BasisMinor,
				Rate:              calculation.Rate,
				AmountMinor:       calculation.HoldMinor,
				ReleaseEligibleAt: eligible,
			}
		}
	}

	lines := make([]repository.SettlementLineInput, 0, len(input.Lines))
	for _, line := range input.Lines {
		lines = append(lines, repository.SettlementLineInput{
			FinancialEntryID: line.FinancialEntryID,
			AmountMinor:      line.AmountMinor,
			Type:             line.Type,
			Direction:        line.Direction,
		})
	}
	return s.store.CreateSettlementBatch(ctx, repository.CreateSettlementBatchParams{
		Tenant:            tenant,
		ProviderAccountID: input.ProviderAccountID,
		BatchRef:          strings.TrimSpace(input.BatchRef),
		PeriodStart:       dateOnly(input.PeriodStart),
		PeriodEnd:         dateOnly(input.PeriodEnd),
		Currency:          currency,
		GrossMinor:        input.GrossMinor,
		FeeMinor:          input.FeeMinor,
		TaxMinor:          input.TaxMinor,
		NetMinor:          input.NetMinor,
		CarryForwardMinor: input.CarryForwardMinor,
		OccurredAt:        input.OccurredAt.UTC(),
		Lines:             lines,
		Discrepancy:       discrepancy,
		Rounding:          rounding,
		ReserveHold:       reserveHold,
		Audit:             audit,
	})
}

// VerifyBatch memastikan total line konsisten dengan header batch. Dipakai
// matching run layer settlement sebelum menyatakan batch matchable.
func (s *Service) VerifyBatch(ctx context.Context, tenant repository.Tenant, batchID uuid.UUID) (domain.SettlementBatchDetail, error) {
	detail, err := s.store.GetSettlementBatch(ctx, tenant, batchID)
	if err != nil {
		return domain.SettlementBatchDetail{}, err
	}
	totals, err := s.store.SumSettlementLinesByType(ctx, tenant, batchID)
	if err != nil {
		return domain.SettlementBatchDetail{}, err
	}
	gross := totals[domain.SettlementLinePaymentCredit]
	fee := totals[domain.SettlementLineFeeDebit]
	tax := totals[domain.SettlementLineTaxDebit]
	net := gross - fee - tax
	for _, line := range detail.Lines {
		switch line.Type {
		case domain.SettlementLineAdjustment, domain.SettlementLineRoundingAdjustment:
			if line.Direction == domain.FinancialDirectionIn {
				net += line.AmountMinor
			} else {
				net -= line.AmountMinor
			}
		}
	}
	if gross != detail.Batch.GrossMinor || fee != detail.Batch.FeeMinor || tax != detail.Batch.TaxMinor || net != detail.Batch.NetMinor {
		return domain.SettlementBatchDetail{}, fmt.Errorf("%w: gross=%d fee=%d tax=%d net=%d", ErrBatchLineMismatch, gross, fee, tax, net)
	}
	return detail, nil
}
