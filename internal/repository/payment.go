package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

type CreateExpectedPaymentParams struct {
	Tenant              Tenant
	ProviderAccountID   uuid.UUID
	MerchantOrderRef    string
	MerchantInvoiceRef  string
	MerchantExpectedRef string
	ExpectedAmountMinor int64
	Currency            string
	DueAt               time.Time
}

func (r *Repository) CreateExpectedPayment(ctx context.Context, params CreateExpectedPaymentParams) (domain.ExpectedPayment, error) {
	return r.createExpectedPayment(ctx, r.queries, params)
}

func (r *Repository) createExpectedPayment(ctx context.Context, queries *sqlcgen.Queries, params CreateExpectedPaymentParams) (domain.ExpectedPayment, error) {
	id, err := newID()
	if err != nil {
		return domain.ExpectedPayment{}, err
	}
	row, err := queries.CreateExpectedPayment(ctx, sqlcgen.CreateExpectedPaymentParams{
		ID:                     id,
		OrganizationID:         params.Tenant.OrganizationID(),
		ProviderAccountID:      params.ProviderAccountID,
		MerchantOrderRef:       nullableText(params.MerchantOrderRef),
		MerchantInvoiceRef:     nullableText(params.MerchantInvoiceRef),
		MerchantExpectedRef:    nullableText(params.MerchantExpectedRef),
		ExpectedAmountMinor:    params.ExpectedAmountMinor,
		Currency:               params.Currency,
		Status:                 string(domain.ExpectedPaymentStatusOpen),
		ReconciliationStatus:   string(domain.ReconciliationStatusUnmatched),
		AmountAllocatedMinor:   0,
		AmountUnallocatedMinor: params.ExpectedAmountMinor,
		DueAt:                  nullableTimestamptz(&params.DueAt),
		Version:                1,
	})
	if err != nil {
		return domain.ExpectedPayment{}, mapError(err)
	}
	return expectedPaymentFromRow(row), nil
}

func (r *Repository) GetExpectedPayment(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.ExpectedPayment, error) {
	row, err := r.queries.GetExpectedPayment(ctx, sqlcgen.GetExpectedPaymentParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ExpectedPayment{}, mapError(err)
	}
	return expectedPaymentFromRow(row), nil
}

func (r *Repository) ListExpectedPayments(ctx context.Context, tenant Tenant, status string) ([]domain.ExpectedPayment, error) {
	rows, err := r.queries.ListExpectedPayments(ctx, sqlcgen.ListExpectedPaymentsParams{
		OrganizationID: tenant.OrganizationID(),
		Status:         nullableText(status),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.ExpectedPayment, 0, len(rows))
	for _, row := range rows {
		items = append(items, expectedPaymentFromRow(row))
	}
	return items, nil
}

type CreatePaymentAttemptParams struct {
	Tenant               Tenant
	ExpectedPaymentID    uuid.UUID
	AttemptRef           string
	ProviderIntentRef    string
	PaymentMethod        string
	RequestedAmountMinor int64
	Currency             string
	Status               domain.PaymentAttemptStatus
	RetryOfAttemptID     *uuid.UUID
	CompletedAt          *time.Time
}

func (r *Repository) CreatePaymentAttempt(ctx context.Context, params CreatePaymentAttemptParams) (domain.PaymentAttempt, error) {
	id, err := newID()
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	status := params.Status
	if status == "" {
		status = domain.PaymentAttemptStatusInitiated
	}
	row, err := r.queries.CreatePaymentAttempt(ctx, sqlcgen.CreatePaymentAttemptParams{
		ID:                   id,
		OrganizationID:       params.Tenant.OrganizationID(),
		ExpectedPaymentID:    params.ExpectedPaymentID,
		AttemptRef:           params.AttemptRef,
		ProviderIntentRef:    nullableText(params.ProviderIntentRef),
		PaymentMethod:        params.PaymentMethod,
		RequestedAmountMinor: params.RequestedAmountMinor,
		Currency:             params.Currency,
		Status:               string(status),
		RetryOfAttemptID:     nullableUUID(params.RetryOfAttemptID),
		CreatedAt:            pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		CompletedAt:          nullableTimestamptz(params.CompletedAt),
	})
	if err != nil {
		return domain.PaymentAttempt{}, mapError(err)
	}
	return paymentAttemptFromRow(row), nil
}

func (r *Repository) GetPaymentAttempt(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.PaymentAttempt, error) {
	row, err := r.queries.GetPaymentAttempt(ctx, sqlcgen.GetPaymentAttemptParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.PaymentAttempt{}, mapError(err)
	}
	return paymentAttemptFromRow(row), nil
}

type UpdatePaymentAttemptStatusParams struct {
	Tenant      Tenant
	ID          uuid.UUID
	Status      domain.PaymentAttemptStatus
	CompletedAt *time.Time
}

func (r *Repository) UpdatePaymentAttemptStatus(ctx context.Context, params UpdatePaymentAttemptStatusParams) (domain.PaymentAttempt, error) {
	row, err := r.queries.UpdatePaymentAttemptStatus(ctx, sqlcgen.UpdatePaymentAttemptStatusParams{
		ID:             params.ID,
		OrganizationID: params.Tenant.OrganizationID(),
		Status:         string(params.Status),
		CompletedAt:    nullableTimestamptz(params.CompletedAt),
	})
	if err != nil {
		return domain.PaymentAttempt{}, mapError(err)
	}
	return paymentAttemptFromRow(row), nil
}

func (r *Repository) ListPaymentAttemptsByExpectedPayment(ctx context.Context, tenant Tenant, expectedPaymentID uuid.UUID) ([]domain.PaymentAttempt, error) {
	rows, err := r.queries.ListPaymentAttemptsByExpectedPayment(ctx, sqlcgen.ListPaymentAttemptsByExpectedPaymentParams{
		OrganizationID:    tenant.OrganizationID(),
		ExpectedPaymentID: expectedPaymentID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.PaymentAttempt, 0, len(rows))
	for _, row := range rows {
		items = append(items, paymentAttemptFromRow(row))
	}
	return items, nil
}

type CreateProviderTransactionParams struct {
	Tenant                      Tenant
	ProviderAccountID           uuid.UUID
	PaymentAttemptID            *uuid.UUID
	ProviderTransactionID       string
	Type                        domain.ProviderTransactionType
	AmountMinor                 int64
	Currency                    string
	StatusRaw                   string
	AuthorizationStatus         domain.AuthorizationStatus
	CaptureStatus               domain.CaptureStatus
	SettlementStatus            domain.SettlementStatus
	ReconciliationStatus        domain.ReconciliationStatus
	OccurredAt                  time.Time
	SettledAt                   *time.Time
	ParentProviderTransactionID string
	RawSourceID                 *uuid.UUID
	RawRowID                    string
}

func (r *Repository) CreateProviderTransaction(ctx context.Context, params CreateProviderTransactionParams) (domain.ProviderTransaction, error) {
	id, err := newID()
	if err != nil {
		return domain.ProviderTransaction{}, err
	}
	transactionType := params.Type
	if transactionType == "" {
		transactionType = domain.ProviderTransactionTypePayment
	}
	authorizationStatus := params.AuthorizationStatus
	if authorizationStatus == "" {
		authorizationStatus = domain.AuthorizationStatusNotRequired
	}
	captureStatus := params.CaptureStatus
	if captureStatus == "" {
		captureStatus = domain.CaptureStatusNotCaptured
	}
	settlementStatus := params.SettlementStatus
	if settlementStatus == "" {
		settlementStatus = domain.SettlementStatusNotSettled
	}
	reconciliationStatus := params.ReconciliationStatus
	if reconciliationStatus == "" {
		reconciliationStatus = domain.ReconciliationStatusUnmatched
	}

	row, err := r.queries.CreateProviderTransaction(ctx, sqlcgen.CreateProviderTransactionParams{
		ID:                          id,
		OrganizationID:              params.Tenant.OrganizationID(),
		ProviderAccountID:           params.ProviderAccountID,
		PaymentAttemptID:            nullableUUID(params.PaymentAttemptID),
		ProviderTransactionID:       params.ProviderTransactionID,
		Type:                        string(transactionType),
		AmountMinor:                 params.AmountMinor,
		Currency:                    params.Currency,
		StatusRaw:                   params.StatusRaw,
		AuthorizationStatus:         string(authorizationStatus),
		CaptureStatus:               string(captureStatus),
		SettlementStatus:            string(settlementStatus),
		ReconciliationStatus:        string(reconciliationStatus),
		OccurredAt:                  nullableTimestamptz(&params.OccurredAt),
		SettledAt:                   nullableTimestamptz(params.SettledAt),
		ParentProviderTransactionID: nullableText(params.ParentProviderTransactionID),
		RawSourceID:                 nullableUUID(params.RawSourceID),
		RawRowID:                    nullableText(params.RawRowID),
		Version:                     1,
	})
	if err != nil {
		return domain.ProviderTransaction{}, mapError(err)
	}
	return providerTransactionFromRow(row), nil
}

func (r *Repository) GetProviderTransaction(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.ProviderTransaction, error) {
	row, err := r.queries.GetProviderTransaction(ctx, sqlcgen.GetProviderTransactionParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ProviderTransaction{}, mapError(err)
	}
	return providerTransactionFromRow(row), nil
}

func (r *Repository) GetProviderTransactionByExternalID(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, externalID string) (domain.ProviderTransaction, error) {
	row, err := r.queries.GetProviderTransactionByExternalID(ctx, sqlcgen.GetProviderTransactionByExternalIDParams{
		OrganizationID:        tenant.OrganizationID(),
		ProviderAccountID:     providerAccountID,
		ProviderTransactionID: externalID,
	})
	if err != nil {
		return domain.ProviderTransaction{}, mapError(err)
	}
	return providerTransactionFromRow(row), nil
}

func (r *Repository) GetProviderTransactionByRawRow(ctx context.Context, tenant Tenant, rawSourceID uuid.UUID, rawRowID string) (domain.ProviderTransaction, error) {
	row, err := r.queries.GetProviderTransactionByRawRow(ctx, sqlcgen.GetProviderTransactionByRawRowParams{
		OrganizationID: tenant.OrganizationID(),
		RawSourceID:    nullableUUID(&rawSourceID),
		RawRowID:       nullableText(rawRowID),
	})
	if err != nil {
		return domain.ProviderTransaction{}, mapError(err)
	}
	return providerTransactionFromRow(row), nil
}

func (r *Repository) GetProviderTransactionByAttempt(ctx context.Context, tenant Tenant, attemptID uuid.UUID) (domain.ProviderTransaction, error) {
	row, err := r.queries.GetProviderTransactionByAttempt(ctx, sqlcgen.GetProviderTransactionByAttemptParams{
		OrganizationID:   tenant.OrganizationID(),
		PaymentAttemptID: nullableUUID(&attemptID),
	})
	if err != nil {
		return domain.ProviderTransaction{}, mapError(err)
	}
	return providerTransactionFromRow(row), nil
}

type CreateModificationParams struct {
	Tenant                 Tenant
	ProviderAccountID      uuid.UUID
	ProviderTransactionID  uuid.UUID
	ProviderModificationID string
	Type                   domain.ModificationType
	AmountMinor            int64
	Currency               string
	Status                 domain.ModificationStatus
	OccurredAt             time.Time
	OriginalReference      string
	RawSourceID            *uuid.UUID
}

func (r *Repository) CreateModification(ctx context.Context, params CreateModificationParams) (domain.Modification, error) {
	id, err := newID()
	if err != nil {
		return domain.Modification{}, err
	}
	status := params.Status
	if status == "" {
		status = domain.ModificationStatusPending
	}
	row, err := r.queries.CreateModification(ctx, sqlcgen.CreateModificationParams{
		ID:                     id,
		OrganizationID:         params.Tenant.OrganizationID(),
		ProviderAccountID:      params.ProviderAccountID,
		ProviderTransactionID:  params.ProviderTransactionID,
		ProviderModificationID: params.ProviderModificationID,
		Type:                   string(params.Type),
		AmountMinor:            params.AmountMinor,
		Currency:               params.Currency,
		Status:                 string(status),
		OccurredAt:             nullableTimestamptz(&params.OccurredAt),
		OriginalReference:      nullableText(params.OriginalReference),
		RawSourceID:            nullableUUID(params.RawSourceID),
	})
	if err != nil {
		return domain.Modification{}, mapError(err)
	}
	return modificationFromRow(row), nil
}

func (r *Repository) CreateModificationIfAbsent(ctx context.Context, params CreateModificationParams) (domain.Modification, bool, error) {
	id, err := newID()
	if err != nil {
		return domain.Modification{}, false, err
	}
	status := params.Status
	if status == "" {
		status = domain.ModificationStatusPending
	}
	row, err := r.queries.CreateModificationIfAbsent(ctx, sqlcgen.CreateModificationIfAbsentParams{
		ID:                     id,
		OrganizationID:         params.Tenant.OrganizationID(),
		ProviderAccountID:      params.ProviderAccountID,
		ProviderTransactionID:  params.ProviderTransactionID,
		ProviderModificationID: params.ProviderModificationID,
		Type:                   string(params.Type),
		AmountMinor:            params.AmountMinor,
		Currency:               params.Currency,
		Status:                 string(status),
		OccurredAt:             nullableTimestamptz(&params.OccurredAt),
		OriginalReference:      nullableText(params.OriginalReference),
		RawSourceID:            nullableUUID(params.RawSourceID),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := r.GetModificationByExternalID(ctx, params.Tenant, params.ProviderAccountID, params.ProviderModificationID)
		if getErr != nil {
			return domain.Modification{}, false, getErr
		}
		return existing, false, nil
	}
	if err != nil {
		return domain.Modification{}, false, mapError(err)
	}
	return modificationFromRow(row), true, nil
}

func (r *Repository) GetModificationByExternalID(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, externalID string) (domain.Modification, error) {
	row, err := r.queries.GetModificationByExternalID(ctx, sqlcgen.GetModificationByExternalIDParams{
		OrganizationID:         tenant.OrganizationID(),
		ProviderAccountID:      providerAccountID,
		ProviderModificationID: externalID,
	})
	if err != nil {
		return domain.Modification{}, mapError(err)
	}
	return modificationFromRow(row), nil
}

func (r *Repository) ListModificationsByTransaction(ctx context.Context, tenant Tenant, transactionID uuid.UUID) ([]domain.Modification, error) {
	rows, err := r.queries.ListModificationsByTransaction(ctx, sqlcgen.ListModificationsByTransactionParams{
		OrganizationID:        tenant.OrganizationID(),
		ProviderTransactionID: transactionID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.Modification, 0, len(rows))
	for _, row := range rows {
		items = append(items, modificationFromRow(row))
	}
	return items, nil
}

type CreateProviderEventParams struct {
	Tenant                Tenant
	ProviderAccountID     uuid.UUID
	ProviderEventID       string
	EventType             string
	ProviderTransactionID *uuid.UUID
	Payload               json.RawMessage
	SignatureValid        bool
	OccurredAt            time.Time
	ProcessedAt           *time.Time
	ProcessingStatus      domain.EventProcessingStatus
	DedupKey              string
}

func (r *Repository) CreateProviderEvent(ctx context.Context, params CreateProviderEventParams) (domain.ProviderEvent, error) {
	id, err := newID()
	if err != nil {
		return domain.ProviderEvent{}, err
	}
	status := params.ProcessingStatus
	if status == "" {
		status = domain.EventProcessingStatusReceived
	}
	payload := params.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	row, err := r.queries.CreateProviderEvent(ctx, sqlcgen.CreateProviderEventParams{
		ID:                    id,
		OrganizationID:        params.Tenant.OrganizationID(),
		ProviderAccountID:     params.ProviderAccountID,
		ProviderEventID:       nullableText(params.ProviderEventID),
		EventType:             params.EventType,
		ProviderTransactionID: nullableUUID(params.ProviderTransactionID),
		Payload:               payload,
		SignatureValid:        params.SignatureValid,
		OccurredAt:            nullableTimestamptz(&params.OccurredAt),
		ReceivedAt:            pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		ProcessedAt:           nullableTimestamptz(params.ProcessedAt),
		ProcessingStatus:      string(status),
		DeliveryCount:         1,
		DedupKey:              params.DedupKey,
	})
	if err != nil {
		return domain.ProviderEvent{}, mapError(err)
	}
	return providerEventFromRow(row), nil
}

func (r *Repository) ListProviderEventsByTransaction(ctx context.Context, tenant Tenant, transactionID uuid.UUID) ([]domain.ProviderEvent, error) {
	rows, err := r.queries.ListProviderEventsByTransaction(ctx, sqlcgen.ListProviderEventsByTransactionParams{
		OrganizationID:        tenant.OrganizationID(),
		ProviderTransactionID: nullableUUID(&transactionID),
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.ProviderEvent, 0, len(rows))
	for _, row := range rows {
		items = append(items, providerEventFromRow(row))
	}
	return items, nil
}

func (r *Repository) IncrementProviderEventDelivery(ctx context.Context, tenant Tenant, eventID uuid.UUID) (domain.ProviderEvent, error) {
	row, err := r.queries.IncrementProviderEventDelivery(ctx, sqlcgen.IncrementProviderEventDeliveryParams{
		ID:             eventID,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ProviderEvent{}, mapError(err)
	}
	return providerEventFromRow(row), nil
}

func (r *Repository) GetProviderEventByID(ctx context.Context, tenant Tenant, eventID uuid.UUID) (domain.ProviderEvent, error) {
	row, err := r.queries.GetProviderEventByID(ctx, sqlcgen.GetProviderEventByIDParams{
		OrganizationID: tenant.OrganizationID(),
		ID:             eventID,
	})
	if err != nil {
		return domain.ProviderEvent{}, mapError(err)
	}
	return providerEventFromRow(row), nil
}

type AcceptProviderEventParams struct {
	Tenant            Tenant
	ProviderAccountID uuid.UUID
	ProviderEventID   string
	EventType         string
	Payload           json.RawMessage
	SignatureValid    bool
	OccurredAt        time.Time
	ProcessingStatus  domain.EventProcessingStatus
	DedupKey          string
	QueueEventType    string
	SkipOutbox        bool
}

// AcceptProviderEvent menyimpan event baru dan outbox publish dalam satu
// transaksi. Duplikat menaikkan delivery_count tanpa membuat outbox baru.
func (r *Repository) AcceptProviderEvent(ctx context.Context, params AcceptProviderEventParams) (domain.ProviderEvent, bool, error) {
	eventID, err := newID()
	if err != nil {
		return domain.ProviderEvent{}, false, err
	}
	outboxID, err := newID()
	if err != nil {
		return domain.ProviderEvent{}, false, err
	}
	status := params.ProcessingStatus
	if status == "" {
		status = domain.EventProcessingStatusReceived
	}
	payload := params.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	queueEventType := params.QueueEventType
	if queueEventType == "" {
		queueEventType = "webhook.received"
	}

	var event domain.ProviderEvent
	created := false
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CreateProviderEventIfAbsent(ctx, sqlcgen.CreateProviderEventIfAbsentParams{
			ID:                    eventID,
			OrganizationID:        params.Tenant.OrganizationID(),
			ProviderAccountID:     params.ProviderAccountID,
			ProviderEventID:       nullableText(params.ProviderEventID),
			EventType:             params.EventType,
			ProviderTransactionID: pgtype.UUID{},
			Payload:               payload,
			SignatureValid:        params.SignatureValid,
			OccurredAt:            nullableTimestamptz(&params.OccurredAt),
			ReceivedAt:            nullableTimestamptz(timePtrTime(time.Now().UTC())),
			ProcessedAt:           pgtype.Timestamptz{},
			ProcessingStatus:      string(status),
			DeliveryCount:         1,
			DedupKey:              params.DedupKey,
		})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			existing, getErr := queries.GetProviderEventByDedupKey(ctx, sqlcgen.GetProviderEventByDedupKeyParams{
				OrganizationID:    params.Tenant.OrganizationID(),
				ProviderAccountID: params.ProviderAccountID,
				DedupKey:          params.DedupKey,
			})
			if getErr != nil {
				return mapError(getErr)
			}
			row, err = queries.IncrementProviderEventDelivery(ctx, sqlcgen.IncrementProviderEventDeliveryParams{
				ID:             existing.ID,
				OrganizationID: params.Tenant.OrganizationID(),
			})
			if err != nil {
				return mapError(err)
			}
			event = providerEventFromRow(row)
			return nil
		case err != nil:
			mapped := mapError(err)
			if errors.Is(mapped, ErrConflict) && params.ProviderEventID != "" {
				existing, getErr := queries.GetProviderEventByEventID(ctx, sqlcgen.GetProviderEventByEventIDParams{
					OrganizationID:    params.Tenant.OrganizationID(),
					ProviderAccountID: params.ProviderAccountID,
					ProviderEventID:   nullableText(params.ProviderEventID),
				})
				if getErr == nil {
					row, err = queries.IncrementProviderEventDelivery(ctx, sqlcgen.IncrementProviderEventDeliveryParams{
						ID:             existing.ID,
						OrganizationID: params.Tenant.OrganizationID(),
					})
					if err != nil {
						return mapError(err)
					}
					event = providerEventFromRow(row)
					return nil
				}
			}
			return mapped
		}
		event = providerEventFromRow(row)
		created = true
		if params.SkipOutbox {
			return nil
		}

		outboxPayload, err := json.Marshal(map[string]string{
			"event_id":            event.ID.String(),
			"organization_id":     params.Tenant.OrganizationID().String(),
			"provider_account_id": params.ProviderAccountID.String(),
		})
		if err != nil {
			return fmt.Errorf("marshal provider event outbox payload: %w", err)
		}
		if _, err := queries.CreateOutboxEvent(ctx, sqlcgen.CreateOutboxEventParams{
			ID:            outboxID,
			AggregateType: "provider_event",
			AggregateID:   event.ID,
			EventType:     queueEventType,
			Payload:       outboxPayload,
			Status:        string(domain.OutboxStatusPending),
		}); err != nil {
			return mapError(err)
		}
		return nil
	})
	if err != nil {
		return domain.ProviderEvent{}, false, err
	}
	return event, created, nil
}

func (r *Repository) ListProviderTransactionsByAccount(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID) ([]domain.ProviderTransaction, error) {
	rows, err := r.queries.ListProviderTransactionsByAccount(ctx, sqlcgen.ListProviderTransactionsByAccountParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.ProviderTransaction, 0, len(rows))
	for _, row := range rows {
		items = append(items, providerTransactionFromRow(row))
	}
	return items, nil
}

type CreateAllocationParams struct {
	Tenant                Tenant
	ExpectedPaymentID     uuid.UUID
	ProviderTransactionID uuid.UUID
	MatchGroupID          *uuid.UUID
	AmountMinor           int64
	RuleID                *uuid.UUID
	RuleVersion           *int
	Evidence              json.RawMessage
	ActorType             domain.ActorType
	ActorID               *uuid.UUID
	Status                domain.AllocationStatus
}

func (r *Repository) CreateAllocation(ctx context.Context, params CreateAllocationParams) (domain.Allocation, error) {
	id, err := newID()
	if err != nil {
		return domain.Allocation{}, err
	}
	status := params.Status
	if status == "" {
		status = domain.AllocationStatusPendingApproval
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	row, err := r.queries.CreateAllocation(ctx, sqlcgen.CreateAllocationParams{
		ID:                    id,
		OrganizationID:        params.Tenant.OrganizationID(),
		ExpectedPaymentID:     params.ExpectedPaymentID,
		ProviderTransactionID: params.ProviderTransactionID,
		MatchGroupID:          nullableUUID(params.MatchGroupID),
		AmountMinor:           params.AmountMinor,
		RuleID:                nullableUUID(params.RuleID),
		RuleVersion:           nullableInt4(params.RuleVersion),
		Evidence:              evidence,
		ActorType:             string(params.ActorType),
		ActorID:               nullableUUID(params.ActorID),
		Status:                string(status),
	})
	if err != nil {
		return domain.Allocation{}, mapError(err)
	}
	return allocationFromRow(row), nil
}

func (r *Repository) ListAllocationsByExpectedPayment(ctx context.Context, tenant Tenant, expectedPaymentID uuid.UUID) ([]domain.Allocation, error) {
	rows, err := r.queries.ListAllocationsByExpectedPayment(ctx, sqlcgen.ListAllocationsByExpectedPaymentParams{
		OrganizationID:    tenant.OrganizationID(),
		ExpectedPaymentID: expectedPaymentID,
	})
	if err != nil {
		return nil, mapError(err)
	}
	items := make([]domain.Allocation, 0, len(rows))
	for _, row := range rows {
		items = append(items, allocationFromRow(row))
	}
	return items, nil
}

func expectedPaymentFromRow(row sqlcgen.ExpectedPayment) domain.ExpectedPayment {
	return domain.ExpectedPayment{
		ID:                     row.ID,
		OrganizationID:         row.OrganizationID,
		ProviderAccountID:      row.ProviderAccountID,
		MerchantOrderRef:       textPtr(row.MerchantOrderRef),
		MerchantInvoiceRef:     textPtr(row.MerchantInvoiceRef),
		MerchantExpectedRef:    textPtr(row.MerchantExpectedRef),
		ExpectedAmountMinor:    row.ExpectedAmountMinor,
		Currency:               row.Currency,
		Status:                 domain.ExpectedPaymentStatus(row.Status),
		ReconciliationStatus:   domain.ReconciliationStatus(row.ReconciliationStatus),
		AmountAllocatedMinor:   row.AmountAllocatedMinor,
		AmountUnallocatedMinor: row.AmountUnallocatedMinor,
		DueAt:                  row.DueAt.Time.UTC(),
		Version:                int(row.Version),
		CreatedAt:              row.CreatedAt.Time.UTC(),
	}
}

func paymentAttemptFromRow(row sqlcgen.PaymentAttempt) domain.PaymentAttempt {
	return domain.PaymentAttempt{
		ID:                   row.ID,
		OrganizationID:       row.OrganizationID,
		ExpectedPaymentID:    row.ExpectedPaymentID,
		AttemptRef:           row.AttemptRef,
		ProviderIntentRef:    textPtr(row.ProviderIntentRef),
		PaymentMethod:        row.PaymentMethod,
		RequestedAmountMinor: row.RequestedAmountMinor,
		Currency:             row.Currency,
		Status:               domain.PaymentAttemptStatus(row.Status),
		RetryOfAttemptID:     uuidPtr(row.RetryOfAttemptID),
		CreatedAt:            row.CreatedAt.Time.UTC(),
		CompletedAt:          timePtr(row.CompletedAt),
	}
}

func providerTransactionFromRow(row sqlcgen.ProviderTransaction) domain.ProviderTransaction {
	return domain.ProviderTransaction{
		ID:                          row.ID,
		OrganizationID:              row.OrganizationID,
		ProviderAccountID:           row.ProviderAccountID,
		PaymentAttemptID:            uuidPtr(row.PaymentAttemptID),
		ProviderTransactionID:       row.ProviderTransactionID,
		Type:                        domain.ProviderTransactionType(row.Type),
		AmountMinor:                 row.AmountMinor,
		Currency:                    row.Currency,
		StatusRaw:                   row.StatusRaw,
		AuthorizationStatus:         domain.AuthorizationStatus(row.AuthorizationStatus),
		CaptureStatus:               domain.CaptureStatus(row.CaptureStatus),
		SettlementStatus:            domain.SettlementStatus(row.SettlementStatus),
		ReconciliationStatus:        domain.ReconciliationStatus(row.ReconciliationStatus),
		OccurredAt:                  row.OccurredAt.Time.UTC(),
		SettledAt:                   timePtr(row.SettledAt),
		ParentProviderTransactionID: textPtr(row.ParentProviderTransactionID),
		RawSourceID:                 uuidPtr(row.RawSourceID),
		RawRowID:                    textPtr(row.RawRowID),
		LastEventOccurredAt:         timePtr(row.LastEventOccurredAt),
		Version:                     int(row.Version),
		CreatedAt:                   row.CreatedAt.Time.UTC(),
	}
}

func modificationFromRow(row sqlcgen.Modification) domain.Modification {
	return domain.Modification{
		ID:                     row.ID,
		OrganizationID:         row.OrganizationID,
		ProviderAccountID:      row.ProviderAccountID,
		ProviderTransactionID:  row.ProviderTransactionID,
		ProviderModificationID: row.ProviderModificationID,
		Type:                   domain.ModificationType(row.Type),
		AmountMinor:            row.AmountMinor,
		Currency:               row.Currency,
		Status:                 domain.ModificationStatus(row.Status),
		OccurredAt:             row.OccurredAt.Time.UTC(),
		OriginalReference:      textPtr(row.OriginalReference),
		RawSourceID:            uuidPtr(row.RawSourceID),
		CreatedAt:              row.CreatedAt.Time.UTC(),
	}
}

func providerEventFromRow(row sqlcgen.ProviderEvent) domain.ProviderEvent {
	return domain.ProviderEvent{
		ID:                    row.ID,
		OrganizationID:        row.OrganizationID,
		ProviderAccountID:     row.ProviderAccountID,
		ProviderEventID:       textPtr(row.ProviderEventID),
		EventType:             row.EventType,
		ProviderTransactionID: uuidPtr(row.ProviderTransactionID),
		Payload:               json.RawMessage(row.Payload),
		SignatureValid:        row.SignatureValid,
		OccurredAt:            row.OccurredAt.Time.UTC(),
		ReceivedAt:            row.ReceivedAt.Time.UTC(),
		ProcessedAt:           timePtr(row.ProcessedAt),
		ProcessingStatus:      domain.EventProcessingStatus(row.ProcessingStatus),
		ProcessingError:       row.ProcessingError.String,
		DeliveryCount:         int(row.DeliveryCount),
		DedupKey:              row.DedupKey,
	}
}

func allocationFromRow(row sqlcgen.Allocation) domain.Allocation {
	return domain.Allocation{
		ID:                    row.ID,
		OrganizationID:        row.OrganizationID,
		ExpectedPaymentID:     row.ExpectedPaymentID,
		ProviderTransactionID: row.ProviderTransactionID,
		MatchGroupID:          uuidPtr(row.MatchGroupID),
		AmountMinor:           row.AmountMinor,
		RuleID:                uuidPtr(row.RuleID),
		RuleVersion:           intPtr(row.RuleVersion),
		Evidence:              json.RawMessage(row.Evidence),
		ActorType:             domain.ActorType(row.ActorType),
		ActorID:               uuidPtr(row.ActorID),
		Status:                domain.AllocationStatus(row.Status),
		CreatedAt:             row.CreatedAt.Time.UTC(),
	}
}

func textPtr(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	text := value.String
	return &text
}

func uuidPtr(value pgtype.UUID) *uuid.UUID {
	if !value.Valid {
		return nil
	}
	id := uuid.UUID(value.Bytes)
	return &id
}

func timePtr(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	parsed := value.Time.UTC()
	return &parsed
}

func intPtr(value pgtype.Int4) *int {
	if !value.Valid {
		return nil
	}
	parsed := int(value.Int32)
	return &parsed
}

func nullableInt4(value *int) pgtype.Int4 {
	if value == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32FromInt(*value), Valid: true}
}

type CreateProviderEventIfAbsentParams struct {
	Tenant                Tenant
	ProviderAccountID     uuid.UUID
	ProviderEventID       string
	EventType             string
	ProviderTransactionID *uuid.UUID
	Payload               json.RawMessage
	SignatureValid        bool
	OccurredAt            time.Time
	ProcessingStatus      domain.EventProcessingStatus
	DedupKey              string
}

func (r *Repository) CreateProviderEventIfAbsent(ctx context.Context, params CreateProviderEventIfAbsentParams) (domain.ProviderEvent, bool, error) {
	id, err := newID()
	if err != nil {
		return domain.ProviderEvent{}, false, err
	}
	status := params.ProcessingStatus
	if status == "" {
		status = domain.EventProcessingStatusReceived
	}
	payload := params.Payload
	if len(payload) == 0 {
		payload = json.RawMessage(`{}`)
	}
	row, err := r.queries.CreateProviderEventIfAbsent(ctx, sqlcgen.CreateProviderEventIfAbsentParams{
		ID:                    id,
		OrganizationID:        params.Tenant.OrganizationID(),
		ProviderAccountID:     params.ProviderAccountID,
		ProviderEventID:       nullableText(params.ProviderEventID),
		EventType:             params.EventType,
		ProviderTransactionID: nullableUUID(params.ProviderTransactionID),
		Payload:               payload,
		SignatureValid:        params.SignatureValid,
		OccurredAt:            nullableTimestamptz(&params.OccurredAt),
		ReceivedAt:            nullableTimestamptz(timePtrTime(time.Now().UTC())),
		ProcessedAt:           pgtype.Timestamptz{},
		ProcessingStatus:      string(status),
		DeliveryCount:         1,
		DedupKey:              params.DedupKey,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		existing, getErr := r.GetProviderEventByDedupKey(ctx, params.Tenant, params.ProviderAccountID, params.DedupKey)
		if getErr != nil {
			return domain.ProviderEvent{}, false, getErr
		}
		return existing, false, nil
	}
	if err != nil {
		mapped := mapError(err)
		if errors.Is(mapped, ErrConflict) && params.ProviderEventID != "" {
			existing, getErr := r.GetProviderEventByEventID(ctx, params.Tenant, params.ProviderAccountID, params.ProviderEventID)
			if getErr == nil {
				return existing, false, nil
			}
		}
		return domain.ProviderEvent{}, false, mapped
	}
	return providerEventFromRow(row), true, nil
}

func (r *Repository) GetProviderEventByDedupKey(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, dedupKey string) (domain.ProviderEvent, error) {
	row, err := r.queries.GetProviderEventByDedupKey(ctx, sqlcgen.GetProviderEventByDedupKeyParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		DedupKey:          dedupKey,
	})
	if err != nil {
		return domain.ProviderEvent{}, mapError(err)
	}
	return providerEventFromRow(row), nil
}

func (r *Repository) GetProviderEventByEventID(ctx context.Context, tenant Tenant, providerAccountID uuid.UUID, eventID string) (domain.ProviderEvent, error) {
	row, err := r.queries.GetProviderEventByEventID(ctx, sqlcgen.GetProviderEventByEventIDParams{
		OrganizationID:    tenant.OrganizationID(),
		ProviderAccountID: providerAccountID,
		ProviderEventID:   nullableText(eventID),
	})
	if err != nil {
		return domain.ProviderEvent{}, mapError(err)
	}
	return providerEventFromRow(row), nil
}

type UpdateProviderEventProcessingParams struct {
	Tenant          Tenant
	ID              uuid.UUID
	Status          domain.EventProcessingStatus
	ProcessingError string
}

func (r *Repository) UpdateProviderEventProcessing(ctx context.Context, params UpdateProviderEventProcessingParams) (domain.ProviderEvent, error) {
	now := time.Now().UTC()
	row, err := r.queries.UpdateProviderEventProcessing(ctx, sqlcgen.UpdateProviderEventProcessingParams{
		ID:               params.ID,
		OrganizationID:   params.Tenant.OrganizationID(),
		ProcessingStatus: string(params.Status),
		ProcessedAt:      nullableTimestamptz(&now),
		ProcessingError:  nullableText(params.ProcessingError),
	})
	if err != nil {
		return domain.ProviderEvent{}, mapError(err)
	}
	return providerEventFromRow(row), nil
}

func (r *Repository) LockProviderTransaction(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.ProviderTransaction, error) {
	row, err := r.queries.LockProviderTransaction(ctx, sqlcgen.LockProviderTransactionParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.ProviderTransaction{}, mapError(err)
	}
	return providerTransactionFromRow(row), nil
}

type UpdateProviderTransactionStatusParams struct {
	Tenant              Tenant
	ID                  uuid.UUID
	StatusRaw           string
	AuthorizationStatus domain.AuthorizationStatus
	CaptureStatus       domain.CaptureStatus
	SettlementStatus    domain.SettlementStatus
	SettledAt           *time.Time
	LastEventOccurredAt time.Time
}

func (r *Repository) UpdateProviderTransactionStatus(ctx context.Context, params UpdateProviderTransactionStatusParams) (domain.ProviderTransaction, error) {
	row, err := r.queries.UpdateProviderTransactionStatus(ctx, sqlcgen.UpdateProviderTransactionStatusParams{
		ID:                  params.ID,
		OrganizationID:      params.Tenant.OrganizationID(),
		StatusRaw:           params.StatusRaw,
		AuthorizationStatus: string(params.AuthorizationStatus),
		CaptureStatus:       string(params.CaptureStatus),
		SettlementStatus:    string(params.SettlementStatus),
		SettledAt:           nullableTimestamptz(params.SettledAt),
		LastEventOccurredAt: nullableTimestamptz(&params.LastEventOccurredAt),
	})
	if err != nil {
		return domain.ProviderTransaction{}, mapError(err)
	}
	return providerTransactionFromRow(row), nil
}

func timePtrTime(value time.Time) *time.Time {
	return &value
}
