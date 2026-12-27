package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type ClassifyBankEntryParams struct {
	Tenant    Tenant
	ID        uuid.UUID
	EntryType domain.BankEntryType
	PayoutID  *uuid.UUID
	Reason    string
	Audit     AuditInfo
}

func (r *Repository) ClassifyBankEntry(ctx context.Context, params ClassifyBankEntryParams) (domain.BankEntry, error) {
	if !params.Tenant.Valid() || params.ID == uuid.Nil || !validBankEntryDirection(params.EntryType) {
		return domain.BankEntry{}, fmt.Errorf("%w: invalid bank entry classification", ErrInvalidReference)
	}
	if params.EntryType == domain.BankEntryTypeReturnDebit && params.PayoutID == nil {
		return domain.BankEntry{}, fmt.Errorf("%w: bank return classification requires payout_id", ErrInvalidReference)
	}
	var result domain.BankEntry
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.LockBankEntry(ctx, sqlcgen.LockBankEntryParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := bankEntryFromRow(row)
		if current.Status != "active" {
			return fmt.Errorf("%w: bank entry must be active", ErrInvalidReference)
		}
		if !bankEntryTypeDirectionValid(params.EntryType, current.Direction) {
			return fmt.Errorf("%w: entry type does not match bank direction", ErrInvalidReference)
		}
		if current.EntryType == params.EntryType {
			result = current
			return nil
		}

		matched, err := queries.SumActiveBankMatchesForBankEntry(ctx, sqlcgen.SumActiveBankMatchesForBankEntryParams{
			OrganizationID: params.Tenant.OrganizationID(),
			BankEntryID:    current.ID,
		})
		if err != nil {
			return mapError(err)
		}
		if matched > 0 {
			return fmt.Errorf("%w: matched bank entry cannot be reclassified", ErrInvalidReference)
		}
		if current.EntryType == domain.BankEntryTypeReturnDebit {
			if _, err := queries.GetPayoutReturnByBankEntry(ctx, sqlcgen.GetPayoutReturnByBankEntryParams{
				OrganizationID: params.Tenant.OrganizationID(),
				BankEntryID:    current.ID,
			}); err == nil {
				return fmt.Errorf("%w: bank entry already used as payout return", ErrInvalidReference)
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return mapError(err)
			}
		}

		before, err := json.Marshal(bankEntryAuditPayload(current))
		if err != nil {
			return fmt.Errorf("marshal bank entry audit before: %w", err)
		}
		updatedRow, err := queries.UpdateBankEntryType(ctx, sqlcgen.UpdateBankEntryTypeParams{
			ID:             params.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			EntryType:      string(params.EntryType),
		})
		if err != nil {
			return mapError(err)
		}
		updated := bankEntryFromRow(updatedRow)

		if params.EntryType == domain.BankEntryTypeReturnDebit {
			evidence, err := json.Marshal(map[string]any{"classified_from": string(current.EntryType)})
			if err != nil {
				return fmt.Errorf("marshal bank classification evidence: %w", err)
			}
			if _, err := r.returnPayoutTx(ctx, queries, ReturnPayoutParams{
				Tenant:        params.Tenant,
				PayoutID:      *params.PayoutID,
				AmountMinor:   updated.AmountMinor,
				BankEntryID:   &updated.ID,
				EffectiveDate: updated.EffectiveDate,
				Reason:        params.Reason,
				Evidence:      evidence,
				ActorType:     params.Audit.ActorType,
				ActorID:       params.Audit.ActorID,
				Audit:         params.Audit,
			}); err != nil {
				return err
			}
		}

		after, err := json.Marshal(bankEntryAuditPayload(updated))
		if err != nil {
			return fmt.Errorf("marshal bank entry audit after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionBankEntryClassify,
			EntityType: auditEntityBankEntry,
			EntityID:   updated.ID,
			Before:     before,
			After:      after,
			Reason:     strings.TrimSpace(params.Reason),
		}); err != nil {
			return err
		}
		result = updated
		return nil
	})
	if err != nil {
		return domain.BankEntry{}, err
	}
	return result, nil
}

func validBankEntryDirection(entryType domain.BankEntryType) bool {
	switch entryType {
	case domain.BankEntryTypeCredit,
		domain.BankEntryTypeFeeDebit,
		domain.BankEntryTypeAdjustmentDebit,
		domain.BankEntryTypeAdjustmentCredit,
		domain.BankEntryTypeReturnDebit:
		return true
	default:
		return false
	}
}

func bankEntryTypeDirectionValid(entryType domain.BankEntryType, direction domain.BankDirection) bool {
	switch entryType {
	case domain.BankEntryTypeCredit, domain.BankEntryTypeAdjustmentCredit:
		return direction == domain.BankDirectionIn
	case domain.BankEntryTypeFeeDebit, domain.BankEntryTypeReturnDebit, domain.BankEntryTypeAdjustmentDebit:
		return direction == domain.BankDirectionOut
	default:
		return false
	}
}

func bankEntryAuditPayload(entry domain.BankEntry) map[string]any {
	return map[string]any{
		"id":              entry.ID,
		"bank_account_id": entry.BankAccountID,
		"entry_type":      string(entry.EntryType),
		"direction":       string(entry.Direction),
		"amount_minor":    entry.AmountMinor,
		"currency":        entry.Currency,
		"effective_date":  entry.EffectiveDate.Format("2006-01-02"),
		"status":          entry.Status,
	}
}
