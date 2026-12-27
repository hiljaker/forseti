package settlement

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type Store interface {
	CreateFinancialEntry(ctx context.Context, params repository.CreateFinancialEntryParams) (domain.FinancialEntry, error)
	CreateFinancialEntryIfAbsent(ctx context.Context, params repository.CreateFinancialEntryParams) (domain.FinancialEntry, error)
	GetFinancialEntryBySourceKey(ctx context.Context, tenant repository.Tenant, sourceKey string) (domain.FinancialEntry, error)
	ListFinancialEntriesByRange(ctx context.Context, tenant repository.Tenant, currency string, from, to time.Time) ([]domain.FinancialEntry, error)
	GetActiveFeeScheduleAtDate(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, date time.Time) (domain.FeeSchedule, error)
	GetReservePolicyAtDate(ctx context.Context, tenant repository.Tenant, providerAccountID uuid.UUID, date time.Time) (domain.ReservePolicy, error)
	CreateSettlementBatch(ctx context.Context, params repository.CreateSettlementBatchParams) (repository.CreateSettlementBatchResult, error)
	GetSettlementBatch(ctx context.Context, tenant repository.Tenant, id uuid.UUID) (domain.SettlementBatchDetail, error)
	ListSettlementBatches(ctx context.Context, params repository.ListSettlementBatchesParams) ([]domain.SettlementBatch, error)
	SumSettlementLinesByType(ctx context.Context, tenant repository.Tenant, batchID uuid.UUID) (map[domain.SettlementLineType]int64, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

type RecordInput struct {
	ProviderAccountID     uuid.UUID
	ProviderTransactionID *uuid.UUID
	ModificationID        *uuid.UUID
	EntryType             domain.FinancialEntryType
	Direction             domain.FinancialDirection
	AmountMinor           int64
	Currency              string
	OccurredAt            time.Time
	EffectiveDate         *time.Time
	Source                domain.FinancialEntrySource
	Provenance            json.RawMessage
	SourceKey             string
}

func (s *Service) Record(ctx context.Context, tenant repository.Tenant, input RecordInput) (domain.FinancialEntry, error) {
	fields := make([]string, 0, 4)
	if input.ProviderAccountID == uuid.Nil {
		fields = append(fields, "provider_account_id")
	}
	if input.AmountMinor <= 0 {
		fields = append(fields, "amount_minor")
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(currency) != 3 {
		fields = append(fields, "currency")
	}
	if !domain.FinancialEntryDirectionValid(input.EntryType, input.Direction) {
		fields = append(fields, "entry_type/direction")
	}
	if input.OccurredAt.IsZero() {
		fields = append(fields, "occurred_at")
	}
	switch input.Source {
	case domain.FinancialEntrySourceProvider, domain.FinancialEntrySourceReport, domain.FinancialEntrySourceManual:
	default:
		fields = append(fields, "source")
	}
	sourceKey := strings.TrimSpace(input.SourceKey)
	if sourceKey == "" || len(sourceKey) > 200 {
		fields = append(fields, "source_key")
	}
	if len(input.Provenance) > 0 && !json.Valid(input.Provenance) {
		fields = append(fields, "provenance")
	}
	if len(fields) > 0 {
		return domain.FinancialEntry{}, fmt.Errorf("settlement: invalid input: %s", strings.Join(fields, ", "))
	}

	effectiveDate := effectiveDate(input.OccurredAt)
	if input.EffectiveDate != nil {
		effectiveDate = dateOnly(*input.EffectiveDate)
	}
	return s.store.CreateFinancialEntry(ctx, repository.CreateFinancialEntryParams{
		Tenant:                tenant,
		ProviderAccountID:     input.ProviderAccountID,
		ProviderTransactionID: input.ProviderTransactionID,
		ModificationID:        input.ModificationID,
		EntryType:             input.EntryType,
		Direction:             input.Direction,
		AmountMinor:           input.AmountMinor,
		Currency:              currency,
		OccurredAt:            input.OccurredAt.UTC(),
		EffectiveDate:         effectiveDate,
		Source:                input.Source,
		Provenance:            input.Provenance,
		Status:                domain.FinancialEntryStatusActive,
		SourceKey:             sourceKey,
	})
}

func (s *Service) ListRange(ctx context.Context, tenant repository.Tenant, currency string, from, to time.Time) ([]domain.FinancialEntry, error) {
	return s.store.ListFinancialEntriesByRange(ctx, tenant, strings.ToUpper(strings.TrimSpace(currency)), dateOnly(from), dateOnly(to))
}

func (s *Service) Net(ctx context.Context, tenant repository.Tenant, currency string, from, to time.Time) (NetSettlement, error) {
	entries, err := s.ListRange(ctx, tenant, currency, from, to)
	if err != nil {
		return NetSettlement{}, err
	}
	return CalculateNet(entries)
}

func effectiveDate(value time.Time) time.Time {
	jakarta := time.FixedZone("GMT+7", 7*60*60)
	local := value.In(jakarta)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}

func dateOnly(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	jakarta := time.FixedZone("GMT+7", 7*60*60)
	local := value.In(jakarta)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
}
