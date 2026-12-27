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

type bankBalanceMismatch struct {
	RowNumber     int   `json:"row_number"`
	PreviousRow   int   `json:"previous_row"`
	PreviousMinor int64 `json:"previous_balance_minor"`
	AmountMinor   int64 `json:"amount_minor"`
	ExpectedMinor int64 `json:"expected_balance_minor"`
	ActualMinor   int64 `json:"actual_balance_minor"`
	VarianceMinor int64 `json:"variance_minor"`
}

// CheckBankStatementBalances membandingkan saldo berurutan pada statement.
// Mismatch tidak mengubah data dan tidak menggagalkan import; hasilnya menjadi
// exception bank_balance_mismatch yang idempotent per statement + currency.
func (r *Repository) CheckBankStatementBalances(ctx context.Context, tenant Tenant, bankStatementID uuid.UUID) (*domain.ExceptionCase, error) {
	var result *domain.ExceptionCase
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		rows, err := queries.ListBankStatementEntriesWithBalance(ctx, sqlcgen.ListBankStatementEntriesWithBalanceParams{
			OrganizationID:  tenant.OrganizationID(),
			BankStatementID: bankStatementID,
		})
		if err != nil {
			return mapError(err)
		}
		if len(rows) == 0 {
			return nil
		}
		currency := rows[0].Currency
		entries := make([]domain.BankStatementEntry, 0, len(rows))
		for _, row := range rows {
			entries = append(entries, bankStatementEntryFromRow(row))
		}

		mismatches := make([]bankBalanceMismatch, 0)
		var totalVariance int64
		for index := 1; index < len(entries); index++ {
			previous := entries[index-1]
			current := entries[index]
			if previous.BalanceMinor == nil || current.BalanceMinor == nil {
				continue
			}
			signed := current.AmountMinor
			if current.Direction == domain.BankDirectionOut {
				signed = -signed
			}
			expected, err := reserveAdd(*previous.BalanceMinor, signed)
			if err != nil {
				return err
			}
			if expected == *current.BalanceMinor {
				continue
			}
			variance := expected - *current.BalanceMinor
			if variance < 0 {
				variance = -variance
			}
			totalVariance, err = reserveAdd(totalVariance, variance)
			if err != nil {
				return err
			}
			mismatches = append(mismatches, bankBalanceMismatch{
				RowNumber:     current.RowNumber,
				PreviousRow:   previous.RowNumber,
				PreviousMinor: *previous.BalanceMinor,
				AmountMinor:   current.AmountMinor,
				ExpectedMinor: expected,
				ActualMinor:   *current.BalanceMinor,
				VarianceMinor: variance,
			})
			if len(mismatches) >= 20 {
				break
			}
		}

		existing, err := queries.GetOpenBankStatementException(ctx, sqlcgen.GetOpenBankStatementExceptionParams{
			OrganizationID: tenant.OrganizationID(),
			EntityID:       bankStatementID,
			Currency:       currency,
		})
		found := true
		if errors.Is(err, pgx.ErrNoRows) {
			found = false
		} else if err != nil {
			return mapError(err)
		}

		if len(mismatches) == 0 {
			if !found {
				return nil
			}
			before, err := json.Marshal(exceptionAuditPayload(exceptionCaseFromRow(existing)))
			if err != nil {
				return fmt.Errorf("marshal bank balance exception before: %w", err)
			}
			resolvedRow, err := queries.ResolveBankStatementException(ctx, sqlcgen.ResolveBankStatementExceptionParams{
				ID:             existing.ID,
				OrganizationID: tenant.OrganizationID(),
				ResolutionType: nullableText("balances_match"),
				ResolutionNote: nullableText("statement balances now match"),
			})
			if err != nil {
				return mapError(err)
			}
			resolved := exceptionCaseFromRow(resolvedRow)
			after, err := json.Marshal(exceptionAuditPayload(resolved))
			if err != nil {
				return fmt.Errorf("marshal bank balance exception after: %w", err)
			}
			if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
				Tenant:     tenant,
				Audit:      AuditInfo{ActorType: domain.AuditActorSystem},
				Action:     auditActionExceptionResolve,
				EntityType: auditEntityException,
				EntityID:   resolved.ID,
				Before:     before,
				After:      after,
				Reason:     "statement balances now match",
			}); err != nil {
				return err
			}
			result = &resolved
			return nil
		}

		evidence, err := json.Marshal(map[string]any{
			"bank_statement_id": bankStatementID,
			"mismatches":        mismatches,
		})
		if err != nil {
			return fmt.Errorf("marshal bank balance evidence: %w", err)
		}
		if found {
			row, err := queries.UpdateBankStatementException(ctx, sqlcgen.UpdateBankStatementExceptionParams{
				ID:             existing.ID,
				OrganizationID: tenant.OrganizationID(),
				AmountMinor:    pgtypeInt8(totalVariance),
				Evidence:       evidence,
			})
			if err != nil {
				return mapError(err)
			}
			exception := exceptionCaseFromRow(row)
			result = &exception
			return nil
		}

		id, err := newID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		dueAt := domain.ExceptionDueAt(now, domain.ExceptionSeverityMedium)
		row, err := queries.CreateExceptionCase(ctx, sqlcgen.CreateExceptionCaseParams{
			ID:             id,
			OrganizationID: tenant.OrganizationID(),
			Layer:          string(domain.ExceptionLayerBank),
			Type:           "bank_balance_mismatch",
			ReasonCode:     "BANK_BALANCE_MISMATCH",
			Severity:       string(domain.ExceptionSeverityMedium),
			Status:         string(domain.ExceptionStatusOpen),
			EntityType:     "bank_statement",
			EntityID:       bankStatementID,
			AmountMinor:    pgtypeInt8(totalVariance),
			Currency:       currency,
			Evidence:       evidence,
			OpenedAt:       timestamptz(now),
			DueAt:          timestamptz(dueAt),
		})
		if err != nil {
			return mapError(err)
		}
		exception := exceptionCaseFromRow(row)
		after, err := json.Marshal(exceptionAuditPayload(exception))
		if err != nil {
			return fmt.Errorf("marshal bank balance exception audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     tenant,
			Audit:      AuditInfo{ActorType: domain.AuditActorSystem},
			Action:     auditActionExceptionCreate,
			EntityType: auditEntityException,
			EntityID:   exception.ID,
			After:      after,
		}); err != nil {
			return err
		}
		result = &exception
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
