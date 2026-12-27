package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type CreateFinancialEntryParams struct {
	Tenant                Tenant
	ProviderAccountID     uuid.UUID
	ProviderTransactionID *uuid.UUID
	ModificationID        *uuid.UUID
	EntryType             domain.FinancialEntryType
	Direction             domain.FinancialDirection
	AmountMinor           int64
	Currency              string
	OccurredAt            time.Time
	EffectiveDate         time.Time
	Source                domain.FinancialEntrySource
	Provenance            json.RawMessage
	Status                domain.FinancialEntryStatus
	SourceKey             string
}

func (r *Repository) CreateFinancialEntry(ctx context.Context, params CreateFinancialEntryParams) (domain.FinancialEntry, error) {
	id, err := newID()
	if err != nil {
		return domain.FinancialEntry{}, err
	}
	return r.createFinancialEntry(ctx, r.queries, id, params, false)
}

func (r *Repository) CreateFinancialEntryIfAbsent(ctx context.Context, params CreateFinancialEntryParams) (domain.FinancialEntry, error) {
	id, err := newID()
	if err != nil {
		return domain.FinancialEntry{}, err
	}
	return r.createFinancialEntry(ctx, r.queries, id, params, true)
}

func (r *Repository) createFinancialEntry(ctx context.Context, queries *sqlcgen.Queries, id uuid.UUID, params CreateFinancialEntryParams, allowExisting bool) (domain.FinancialEntry, error) {
	provenance := params.Provenance
	if len(provenance) == 0 {
		provenance = json.RawMessage(`{}`)
	}
	arg := sqlcgen.CreateFinancialEntryParams{
		ID:                    id,
		OrganizationID:        params.Tenant.OrganizationID(),
		ProviderAccountID:     params.ProviderAccountID,
		ProviderTransactionID: nullableUUID(params.ProviderTransactionID),
		ModificationID:        nullableUUID(params.ModificationID),
		EntryType:             string(params.EntryType),
		Direction:             string(params.Direction),
		AmountMinor:           params.AmountMinor,
		Currency:              params.Currency,
		OccurredAt:            timestamptz(params.OccurredAt),
		EffectiveDate:         dateFromTime(params.EffectiveDate),
		Source:                string(params.Source),
		Provenance:            provenance,
		Status:                string(params.Status),
		SourceKey:             params.SourceKey,
	}
	var row sqlcgen.FinancialEntry
	var err error
	if allowExisting {
		row, err = queries.CreateFinancialEntryIfAbsent(ctx, sqlcgen.CreateFinancialEntryIfAbsentParams(arg))
	} else {
		row, err = queries.CreateFinancialEntry(ctx, arg)
	}
	if allowExisting && errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := queries.GetFinancialEntryBySourceKey(ctx, sqlcgen.GetFinancialEntryBySourceKeyParams{
			OrganizationID: params.Tenant.OrganizationID(),
			SourceKey:      params.SourceKey,
		})
		if getErr != nil {
			return domain.FinancialEntry{}, mapError(getErr)
		}
		return financialEntryFromRow(existing), nil
	}
	if err != nil {
		return domain.FinancialEntry{}, mapError(err)
	}
	return financialEntryFromRow(row), nil
}

func (r *Repository) GetFinancialEntry(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.FinancialEntry, error) {
	row, err := r.queries.GetFinancialEntry(ctx, sqlcgen.GetFinancialEntryParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.FinancialEntry{}, mapError(err)
	}
	return financialEntryFromRow(row), nil
}

func (r *Repository) GetFinancialEntryBySourceKey(ctx context.Context, tenant Tenant, sourceKey string) (domain.FinancialEntry, error) {
	row, err := r.queries.GetFinancialEntryBySourceKey(ctx, sqlcgen.GetFinancialEntryBySourceKeyParams{
		OrganizationID: tenant.OrganizationID(),
		SourceKey:      sourceKey,
	})
	if err != nil {
		return domain.FinancialEntry{}, mapError(err)
	}
	return financialEntryFromRow(row), nil
}

func (r *Repository) ListFinancialEntriesByRange(ctx context.Context, tenant Tenant, currency string, from, to time.Time) ([]domain.FinancialEntry, error) {
	rows, err := r.queries.ListFinancialEntriesByRange(ctx, sqlcgen.ListFinancialEntriesByRangeParams{
		OrganizationID:  tenant.OrganizationID(),
		Currency:        currency,
		EffectiveDate:   dateFromTime(from),
		EffectiveDate_2: dateFromTime(to.AddDate(0, 0, 1)),
	})
	if err != nil {
		return nil, mapError(err)
	}
	entries := make([]domain.FinancialEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, financialEntryFromRow(row))
	}
	return entries, nil
}

// createPaymentCredit mencatat gross payment untuk allocation aktif di dalam
// transaksi database caller. Source key membuat pencatatan idempotent.
func (r *Repository) createPaymentCredit(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, allocation domain.Allocation, expected domain.ExpectedPayment, transaction domain.ProviderTransaction) error {
	sourceKey := "allocation:" + allocation.ID.String() + ":payment_credit"
	provenance, err := json.Marshal(map[string]any{
		"allocation_id":           allocation.ID,
		"match_group_id":          allocation.MatchGroupID,
		"expected_payment_id":     expected.ID,
		"provider_transaction_id": transaction.ID,
		"rule_id":                 allocation.RuleID,
		"rule_version":            allocation.RuleVersion,
	})
	if err != nil {
		return fmt.Errorf("marshal payment credit provenance: %w", err)
	}
	id, err := newID()
	if err != nil {
		return err
	}
	_, err = r.createFinancialEntry(ctx, queries, id, CreateFinancialEntryParams{
		Tenant:                tenant,
		ProviderAccountID:     transaction.ProviderAccountID,
		ProviderTransactionID: &transaction.ID,
		EntryType:             domain.FinancialEntryPaymentCredit,
		Direction:             domain.FinancialDirectionIn,
		AmountMinor:           allocation.AmountMinor,
		Currency:              transaction.Currency,
		OccurredAt:            transaction.OccurredAt,
		EffectiveDate:         effectiveDate(transaction.OccurredAt),
		Source:                domain.FinancialEntrySourceProvider,
		Provenance:            provenance,
		Status:                domain.FinancialEntryStatusActive,
		SourceKey:             sourceKey,
	}, true)
	return err
}

func effectiveDate(value time.Time) time.Time {
	jakarta := time.FixedZone("GMT+7", 7*60*60)
	local := value.In(jakarta)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

func financialEntryFromRow(row sqlcgen.FinancialEntry) domain.FinancialEntry {
	return domain.FinancialEntry{
		ID:                    row.ID,
		OrganizationID:        row.OrganizationID,
		ProviderAccountID:     row.ProviderAccountID,
		ProviderTransactionID: uuidPtr(row.ProviderTransactionID),
		ModificationID:        uuidPtr(row.ModificationID),
		EntryType:             domain.FinancialEntryType(row.EntryType),
		Direction:             domain.FinancialDirection(row.Direction),
		AmountMinor:           row.AmountMinor,
		Currency:              row.Currency,
		OccurredAt:            row.OccurredAt.Time.UTC(),
		EffectiveDate:         row.EffectiveDate.Time.UTC(),
		Source:                domain.FinancialEntrySource(row.Source),
		Provenance:            json.RawMessage(row.Provenance),
		Status:                domain.FinancialEntryStatus(row.Status),
		SourceKey:             row.SourceKey,
		CreatedAt:             row.CreatedAt.Time.UTC(),
	}
}
