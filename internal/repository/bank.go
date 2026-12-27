package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type CreateBankStatementParams struct {
	Tenant        Tenant
	BankAccountID uuid.UUID
	StatementRef  string
	PeriodStart   time.Time
	PeriodEnd     time.Time
	Checksum      string
	RawSourceID   uuid.UUID
	ImportBatchID uuid.UUID
	Status        domain.ImportStatus
}

func (r *Repository) GetBankStatementByImport(ctx context.Context, tenant Tenant, importBatchID uuid.UUID) (domain.BankStatement, error) {
	row, err := r.queries.GetBankStatementByImport(ctx, sqlcgen.GetBankStatementByImportParams{
		OrganizationID: tenant.OrganizationID(),
		ImportBatchID:  importBatchID,
	})
	if err != nil {
		return domain.BankStatement{}, mapError(err)
	}
	return bankStatementFromRow(row), nil
}

func (r *Repository) GetBankStatement(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.BankStatement, error) {
	row, err := r.queries.GetBankStatement(ctx, sqlcgen.GetBankStatementParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.BankStatement{}, mapError(err)
	}
	return bankStatementFromRow(row), nil
}

func (r *Repository) GetBankStatementEntry(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.BankStatementEntry, error) {
	row, err := r.queries.GetBankStatementEntry(ctx, sqlcgen.GetBankStatementEntryParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.BankStatementEntry{}, mapError(err)
	}
	return bankStatementEntryFromRow(row), nil
}

func (r *Repository) ListBankStatementEntries(ctx context.Context, tenant Tenant, bankStatementID uuid.UUID) ([]domain.BankStatementEntry, error) {
	rows, err := r.queries.ListBankStatementEntries(ctx, sqlcgen.ListBankStatementEntriesParams{
		OrganizationID:  tenant.OrganizationID(),
		BankStatementID: bankStatementID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.BankStatementEntry, 0, len(rows))
	for _, row := range rows {
		items = append(items, bankStatementEntryFromRow(row))
	}
	return items, nil
}

func (r *Repository) ListBankEntriesByStatement(ctx context.Context, tenant Tenant, bankStatementID uuid.UUID) ([]domain.BankEntry, error) {
	rows, err := r.queries.ListBankEntriesByStatement(ctx, sqlcgen.ListBankEntriesByStatementParams{
		OrganizationID:  tenant.OrganizationID(),
		BankStatementID: bankStatementID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.BankEntry, 0, len(rows))
	for _, row := range rows {
		items = append(items, bankEntryFromRow(row))
	}
	return items, nil
}

func (r *Repository) CreateBankStatementIfAbsent(ctx context.Context, params CreateBankStatementParams) (domain.BankStatement, bool, error) {
	id, err := newID()
	if err != nil {
		return domain.BankStatement{}, false, err
	}
	status := params.Status
	if status == "" {
		status = domain.ImportStatusParsing
	}
	row, err := r.queries.CreateBankStatementIfAbsent(ctx, sqlcgen.CreateBankStatementIfAbsentParams{
		ID:             id,
		OrganizationID: params.Tenant.OrganizationID(),
		BankAccountID:  params.BankAccountID,
		StatementRef:   params.StatementRef,
		PeriodStart:    dateFromTime(params.PeriodStart),
		PeriodEnd:      dateFromTime(params.PeriodEnd),
		Checksum:       params.Checksum,
		RawSourceID:    params.RawSourceID,
		ImportBatchID:  params.ImportBatchID,
		Status:         string(status),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := r.GetBankStatementByImport(ctx, params.Tenant, params.ImportBatchID)
		if getErr != nil {
			return domain.BankStatement{}, false, getErr
		}
		return existing, false, nil
	}
	if err != nil {
		return domain.BankStatement{}, false, mapError(err)
	}
	return bankStatementFromRow(row), true, nil
}

func (r *Repository) UpdateBankStatementStatus(ctx context.Context, tenant Tenant, id uuid.UUID, status domain.ImportStatus) (domain.BankStatement, error) {
	row, err := r.queries.UpdateBankStatementStatus(ctx, sqlcgen.UpdateBankStatementStatusParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
		Status:         string(status),
	})
	if err != nil {
		return domain.BankStatement{}, mapError(err)
	}
	return bankStatementFromRow(row), nil
}

type CreateBankStatementEntryParams struct {
	Tenant          Tenant
	BankStatementID uuid.UUID
	RowNumber       int
	ValueDate       *time.Time
	BookingDate     *time.Time
	EffectiveDate   time.Time
	Direction       domain.BankDirection
	AmountMinor     int64
	Currency        string
	Reference       string
	Description     string
	BalanceMinor    *int64
	RowHash         string
	RawSourceID     uuid.UUID
	ImportBatchID   uuid.UUID
	RawRowID        string
	Status          string
}

func (r *Repository) CreateBankStatementEntryIfAbsent(ctx context.Context, params CreateBankStatementEntryParams) (domain.BankStatementEntry, bool, error) {
	id, err := newID()
	if err != nil {
		return domain.BankStatementEntry{}, false, err
	}
	status := params.Status
	if status == "" {
		status = "unmatched"
	}
	row, err := r.queries.CreateBankStatementEntryIfAbsent(ctx, sqlcgen.CreateBankStatementEntryIfAbsentParams{
		ID:              id,
		OrganizationID:  params.Tenant.OrganizationID(),
		BankStatementID: params.BankStatementID,
		RowNumber:       params.RowNumber,
		ValueDate:       nullableDate(params.ValueDate),
		BookingDate:     nullableDate(params.BookingDate),
		EffectiveDate:   dateFromTime(params.EffectiveDate),
		Direction:       string(params.Direction),
		AmountMinor:     params.AmountMinor,
		Currency:        params.Currency,
		Reference:       params.Reference,
		Description:     params.Description,
		BalanceMinor:    nullableInt8(params.BalanceMinor),
		RowHash:         params.RowHash,
		RawSourceID:     params.RawSourceID,
		ImportBatchID:   params.ImportBatchID,
		RawRowID:        params.RawRowID,
		Status:          status,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := r.GetBankStatementEntryByRow(ctx, params.Tenant, params.BankStatementID, params.RowNumber)
		if getErr != nil {
			return domain.BankStatementEntry{}, false, getErr
		}
		return existing, false, nil
	}
	if err != nil {
		return domain.BankStatementEntry{}, false, mapError(err)
	}
	return bankStatementEntryFromRow(row), true, nil
}

func (r *Repository) GetBankStatementEntryByRow(ctx context.Context, tenant Tenant, bankStatementID uuid.UUID, rowNumber int) (domain.BankStatementEntry, error) {
	row, err := r.queries.GetBankStatementEntryByRow(ctx, sqlcgen.GetBankStatementEntryByRowParams{
		OrganizationID:  tenant.OrganizationID(),
		BankStatementID: bankStatementID,
		RowNumber:       rowNumber,
	})
	if err != nil {
		return domain.BankStatementEntry{}, mapError(err)
	}
	return bankStatementEntryFromRow(row), nil
}

type CreateBankEntryParams struct {
	Tenant           Tenant
	BankAccountID    uuid.UUID
	StatementEntryID *uuid.UUID
	EntryType        domain.BankEntryType
	Direction        domain.BankDirection
	AmountMinor      int64
	Currency         string
	EffectiveDate    time.Time
	Reference        string
	RawSourceID      *uuid.UUID
	ImportBatchID    *uuid.UUID
	RawRowID         *string
	Provenance       json.RawMessage
	Status           string
}

func (r *Repository) CreateBankEntryIfAbsent(ctx context.Context, params CreateBankEntryParams) (domain.BankEntry, bool, error) {
	id, err := newID()
	if err != nil {
		return domain.BankEntry{}, false, err
	}
	status := params.Status
	if status == "" {
		status = "active"
	}
	provenance := params.Provenance
	if len(provenance) == 0 {
		provenance = json.RawMessage(`{}`)
	}
	row, err := r.queries.CreateBankEntryIfAbsent(ctx, sqlcgen.CreateBankEntryIfAbsentParams{
		ID:               id,
		OrganizationID:   params.Tenant.OrganizationID(),
		BankAccountID:    params.BankAccountID,
		StatementEntryID: nullableUUID(params.StatementEntryID),
		EntryType:        string(params.EntryType),
		Direction:        string(params.Direction),
		AmountMinor:      params.AmountMinor,
		Currency:         params.Currency,
		EffectiveDate:    dateFromTime(params.EffectiveDate),
		Reference:        params.Reference,
		RawSourceID:      nullableUUID(params.RawSourceID),
		ImportBatchID:    nullableUUID(params.ImportBatchID),
		RawRowID:         nullableTextPtr(params.RawRowID),
		Provenance:       provenance,
		Status:           status,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		if params.StatementEntryID == nil {
			return domain.BankEntry{}, false, fmt.Errorf("%w: manual bank entry already exists", ErrConflict)
		}
		existing, getErr := r.GetBankEntryByStatementEntry(ctx, params.Tenant, *params.StatementEntryID)
		if getErr != nil {
			return domain.BankEntry{}, false, getErr
		}
		return existing, false, nil
	}
	if err != nil {
		return domain.BankEntry{}, false, mapError(err)
	}
	return bankEntryFromRow(row), true, nil
}

func (r *Repository) GetBankEntryByStatementEntry(ctx context.Context, tenant Tenant, statementEntryID uuid.UUID) (domain.BankEntry, error) {
	row, err := r.queries.GetBankEntryByStatementEntry(ctx, sqlcgen.GetBankEntryByStatementEntryParams{
		OrganizationID:   tenant.OrganizationID(),
		StatementEntryID: nullableUUID(&statementEntryID),
	})
	if err != nil {
		return domain.BankEntry{}, mapError(err)
	}
	return bankEntryFromRow(row), nil
}

func (r *Repository) GetBankEntry(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.BankEntry, error) {
	row, err := r.queries.GetBankEntry(ctx, sqlcgen.GetBankEntryParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.BankEntry{}, mapError(err)
	}
	return bankEntryFromRow(row), nil
}

func (r *Repository) GetPayoutCarryForwardBalance(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, currency string) (int64, error) {
	return r.payoutCarryForwardBalance(ctx, r.queries, tenant, providerAccountID, strings.ToUpper(strings.TrimSpace(currency)))
}

type ListBankEntriesParams struct {
	Tenant        Tenant
	BankAccountID *uuid.UUID
	EntryType     *domain.BankEntryType
	Status        *string
	From          *time.Time
	To            *time.Time
	Limit         int
}

func (r *Repository) ListBankEntries(ctx context.Context, params ListBankEntriesParams) ([]domain.BankEntry, error) {
	limit := params.Limit
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	var entryType *string
	if params.EntryType != nil {
		value := string(*params.EntryType)
		entryType = &value
	}
	rows, err := r.queries.ListBankEntries(ctx, sqlcgen.ListBankEntriesParams{
		OrganizationID: params.Tenant.OrganizationID(),
		BankAccountID:  nullableUUID(params.BankAccountID),
		EntryType:      nullableTextPtr(entryType),
		Status:         nullableTextPtr(params.Status),
		FromDate:       nullableDate(params.From),
		ToDate:         nullableDate(params.To),
		Limit:          int32FromInt(limit),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.BankEntry, 0, len(rows))
	for _, row := range rows {
		items = append(items, bankEntryFromRow(row))
	}
	return items, nil
}

type BankEntryTotal struct {
	EntryType domain.BankEntryType
	Direction domain.BankDirection
	Total     int64
}

func (r *Repository) SumBankEntriesByType(ctx context.Context, tenant Tenant, bankAccountID uuid.UUID, from, to time.Time) ([]BankEntryTotal, error) {
	rows, err := r.queries.SumBankEntriesByType(ctx, sqlcgen.SumBankEntriesByTypeParams{
		OrganizationID:  tenant.OrganizationID(),
		BankAccountID:   bankAccountID,
		EffectiveDate:   dateFromTime(from),
		EffectiveDate_2: dateFromTime(to),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]BankEntryTotal, 0, len(rows))
	for _, row := range rows {
		items = append(items, BankEntryTotal{
			EntryType: domain.BankEntryType(row.EntryType),
			Direction: domain.BankDirection(row.Direction),
			Total:     row.Total,
		})
	}
	return items, nil
}

func bankStatementFromRow(row sqlcgen.BankStatement) domain.BankStatement {
	return domain.BankStatement{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		BankAccountID:  row.BankAccountID,
		StatementRef:   row.StatementRef,
		PeriodStart:    row.PeriodStart.Time.UTC(),
		PeriodEnd:      row.PeriodEnd.Time.UTC(),
		Checksum:       row.Checksum,
		RawSourceID:    row.RawSourceID,
		ImportBatchID:  row.ImportBatchID,
		Status:         domain.ImportStatus(row.Status),
		ImportedAt:     row.ImportedAt.Time.UTC(),
	}
}

func bankStatementEntryFromRow(row sqlcgen.BankStatementEntry) domain.BankStatementEntry {
	return domain.BankStatementEntry{
		ID:              row.ID,
		OrganizationID:  row.OrganizationID,
		BankStatementID: row.BankStatementID,
		RowNumber:       int(row.RowNumber),
		ValueDate:       datePtr(row.ValueDate),
		BookingDate:     datePtr(row.BookingDate),
		EffectiveDate:   row.EffectiveDate.Time.UTC(),
		Direction:       domain.BankDirection(row.Direction),
		AmountMinor:     row.AmountMinor,
		Currency:        row.Currency,
		Reference:       row.Reference,
		Description:     row.Description,
		BalanceMinor:    int64Ptr(row.BalanceMinor),
		RowHash:         row.RowHash,
		RawSourceID:     row.RawSourceID,
		ImportBatchID:   row.ImportBatchID,
		RawRowID:        row.RawRowID,
		Status:          row.Status,
	}
}

func bankEntryFromRow(row sqlcgen.BankEntry) domain.BankEntry {
	return domain.BankEntry{
		ID:               row.ID,
		OrganizationID:   row.OrganizationID,
		BankAccountID:    row.BankAccountID,
		StatementEntryID: uuidPtr(row.StatementEntryID),
		EntryType:        domain.BankEntryType(row.EntryType),
		Direction:        domain.BankDirection(row.Direction),
		AmountMinor:      row.AmountMinor,
		Currency:         row.Currency,
		EffectiveDate:    row.EffectiveDate.Time.UTC(),
		Reference:        row.Reference,
		RawSourceID:      uuidPtr(row.RawSourceID),
		ImportBatchID:    uuidPtr(row.ImportBatchID),
		RawRowID:         textPtr(row.RawRowID),
		Provenance:       json.RawMessage(row.Provenance),
		Status:           row.Status,
		CreatedAt:        row.CreatedAt.Time.UTC(),
	}
}

func nullableInt8(value *int64) pgtype.Int8 {
	if value == nil {
		return pgtype.Int8{}
	}
	return pgtype.Int8{Int64: *value, Valid: true}
}

func nullableTextPtr(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func int64Ptr(value pgtype.Int8) *int64 {
	if !value.Valid {
		return nil
	}
	parsed := value.Int64
	return &parsed
}

func datePtr(value pgtype.Date) *time.Time {
	if !value.Valid {
		return nil
	}
	parsed := value.Time.UTC()
	return &parsed
}
