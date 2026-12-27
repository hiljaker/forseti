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

type ReturnPayoutParams struct {
	Tenant        Tenant
	PayoutID      uuid.UUID
	AmountMinor   int64
	BankEntryID   *uuid.UUID
	EffectiveDate time.Time
	Reason        string
	Evidence      json.RawMessage
	ActorType     domain.AuditActorType
	ActorID       *uuid.UUID
	Audit         AuditInfo
}

type ReturnPayoutIdempotentParams struct {
	ReturnPayoutParams
	Key           string
	RequestHash   string
	ExpiresAt     time.Time
	BuildResponse func(result ReturnPayoutResult) (int, []byte)
}

type ReturnPayoutIdempotentResult struct {
	Result   ReturnPayoutResult
	Status   int
	Body     []byte
	Replayed bool
}

type ReturnPayoutResult struct {
	Payout            domain.Payout
	Return            domain.PayoutReturn
	BankEntry         domain.BankEntry
	CarryForwardMinor int64
	ReversedMatches   int
	Exception         *domain.ExceptionCase
}

func (r *Repository) ReturnPayout(ctx context.Context, params ReturnPayoutParams) (ReturnPayoutResult, error) {
	var result ReturnPayoutResult
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		returned, err := r.returnPayoutTx(ctx, queries, params)
		if err != nil {
			return err
		}
		result = returned
		return nil
	})
	if err != nil {
		return ReturnPayoutResult{}, err
	}
	return result, nil
}

func (r *Repository) ReturnPayoutIdempotent(ctx context.Context, params ReturnPayoutIdempotentParams) (ReturnPayoutIdempotentResult, error) {
	if params.BuildResponse == nil {
		return ReturnPayoutIdempotentResult{}, fmt.Errorf("build response callback is required")
	}
	keyID, err := newID()
	if err != nil {
		return ReturnPayoutIdempotentResult{}, err
	}
	now := time.Now().UTC()

	var result ReturnPayoutIdempotentResult
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		created, err := queries.CreateIdempotencyKey(ctx, sqlcgen.CreateIdempotencyKeyParams{
			ID:             keyID,
			OrganizationID: params.Tenant.OrganizationID(),
			Key:            params.Key,
			RequestHash:    params.RequestHash,
			ResponseStatus: 0,
			ExpiresAt:      nullableTimestamptz(&params.ExpiresAt),
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return mapError(err)
		}
		var keyRecord sqlcgen.IdempotencyKey
		if errors.Is(err, pgx.ErrNoRows) {
			keyRecord, err = queries.GetIdempotencyKeyForUpdate(ctx, sqlcgen.GetIdempotencyKeyForUpdateParams{
				OrganizationID: params.Tenant.OrganizationID(),
				Key:            params.Key,
			})
			if err != nil {
				return mapError(err)
			}
			if keyRecord.RequestHash != params.RequestHash {
				return ErrIdempotencyConflict
			}
			if keyRecord.ResponseStatus != 0 && len(keyRecord.ResponseBody) > 0 {
				result.Status = int(keyRecord.ResponseStatus)
				result.Body = keyRecord.ResponseBody
				result.Replayed = true
				return nil
			}
			if keyRecord.ExpiresAt.Valid && keyRecord.ExpiresAt.Time.Before(now) {
				if err := queries.UpdateIdempotencyKeyRequest(ctx, sqlcgen.UpdateIdempotencyKeyRequestParams{
					ID:             keyRecord.ID,
					OrganizationID: params.Tenant.OrganizationID(),
					RequestHash:    params.RequestHash,
					ExpiresAt:      nullableTimestamptz(&params.ExpiresAt),
				}); err != nil {
					return mapError(err)
				}
			}
		} else {
			keyRecord = created
		}

		returned, err := r.returnPayoutTx(ctx, queries, params.ReturnPayoutParams)
		if err != nil {
			return err
		}
		status, body := params.BuildResponse(returned)
		if err := queries.UpdateIdempotencyResponse(ctx, sqlcgen.UpdateIdempotencyResponseParams{
			ID:             keyRecord.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			ResponseStatus: status,
			ResponseBody:   body,
		}); err != nil {
			return mapError(err)
		}
		result.Result = returned
		result.Status = status
		result.Body = body
		return nil
	})
	if err != nil {
		return ReturnPayoutIdempotentResult{}, err
	}
	return result, nil
}

func (r *Repository) returnPayoutTx(ctx context.Context, queries *sqlcgen.Queries, params ReturnPayoutParams) (ReturnPayoutResult, error) {
	if err := validateReturnPayoutParams(params); err != nil {
		return ReturnPayoutResult{}, err
	}
	row, err := queries.LockPayout(ctx, sqlcgen.LockPayoutParams{
		ID:             params.PayoutID,
		OrganizationID: params.Tenant.OrganizationID(),
	})
	if err != nil {
		return ReturnPayoutResult{}, mapError(err)
	}
	payout := payoutFromRow(row)
	if payout.Status == domain.PayoutStatusReturned {
		return ReturnPayoutResult{}, fmt.Errorf("%w: payout is already returned", ErrInvalidReference)
	}
	if !domain.PayoutStatusTransitionAllowed(payout.Status, domain.PayoutStatusReturned) {
		return ReturnPayoutResult{}, fmt.Errorf("%w: payout status %s cannot be returned", ErrInvalidReference, payout.Status)
	}

	returnedTotal, err := queries.SumActivePayoutReturns(ctx, sqlcgen.SumActivePayoutReturnsParams{
		OrganizationID: params.Tenant.OrganizationID(),
		PayoutID:       payout.ID,
	})
	if err != nil {
		return ReturnPayoutResult{}, mapError(err)
	}
	remaining, err := reserveSub(payout.AmountMinor, returnedTotal)
	if err != nil {
		return ReturnPayoutResult{}, err
	}
	if remaining <= 0 || params.AmountMinor > remaining {
		return ReturnPayoutResult{}, ErrOverAllocation
	}

	bankEntry, err := r.payoutReturnBankEntry(ctx, queries, params, payout)
	if err != nil {
		return ReturnPayoutResult{}, err
	}

	returnID, err := newID()
	if err != nil {
		return ReturnPayoutResult{}, err
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	returnRow, err := queries.CreatePayoutReturn(ctx, sqlcgen.CreatePayoutReturnParams{
		ID:             returnID,
		OrganizationID: params.Tenant.OrganizationID(),
		PayoutID:       payout.ID,
		BankEntryID:    bankEntry.ID,
		AmountMinor:    params.AmountMinor,
		Currency:       payout.Currency,
		EffectiveDate:  dateFromTime(params.EffectiveDate),
		Status:         string(domain.PayoutReturnStatusActive),
		Evidence:       evidence,
		ActorType:      string(params.ActorType),
		ActorID:        nullableUUID(params.ActorID),
	})
	if err != nil {
		return ReturnPayoutResult{}, mapError(err)
	}
	payoutReturn := payoutReturnFromRow(returnRow)

	newReturnedTotal, err := reserveAdd(returnedTotal, params.AmountMinor)
	if err != nil {
		return ReturnPayoutResult{}, err
	}
	result := ReturnPayoutResult{
		Return:    payoutReturn,
		BankEntry: bankEntry,
	}

	if newReturnedTotal == payout.AmountMinor {
		before, err := json.Marshal(payoutAuditPayload(payout))
		if err != nil {
			return ReturnPayoutResult{}, fmt.Errorf("marshal payout return audit before: %w", err)
		}
		updatedRow, err := queries.UpdatePayoutStatus(ctx, sqlcgen.UpdatePayoutStatusParams{
			ID:             payout.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			Status:         string(domain.PayoutStatusReturned),
			PaidAt:         nullableTimestamptz(payout.PaidAt),
		})
		if err != nil {
			return ReturnPayoutResult{}, mapError(err)
		}
		payout = payoutFromRow(updatedRow)
		after, err := json.Marshal(payoutAuditPayload(payout))
		if err != nil {
			return ReturnPayoutResult{}, fmt.Errorf("marshal payout return audit after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionPayoutStatusUpdate,
			EntityType: auditEntityPayout,
			EntityID:   payout.ID,
			Before:     before,
			After:      after,
			Reason:     "payout returned by bank",
		}); err != nil {
			return ReturnPayoutResult{}, err
		}

		reversed, err := r.reopenPayoutBankMatches(ctx, queries, params.Tenant, payout.ID)
		if err != nil {
			return ReturnPayoutResult{}, err
		}
		result.ReversedMatches = reversed
	}
	result.Payout = payout

	exception, err := r.syncPayoutReturnException(ctx, queries, params.Tenant, payout, newReturnedTotal, params.Audit)
	if err != nil {
		return ReturnPayoutResult{}, err
	}
	result.Exception = exception

	if _, err := r.createPayoutCarryForward(ctx, queries, params.Tenant, payout.ProviderAccountID, payout.Currency, params.AmountMinor, domain.PayoutCarryForwardSourceReturn, payoutReturn.ID.String(), map[string]any{
		"payout_id":  payout.ID,
		"return_id":  payoutReturn.ID,
		"bank_entry": bankEntry.ID,
	}, params.ActorType, params.ActorID, params.Audit); err != nil {
		return ReturnPayoutResult{}, err
	}
	balance, err := r.payoutCarryForwardBalance(ctx, queries, params.Tenant, payout.ProviderAccountID, payout.Currency)
	if err != nil {
		return ReturnPayoutResult{}, err
	}
	result.CarryForwardMinor = balance

	after, err := json.Marshal(payoutReturnAuditPayload(payoutReturn))
	if err != nil {
		return ReturnPayoutResult{}, fmt.Errorf("marshal payout return audit: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     params.Tenant,
		Audit:      params.Audit,
		Action:     auditActionPayoutReturnCreate,
		EntityType: auditEntityPayoutReturn,
		EntityID:   payoutReturn.ID,
		After:      after,
	}); err != nil {
		return ReturnPayoutResult{}, err
	}
	return result, nil
}

func (r *Repository) payoutReturnBankEntry(ctx context.Context, queries *sqlcgen.Queries, params ReturnPayoutParams, payout domain.Payout) (domain.BankEntry, error) {
	if params.BankEntryID != nil {
		row, err := queries.LockBankEntry(ctx, sqlcgen.LockBankEntryParams{
			ID:             *params.BankEntryID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return domain.BankEntry{}, mapError(err)
		}
		entry := bankEntryFromRow(row)
		if entry.EntryType != domain.BankEntryTypeReturnDebit ||
			entry.Direction != domain.BankDirectionOut ||
			entry.Status != "active" ||
			entry.BankAccountID != payout.BankAccountID ||
			entry.Currency != payout.Currency ||
			entry.AmountMinor != params.AmountMinor {
			return domain.BankEntry{}, fmt.Errorf("%w: bank return entry does not match payout", ErrInvalidReference)
		}
		return entry, nil
	}

	provenance, err := json.Marshal(map[string]any{
		"payout_id":  payout.ID,
		"payout_ref": payout.PayoutRef,
		"reason":     params.Reason,
	})
	if err != nil {
		return domain.BankEntry{}, fmt.Errorf("marshal payout return bank provenance: %w", err)
	}
	id, err := newID()
	if err != nil {
		return domain.BankEntry{}, err
	}
	row, err := queries.CreateBankEntryIfAbsent(ctx, sqlcgen.CreateBankEntryIfAbsentParams{
		ID:             id,
		OrganizationID: params.Tenant.OrganizationID(),
		BankAccountID:  payout.BankAccountID,
		EntryType:      string(domain.BankEntryTypeReturnDebit),
		Direction:      string(domain.BankDirectionOut),
		AmountMinor:    params.AmountMinor,
		Currency:       payout.Currency,
		EffectiveDate:  dateFromTime(params.EffectiveDate),
		Reference:      payout.PayoutRef,
		Provenance:     provenance,
		Status:         "active",
	})
	if err != nil {
		return domain.BankEntry{}, mapError(err)
	}
	return bankEntryFromRow(row), nil
}

func (r *Repository) reopenPayoutBankMatches(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, payoutID uuid.UUID) (int, error) {
	bankEntryIDs, err := queries.ReverseBankMatchesForPayout(ctx, sqlcgen.ReverseBankMatchesForPayoutParams{
		OrganizationID: tenant.OrganizationID(),
		PayoutID:       nullableUUID(&payoutID),
	})
	if err != nil {
		return 0, mapError(err)
	}
	for _, bankEntryID := range bankEntryIDs {
		entryRow, err := queries.GetBankEntry(ctx, sqlcgen.GetBankEntryParams{
			ID:             bankEntryID,
			OrganizationID: tenant.OrganizationID(),
		})
		if err != nil {
			return 0, mapError(err)
		}
		entry := bankEntryFromRow(entryRow)
		if entry.StatementEntryID == nil {
			continue
		}
		if err := queries.UpdateBankStatementEntryStatus(ctx, sqlcgen.UpdateBankStatementEntryStatusParams{
			ID:             *entry.StatementEntryID,
			OrganizationID: tenant.OrganizationID(),
			Status:         "unmatched",
		}); err != nil {
			return 0, mapError(err)
		}
	}
	return len(bankEntryIDs), nil
}

func (r *Repository) syncPayoutReturnException(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, payout domain.Payout, returnedTotal int64, audit AuditInfo) (*domain.ExceptionCase, error) {
	existing, err := queries.GetOpenPayoutReturnException(ctx, sqlcgen.GetOpenPayoutReturnExceptionParams{
		OrganizationID: tenant.OrganizationID(),
		EntityID:       payout.ID,
		Currency:       payout.Currency,
	})
	found := true
	if errors.Is(err, pgx.ErrNoRows) {
		found = false
	} else if err != nil {
		return nil, mapError(err)
	}

	if returnedTotal >= payout.AmountMinor {
		if !found {
			return nil, nil
		}
		before, err := json.Marshal(exceptionAuditPayload(exceptionCaseFromRow(existing)))
		if err != nil {
			return nil, fmt.Errorf("marshal payout return exception before: %w", err)
		}
		resolvedRow, err := queries.ResolvePayoutException(ctx, sqlcgen.ResolvePayoutExceptionParams{
			ID:             existing.ID,
			OrganizationID: tenant.OrganizationID(),
			ResolutionType: nullableText("fully_returned"),
			ResolutionNote: nullableText("payout fully returned"),
		})
		if err != nil {
			return nil, mapError(err)
		}
		resolved := exceptionCaseFromRow(resolvedRow)
		after, err := json.Marshal(exceptionAuditPayload(resolved))
		if err != nil {
			return nil, fmt.Errorf("marshal payout return exception after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     tenant,
			Audit:      audit,
			Action:     auditActionExceptionResolve,
			EntityType: auditEntityException,
			EntityID:   resolved.ID,
			Before:     before,
			After:      after,
			Reason:     "payout fully returned",
		}); err != nil {
			return nil, err
		}
		return &resolved, nil
	}

	remaining, err := reserveSub(payout.AmountMinor, returnedTotal)
	if err != nil {
		return nil, err
	}
	evidence, err := json.Marshal(map[string]any{
		"payout_id":             payout.ID,
		"amount_minor":          payout.AmountMinor,
		"returned_amount_minor": returnedTotal,
		"remaining_minor":       remaining,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal payout return evidence: %w", err)
	}
	if found {
		row, err := queries.UpdatePayoutExceptionAmount(ctx, sqlcgen.UpdatePayoutExceptionAmountParams{
			ID:             existing.ID,
			OrganizationID: tenant.OrganizationID(),
			AmountMinor:    pgtypeInt8(remaining),
			Evidence:       evidence,
		})
		if err != nil {
			return nil, mapError(err)
		}
		exception := exceptionCaseFromRow(row)
		return &exception, nil
	}
	id, err := newID()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	dueAt := domain.ExceptionDueAt(now, domain.ExceptionSeverityMedium)
	row, err := queries.CreateExceptionCase(ctx, sqlcgen.CreateExceptionCaseParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
		Layer:          string(domain.ExceptionLayerSettlement),
		Type:           "payout_partial_return",
		ReasonCode:     "PAYOUT_PARTIAL_RETURN",
		Severity:       string(domain.ExceptionSeverityMedium),
		Status:         string(domain.ExceptionStatusOpen),
		EntityType:     "payout",
		EntityID:       payout.ID,
		AmountMinor:    pgtypeInt8(remaining),
		Currency:       payout.Currency,
		Evidence:       evidence,
		OpenedAt:       timestamptz(now),
		DueAt:          timestamptz(dueAt),
	})
	if err != nil {
		return nil, mapError(err)
	}
	exception := exceptionCaseFromRow(row)
	after, err := json.Marshal(exceptionAuditPayload(exception))
	if err != nil {
		return nil, fmt.Errorf("marshal payout return exception audit: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     tenant,
		Audit:      audit,
		Action:     auditActionExceptionCreate,
		EntityType: auditEntityException,
		EntityID:   exception.ID,
		After:      after,
	}); err != nil {
		return nil, err
	}
	return &exception, nil
}

func (r *Repository) applyPayoutCarryForward(ctx context.Context, queries *sqlcgen.Queries, params CreatePayoutParams, baseAmount int64, payoutID uuid.UUID, sourceType domain.PayoutCarryForwardSourceType, sourceRef string) (int64, int64, error) {
	balance, err := r.payoutCarryForwardBalance(ctx, queries, params.Tenant, params.ProviderAccountID, strings.ToUpper(strings.TrimSpace(params.Currency)))
	if err != nil {
		return 0, 0, err
	}
	total, err := reserveAdd(baseAmount, balance)
	if err != nil {
		return 0, 0, err
	}
	if total <= 0 {
		newBalance, err := reserveAdd(balance, baseAmount)
		if err != nil {
			return 0, 0, err
		}
		if baseAmount != 0 {
			if _, err := r.createPayoutCarryForward(ctx, queries, params.Tenant, params.ProviderAccountID, strings.ToUpper(strings.TrimSpace(params.Currency)), baseAmount, sourceType, sourceRef, map[string]any{
				"base_amount_minor": baseAmount,
				"balance_before":    balance,
				"balance_after":     newBalance,
				"payout_ref":        params.PayoutRef,
			}, params.Audit.ActorType, params.Audit.ActorID, params.Audit); err != nil {
				return 0, 0, err
			}
		}
		return total, baseAmount, &NegativePayoutError{CarryForwardMinor: newBalance}
	}
	if balance != 0 {
		consumption, err := reserveSub(0, balance)
		if err != nil {
			return 0, 0, err
		}
		if _, err := r.createPayoutCarryForward(ctx, queries, params.Tenant, params.ProviderAccountID, strings.ToUpper(strings.TrimSpace(params.Currency)), consumption, domain.PayoutCarryForwardSourcePayout, payoutID.String(), map[string]any{
			"payout_id":      payoutID,
			"balance_before": balance,
			"balance_after":  0,
		}, params.Audit.ActorType, params.Audit.ActorID, params.Audit); err != nil {
			return 0, 0, err
		}
	}
	return total, balance, nil
}

func (r *Repository) payoutCarryForwardBalance(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, providerAccountID uuid.UUID, currency string) (int64, error) {
	row, err := queries.GetPayoutCarryForwardBalance(ctx, sqlcgen.GetPayoutCarryForwardBalanceParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		Currency:          currency,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return row, nil
}

func (r *Repository) createPayoutCarryForward(ctx context.Context, queries *sqlcgen.Queries, tenant Tenant, providerAccountID uuid.UUID, currency string, amount int64, sourceType domain.PayoutCarryForwardSourceType, sourceRef string, evidence map[string]any, actorType domain.AuditActorType, actorID *uuid.UUID, audit AuditInfo) (domain.PayoutCarryForward, error) {
	if amount == 0 {
		return domain.PayoutCarryForward{}, fmt.Errorf("%w: carry-forward amount must not be zero", ErrInvalidReference)
	}
	id, err := newID()
	if err != nil {
		return domain.PayoutCarryForward{}, err
	}
	encoded, err := json.Marshal(evidence)
	if err != nil {
		return domain.PayoutCarryForward{}, fmt.Errorf("marshal carry-forward evidence: %w", err)
	}
	row, err := queries.CreatePayoutCarryForward(ctx, sqlcgen.CreatePayoutCarryForwardParams{
		ID:                id,
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		Currency:          currency,
		AmountMinor:       amount,
		SourceType:        string(sourceType),
		SourceRef:         sourceRef,
		Evidence:          encoded,
		ActorType:         string(actorType),
		ActorID:           nullableUUID(actorID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := queries.GetPayoutCarryForwardBySource(ctx, sqlcgen.GetPayoutCarryForwardBySourceParams{
			OrganizationID:    tenant.OrganizationID(),
			ProviderAccountID: providerAccountID,
			Currency:          currency,
			SourceType:        string(sourceType),
			SourceRef:         sourceRef,
		})
		if getErr != nil {
			return domain.PayoutCarryForward{}, mapError(getErr)
		}
		return payoutCarryForwardFromRow(existing), nil
	}
	if err != nil {
		return domain.PayoutCarryForward{}, mapError(err)
	}
	movement := payoutCarryForwardFromRow(row)
	after, err := json.Marshal(payoutCarryForwardAuditPayload(movement))
	if err != nil {
		return domain.PayoutCarryForward{}, fmt.Errorf("marshal carry-forward audit: %w", err)
	}
	if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
		Tenant:     tenant,
		Audit:      audit,
		Action:     auditActionPayoutCarryForwardCreate,
		EntityType: auditEntityPayoutCarryForward,
		EntityID:   movement.ID,
		After:      after,
	}); err != nil {
		return domain.PayoutCarryForward{}, err
	}
	return movement, nil
}

func validateReturnPayoutParams(params ReturnPayoutParams) error {
	fields := make([]string, 0, 5)
	if !params.Tenant.Valid() {
		fields = append(fields, "tenant")
	}
	if params.PayoutID == uuid.Nil {
		fields = append(fields, "payout_id")
	}
	if params.AmountMinor <= 0 {
		fields = append(fields, "amount_minor")
	}
	if params.EffectiveDate.IsZero() {
		fields = append(fields, "effective_date")
	}
	if len(params.Reason) > 500 {
		fields = append(fields, "reason")
	}
	switch params.ActorType {
	case domain.AuditActorUser, domain.AuditActorSystem:
	default:
		fields = append(fields, "actor_type")
	}
	if params.ActorType == domain.AuditActorUser && params.ActorID == nil {
		fields = append(fields, "actor_id")
	}
	if len(params.Evidence) > 0 && !json.Valid(params.Evidence) {
		fields = append(fields, "evidence")
	}
	if len(fields) > 0 {
		return fmt.Errorf("%w: invalid payout return: %s", ErrInvalidReference, strings.Join(fields, ", "))
	}
	return nil
}

type payoutReturnAudit struct {
	ID            uuid.UUID `json:"id"`
	PayoutID      uuid.UUID `json:"payout_id"`
	BankEntryID   uuid.UUID `json:"bank_entry_id"`
	AmountMinor   int64     `json:"amount_minor"`
	Currency      string    `json:"currency"`
	EffectiveDate string    `json:"effective_date"`
	Status        string    `json:"status"`
}

func payoutReturnAuditPayload(payoutReturn domain.PayoutReturn) payoutReturnAudit {
	return payoutReturnAudit{
		ID:            payoutReturn.ID,
		PayoutID:      payoutReturn.PayoutID,
		BankEntryID:   payoutReturn.BankEntryID,
		AmountMinor:   payoutReturn.AmountMinor,
		Currency:      payoutReturn.Currency,
		EffectiveDate: payoutReturn.EffectiveDate.Format("2006-01-02"),
		Status:        string(payoutReturn.Status),
	}
}

type payoutCarryForwardAudit struct {
	ID                uuid.UUID `json:"id"`
	ProviderAccountID uuid.UUID `json:"provider_account_id"`
	Currency          string    `json:"currency"`
	AmountMinor       int64     `json:"amount_minor"`
	SourceType        string    `json:"source_type"`
	SourceRef         string    `json:"source_ref"`
}

func payoutCarryForwardAuditPayload(movement domain.PayoutCarryForward) payoutCarryForwardAudit {
	return payoutCarryForwardAudit{
		ID:                movement.ID,
		ProviderAccountID: movement.ProviderAccountID,
		Currency:          movement.Currency,
		AmountMinor:       movement.AmountMinor,
		SourceType:        string(movement.SourceType),
		SourceRef:         movement.SourceRef,
	}
}

func payoutReturnFromRow(row sqlcgen.PayoutReturn) domain.PayoutReturn {
	return domain.PayoutReturn{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		PayoutID:       row.PayoutID,
		BankEntryID:    row.BankEntryID,
		AmountMinor:    row.AmountMinor,
		Currency:       row.Currency,
		EffectiveDate:  row.EffectiveDate.Time.UTC(),
		Status:         domain.PayoutReturnStatus(row.Status),
		Evidence:       json.RawMessage(row.Evidence),
		ActorType:      domain.ActorType(row.ActorType),
		ActorID:        uuidPtr(row.ActorID),
		CreatedAt:      row.CreatedAt.Time.UTC(),
	}
}

func payoutCarryForwardFromRow(row sqlcgen.PayoutCarryForward) domain.PayoutCarryForward {
	return domain.PayoutCarryForward{
		ID:                row.ID,
		OrganizationID:    row.OrganizationID,
		ProviderAccountID: row.ProviderAccountID,
		Currency:          row.Currency,
		AmountMinor:       row.AmountMinor,
		SourceType:        domain.PayoutCarryForwardSourceType(row.SourceType),
		SourceRef:         row.SourceRef,
		Evidence:          json.RawMessage(row.Evidence),
		ActorType:         domain.ActorType(row.ActorType),
		ActorID:           uuidPtr(row.ActorID),
		CreatedAt:         row.CreatedAt.Time.UTC(),
	}
}

func pgtypeInt8(value int64) pgtype.Int8 {
	return pgtype.Int8{Int64: value, Valid: true}
}
