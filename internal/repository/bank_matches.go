package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type MatchingBankCredit struct {
	BankEntry    domain.BankEntry
	MatchedMinor int64
}

type MatchingPayoutEntry struct {
	FinancialEntry domain.FinancialEntry
	MatchedMinor   int64
	PayoutRef      string
}

func (r *Repository) ListBankCreditsForMatching(ctx context.Context, tenant Tenant, bankAccountID uuid.UUID, from, to time.Time) ([]MatchingBankCredit, error) {
	rows, err := r.queries.ListBankCreditsForMatching(ctx, sqlcgen.ListBankCreditsForMatchingParams{
		OrganizationID:  tenant.OrganizationID(),
		BankAccountID:   bankAccountID,
		EffectiveDate:   dateFromTime(from),
		EffectiveDate_2: dateFromTime(to),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]MatchingBankCredit, 0, len(rows))
	for _, row := range rows {
		items = append(items, MatchingBankCredit{
			BankEntry: domain.BankEntry{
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
			},
			MatchedMinor: row.MatchedMinor,
		})
	}
	return items, nil
}

func (r *Repository) ListPayoutDebitsForMatching(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, from, to time.Time) ([]MatchingPayoutEntry, error) {
	rows, err := r.queries.ListPayoutDebitsForMatching(ctx, sqlcgen.ListPayoutDebitsForMatchingParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		EffectiveDate:     dateFromTime(from),
		EffectiveDate_2:   dateFromTime(to),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]MatchingPayoutEntry, 0, len(rows))
	for _, row := range rows {
		entry := domain.FinancialEntry{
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
		items = append(items, MatchingPayoutEntry{
			FinancialEntry: entry,
			MatchedMinor:   row.MatchedMinor,
			PayoutRef:      provenanceString(entry.Provenance, "payout_ref"),
		})
	}
	return items, nil
}

type BankMatchAllocationInput struct {
	FinancialEntryID uuid.UUID
	AmountMinor      int64
	Evidence         json.RawMessage
}

type CreateBankMatchGroupParams struct {
	Tenant            Tenant
	RunID             uuid.UUID
	ProviderAccountID uuid.UUID
	BankEntryID       uuid.UUID
	RuleID            uuid.UUID
	RuleVersion       int
	Evidence          json.RawMessage
	Matches           []BankMatchAllocationInput
	Audit             AuditInfo
}

type CreateBankMatchGroupResult struct {
	Group   domain.MatchGroup
	Matches []domain.BankMatch
}

func (r *Repository) CreateBankMatchGroup(ctx context.Context, params CreateBankMatchGroupParams) (CreateBankMatchGroupResult, error) {
	if len(params.Matches) == 0 {
		return CreateBankMatchGroupResult{}, ErrOverAllocation
	}
	groupID, err := newID()
	if err != nil {
		return CreateBankMatchGroupResult{}, err
	}
	matches := append([]BankMatchAllocationInput(nil), params.Matches...)
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].FinancialEntryID.String() < matches[j].FinancialEntryID.String()
	})
	groupEvidence := params.Evidence
	if len(groupEvidence) == 0 {
		groupEvidence = json.RawMessage(`{}`)
	}

	var result CreateBankMatchGroupResult
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		bankRow, err := queries.LockBankEntry(ctx, sqlcgen.LockBankEntryParams{
			ID:             params.BankEntryID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		bankEntry := bankEntryFromRow(bankRow)
		if bankEntry.EntryType != domain.BankEntryTypeCredit || bankEntry.Direction != domain.BankDirectionIn || bankEntry.Status != "active" {
			return ErrOverAllocation
		}
		bankTotal, err := queries.SumActiveBankMatchesForBankEntry(ctx, sqlcgen.SumActiveBankMatchesForBankEntryParams{
			OrganizationID: params.Tenant.OrganizationID(),
			BankEntryID:    bankEntry.ID,
		})
		if err != nil {
			return mapError(err)
		}
		bankRemaining := bankEntry.AmountMinor - bankTotal
		if bankRemaining <= 0 {
			return ErrOverAllocation
		}

		var total int64
		matchPayoutID := make([]*uuid.UUID, 0, len(matches))
		for _, match := range matches {
			if match.AmountMinor <= 0 {
				return ErrOverAllocation
			}
			entryRow, err := queries.LockFinancialEntry(ctx, sqlcgen.LockFinancialEntryParams{
				ID:             match.FinancialEntryID,
				OrganizationID: params.Tenant.OrganizationID(),
			})
			if err != nil {
				return mapError(err)
			}
			entry := financialEntryFromRow(entryRow)
			if entry.EntryType != domain.FinancialEntryPayoutDebit ||
				entry.Direction != domain.FinancialDirectionOut ||
				entry.Status != domain.FinancialEntryStatusActive ||
				entry.ProviderAccountID != params.ProviderAccountID ||
				entry.Currency != bankEntry.Currency {
				return ErrOverAllocation
			}
			entryTotal, err := queries.SumActiveBankMatchesForFinancialEntry(ctx, sqlcgen.SumActiveBankMatchesForFinancialEntryParams{
				OrganizationID:   params.Tenant.OrganizationID(),
				FinancialEntryID: nullableUUID(&entry.ID),
			})
			if err != nil {
				return mapError(err)
			}
			if entryTotal+match.AmountMinor > entry.AmountMinor {
				return ErrOverAllocation
			}

			var payoutID *uuid.UUID
			payoutRow, err := queries.GetPayoutByFinancialEntry(ctx, sqlcgen.GetPayoutByFinancialEntryParams{
				OrganizationID:   params.Tenant.OrganizationID(),
				FinancialEntryID: entry.ID,
			})
			switch {
			case err == nil:
				lockedRow, err := queries.LockPayout(ctx, sqlcgen.LockPayoutParams{
					ID:             payoutRow.ID,
					OrganizationID: params.Tenant.OrganizationID(),
				})
				if err != nil {
					return mapError(err)
				}
				payout := payoutFromRow(lockedRow)
				if payout.Status == domain.PayoutStatusReturned ||
					payout.ProviderAccountID != params.ProviderAccountID ||
					payout.Currency != bankEntry.Currency {
					return ErrOverAllocation
				}
				payoutMatched, err := queries.SumActiveBankMatchesForPayout(ctx, sqlcgen.SumActiveBankMatchesForPayoutParams{
					OrganizationID: params.Tenant.OrganizationID(),
					PayoutID:       nullableUUID(&payout.ID),
				})
				if err != nil {
					return mapError(err)
				}
				legacyMatched, err := queries.SumActiveBankMatchesForFinancialEntry(ctx, sqlcgen.SumActiveBankMatchesForFinancialEntryParams{
					OrganizationID:   params.Tenant.OrganizationID(),
					FinancialEntryID: nullableUUID(&entry.ID),
				})
				if err != nil {
					return mapError(err)
				}
				if payoutMatched+legacyMatched+match.AmountMinor > payout.AmountMinor {
					return ErrOverAllocation
				}
				payoutID = &payout.ID
			case errors.Is(err, pgx.ErrNoRows):
				// Legacy match tanpa payout record tetap memakai financial entry.
			default:
				return mapError(err)
			}

			total += match.AmountMinor
			matchPayoutID = append(matchPayoutID, payoutID)
		}
		if total > bankRemaining {
			return ErrOverAllocation
		}

		newBankTotal := bankTotal + total
		status := domain.MatchGroupStatusPartiallyMatched
		if newBankTotal >= bankEntry.AmountMinor {
			status = domain.MatchGroupStatusMatched
		}
		groupRow, err := queries.CreateMatchGroup(ctx, sqlcgen.CreateMatchGroupParams{
			ID:             groupID,
			OrganizationID: params.Tenant.OrganizationID(),
			RunID:          params.RunID,
			Layer:          string(domain.RuleLayerBank),
			Status:         string(status),
			RuleVersion:    params.RuleVersion,
			Evidence:       groupEvidence,
		})
		if err != nil {
			return mapError(err)
		}
		group := matchGroupFromRow(groupRow)

		created := make([]domain.BankMatch, 0, len(matches))
		for index, match := range matches {
			id, err := newID()
			if err != nil {
				return err
			}
			evidence := match.Evidence
			if len(evidence) == 0 {
				evidence = groupEvidence
			}
			financialEntryID := &match.FinancialEntryID
			payoutID := matchPayoutID[index]
			if payoutID != nil {
				financialEntryID = nil
			}
			row, err := queries.CreateBankMatch(ctx, sqlcgen.CreateBankMatchParams{
				ID:               id,
				OrganizationID:   params.Tenant.OrganizationID(),
				BankEntryID:      bankEntry.ID,
				FinancialEntryID: nullableUUID(financialEntryID),
				PayoutID:         nullableUUID(payoutID),
				AmountMinor:      match.AmountMinor,
				RunID:            nullableUUID(&params.RunID),
				MatchGroupID:     nullableUUID(&groupID),
				RuleID:           nullableUUID(&params.RuleID),
				RuleVersion:      nullableInt4(&params.RuleVersion),
				ActorType:        string(domain.ActorTypeSystem),
				ActorID:          nullableUUID(params.Audit.ActorID),
				Status:           string(domain.BankMatchStatusActive),
				Evidence:         evidence,
			})
			if err != nil {
				return mapError(err)
			}
			created = append(created, bankMatchFromRow(row))
		}

		if newBankTotal >= bankEntry.AmountMinor && bankEntry.StatementEntryID != nil {
			if err := queries.UpdateBankStatementEntryStatus(ctx, sqlcgen.UpdateBankStatementEntryStatusParams{
				ID:             *bankEntry.StatementEntryID,
				OrganizationID: params.Tenant.OrganizationID(),
				Status:         "matched",
			}); err != nil {
				return mapError(err)
			}
		}

		afterGroup, err := json.Marshal(matchGroupAuditPayload(group))
		if err != nil {
			return fmt.Errorf("marshal bank match group audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionMatchGroupCreate,
			EntityType: auditEntityMatchGroup,
			EntityID:   group.ID,
			After:      afterGroup,
		}); err != nil {
			return err
		}
		for _, match := range created {
			after, err := json.Marshal(bankMatchAuditPayload(match))
			if err != nil {
				return fmt.Errorf("marshal bank match audit: %w", err)
			}
			if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
				Tenant:     params.Tenant,
				Audit:      params.Audit,
				Action:     auditActionBankMatchCreate,
				EntityType: auditEntityBankMatch,
				EntityID:   match.ID,
				After:      after,
			}); err != nil {
				return err
			}
		}
		result = CreateBankMatchGroupResult{Group: group, Matches: created}
		return nil
	})
	if err != nil {
		return CreateBankMatchGroupResult{}, err
	}
	return result, nil
}

func (r *Repository) ListBankMatchesByRun(ctx context.Context, tenant Tenant, runID uuid.UUID) ([]domain.BankMatch, error) {
	rows, err := r.queries.ListBankMatchesByRun(ctx, sqlcgen.ListBankMatchesByRunParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          pgtype.UUID{Bytes: runID, Valid: true},
	})
	if err != nil {
		return nil, mapError(err)
	}
	matches := make([]domain.BankMatch, 0, len(rows))
	for _, row := range rows {
		matches = append(matches, bankMatchFromRow(row))
	}
	return matches, nil
}

func (r *Repository) CountBankMatchesForRun(ctx context.Context, tenant Tenant, runID uuid.UUID) (int, error) {
	count, err := r.queries.CountBankMatchesForRun(ctx, sqlcgen.CountBankMatchesForRunParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          pgtype.UUID{Bytes: runID, Valid: true},
	})
	if err != nil {
		return 0, mapError(err)
	}
	return count, nil
}

func bankMatchFromRow(row sqlcgen.BankMatch) domain.BankMatch {
	match := domain.BankMatch{
		ID:               row.ID,
		OrganizationID:   row.OrganizationID,
		BankEntryID:      row.BankEntryID,
		FinancialEntryID: uuidPtr(row.FinancialEntryID),
		PayoutID:         uuidPtr(row.PayoutID),
		AmountMinor:      row.AmountMinor,
		RunID:            uuidPtr(row.RunID),
		MatchGroupID:     uuidPtr(row.MatchGroupID),
		RuleID:           uuidPtr(row.RuleID),
		ActorType:        domain.ActorType(row.ActorType),
		ActorID:          uuidPtr(row.ActorID),
		Status:           domain.BankMatchStatus(row.Status),
		Evidence:         json.RawMessage(row.Evidence),
		CreatedAt:        row.CreatedAt.Time.UTC(),
	}
	if row.RuleVersion.Valid {
		value := int(row.RuleVersion.Int32)
		match.RuleVersion = &value
	}
	return match
}

type bankMatchAudit struct {
	ID               uuid.UUID       `json:"id"`
	BankEntryID      uuid.UUID       `json:"bank_entry_id"`
	FinancialEntryID *uuid.UUID      `json:"financial_entry_id,omitempty"`
	PayoutID         *uuid.UUID      `json:"payout_id,omitempty"`
	AmountMinor      int64           `json:"amount_minor"`
	RunID            *uuid.UUID      `json:"run_id,omitempty"`
	MatchGroupID     *uuid.UUID      `json:"match_group_id,omitempty"`
	RuleID           *uuid.UUID      `json:"rule_id,omitempty"`
	RuleVersion      *int            `json:"rule_version,omitempty"`
	Status           string          `json:"status"`
	Evidence         json.RawMessage `json:"evidence"`
}

func bankMatchAuditPayload(match domain.BankMatch) bankMatchAudit {
	return bankMatchAudit{
		ID:               match.ID,
		BankEntryID:      match.BankEntryID,
		FinancialEntryID: match.FinancialEntryID,
		PayoutID:         match.PayoutID,
		AmountMinor:      match.AmountMinor,
		RunID:            match.RunID,
		MatchGroupID:     match.MatchGroupID,
		RuleID:           match.RuleID,
		RuleVersion:      match.RuleVersion,
		Status:           string(match.Status),
		Evidence:         match.Evidence,
	}
}

func provenanceString(raw json.RawMessage, key string) string {
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ""
	}
	value, _ := payload[key].(string)
	return value
}
