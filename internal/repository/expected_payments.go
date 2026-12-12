package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

type CreateExpectedPaymentIdempotentParams struct {
	CreateExpectedPaymentParams
	Key           string
	RequestHash   string
	ExpiresAt     time.Time
	Audit         AuditInfo
	BuildResponse func(payment domain.ExpectedPayment) (int, []byte)
}

type ExpectedPaymentIdempotentResult struct {
	Payment  domain.ExpectedPayment
	Status   int
	Body     []byte
	Replayed bool
}

func (r *Repository) CreateExpectedPaymentIdempotent(ctx context.Context, params CreateExpectedPaymentIdempotentParams) (ExpectedPaymentIdempotentResult, error) {
	if params.BuildResponse == nil {
		return ExpectedPaymentIdempotentResult{}, fmt.Errorf("build response callback is required")
	}
	keyID, err := newID()
	if err != nil {
		return ExpectedPaymentIdempotentResult{}, err
	}
	now := time.Now().UTC()

	var result ExpectedPaymentIdempotentResult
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

		payment, err := r.createExpectedPayment(ctx, queries, params.CreateExpectedPaymentParams)
		if err != nil {
			return err
		}

		after, err := json.Marshal(expectedPaymentAuditPayload(payment))
		if err != nil {
			return fmt.Errorf("marshal expected payment audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionExpectedPaymentCreate,
			EntityType: auditEntityExpectedPayment,
			EntityID:   payment.ID,
			After:      after,
		}); err != nil {
			return err
		}

		status, body := params.BuildResponse(payment)
		if err := queries.UpdateIdempotencyResponse(ctx, sqlcgen.UpdateIdempotencyResponseParams{
			ID:             keyRecord.ID,
			OrganizationID: params.Tenant.OrganizationID(),
			ResponseStatus: int32(status),
			ResponseBody:   body,
		}); err != nil {
			return mapError(err)
		}

		result.Payment = payment
		result.Status = status
		result.Body = body
		return nil
	})
	if err != nil {
		return ExpectedPaymentIdempotentResult{}, err
	}
	return result, nil
}

type expectedPaymentAudit struct {
	ID                     uuid.UUID `json:"id"`
	ProviderAccountID      uuid.UUID `json:"provider_account_id"`
	MerchantOrderRef       *string   `json:"merchant_order_ref,omitempty"`
	MerchantInvoiceRef     *string   `json:"merchant_invoice_ref,omitempty"`
	MerchantExpectedRef    *string   `json:"merchant_expected_ref,omitempty"`
	ExpectedAmountMinor    int64     `json:"expected_amount_minor"`
	Currency               string    `json:"currency"`
	Status                 string    `json:"status"`
	ReconciliationStatus   string    `json:"reconciliation_status"`
	AmountUnallocatedMinor int64     `json:"amount_unallocated_minor"`
}

func expectedPaymentAuditPayload(payment domain.ExpectedPayment) expectedPaymentAudit {
	return expectedPaymentAudit{
		ID:                     payment.ID,
		ProviderAccountID:      payment.ProviderAccountID,
		MerchantOrderRef:       payment.MerchantOrderRef,
		MerchantInvoiceRef:     payment.MerchantInvoiceRef,
		MerchantExpectedRef:    payment.MerchantExpectedRef,
		ExpectedAmountMinor:    payment.ExpectedAmountMinor,
		Currency:               payment.Currency,
		Status:                 string(payment.Status),
		ReconciliationStatus:   string(payment.ReconciliationStatus),
		AmountUnallocatedMinor: payment.AmountUnallocatedMinor,
	}
}
