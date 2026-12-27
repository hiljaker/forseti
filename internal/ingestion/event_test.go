package ingestion

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/payment"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeEventStore struct {
	events      map[string]domain.ProviderEvent
	transaction domain.ProviderTransaction
	processed   []repository.UpdateProviderEventProcessingParams
	updated     []repository.UpdateProviderTransactionStatusParams
}

func newFakeEventStore() *fakeEventStore {
	return &fakeEventStore{events: make(map[string]domain.ProviderEvent)}
}

func (s *fakeEventStore) AcceptProviderEvent(_ context.Context, params repository.AcceptProviderEventParams) (domain.ProviderEvent, bool, error) {
	if event, ok := s.events[params.DedupKey]; ok {
		event.DeliveryCount++
		s.events[params.DedupKey] = event
		return event, false, nil
	}
	event := domain.ProviderEvent{
		ID:                uuid.New(),
		OrganizationID:    params.Tenant.OrganizationID(),
		ProviderAccountID: params.ProviderAccountID,
		ProviderEventID:   stringPtrOrNil(params.ProviderEventID),
		EventType:         params.EventType,
		Payload:           params.Payload,
		SignatureValid:    params.SignatureValid,
		OccurredAt:        params.OccurredAt,
		ProcessingStatus:  domain.EventProcessingStatusReceived,
		DeliveryCount:     1,
		DedupKey:          params.DedupKey,
	}
	s.events[params.DedupKey] = event
	return event, true, nil
}

func (s *fakeEventStore) GetProviderEventByID(_ context.Context, _ repository.Tenant, eventID uuid.UUID) (domain.ProviderEvent, error) {
	for _, event := range s.events {
		if event.ID == eventID {
			return event, nil
		}
	}
	return domain.ProviderEvent{}, repository.ErrNotFound
}

func (s *fakeEventStore) GetProviderAccountByID(_ context.Context, accountID uuid.UUID) (domain.ProviderAccount, error) {
	return domain.ProviderAccount{ID: accountID, ProviderCode: "beta", Status: domain.ProviderAccountStatusActive}, nil
}

func (s *fakeEventStore) IncrementProviderEventDelivery(_ context.Context, _ repository.Tenant, eventID uuid.UUID) (domain.ProviderEvent, error) {
	for key, event := range s.events {
		if event.ID == eventID {
			event.DeliveryCount++
			s.events[key] = event
			return event, nil
		}
	}
	return domain.ProviderEvent{}, repository.ErrNotFound
}

func (s *fakeEventStore) GetProviderTransactionByExternalID(context.Context, repository.Tenant, uuid.UUID, string) (domain.ProviderTransaction, error) {
	if s.transaction.ID == uuid.Nil {
		return domain.ProviderTransaction{}, repository.ErrNotFound
	}
	return s.transaction, nil
}

func (s *fakeEventStore) LockProviderTransaction(context.Context, repository.Tenant, uuid.UUID) (domain.ProviderTransaction, error) {
	return s.transaction, nil
}

func (s *fakeEventStore) UpdateProviderTransactionStatus(_ context.Context, params repository.UpdateProviderTransactionStatusParams) (domain.ProviderTransaction, error) {
	s.updated = append(s.updated, params)
	s.transaction.AuthorizationStatus = params.AuthorizationStatus
	s.transaction.CaptureStatus = params.CaptureStatus
	s.transaction.SettlementStatus = params.SettlementStatus
	s.transaction.StatusRaw = params.StatusRaw
	s.transaction.SettledAt = params.SettledAt
	last := params.LastEventOccurredAt
	s.transaction.LastEventOccurredAt = &last
	s.transaction.Version++
	return s.transaction, nil
}

func (s *fakeEventStore) UpdateProviderEventProcessing(_ context.Context, params repository.UpdateProviderEventProcessingParams) (domain.ProviderEvent, error) {
	s.processed = append(s.processed, params)
	for key, event := range s.events {
		if event.ID == params.ID {
			event.ProcessingStatus = params.Status
			event.ProcessingError = params.ProcessingError
			s.events[key] = event
			return event, nil
		}
	}
	return domain.ProviderEvent{}, repository.ErrNotFound
}

type fakeSettlementFeeApplier struct {
	called            bool
	providerAccountID uuid.UUID
	transactionID     uuid.UUID
	grossMinor        int64
	currency          string
	occurredAt        time.Time
	err               error
}

func (f *fakeSettlementFeeApplier) ApplyFeeAtSettlement(_ context.Context, _ repository.Tenant, providerAccountID, providerTransactionID uuid.UUID, grossMinor int64, currency string, occurredAt time.Time) error {
	f.called = true
	f.providerAccountID = providerAccountID
	f.transactionID = providerTransactionID
	f.grossMinor = grossMinor
	f.currency = currency
	f.occurredAt = occurredAt
	return f.err
}

func stringPtrOrNil(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func eventTransaction() domain.ProviderTransaction {
	return domain.ProviderTransaction{
		ID:                    uuid.New(),
		ProviderAccountID:     uuid.New(),
		ProviderTransactionID: "py_1",
		AmountMinor:           1000,
		Currency:              "IDR",
		StatusRaw:             "PENDING",
		AuthorizationStatus:   domain.AuthorizationStatusNotRequired,
		CaptureStatus:         domain.CaptureStatusNotCaptured,
		SettlementStatus:      domain.SettlementStatusNotSettled,
		OccurredAt:            time.Now().UTC(),
		Version:               1,
	}
}

func TestProcessEventDuplicate(t *testing.T) {
	store := newFakeEventStore()
	service := NewEventService(store)
	tenant, _ := repository.NewTenant(uuid.New())
	input := ProcessEventInput{
		ProviderAccountID: uuid.New(),
		ProviderCode:      "beta",
		EventType:         "payment.succeeded",
		OccurredAt:        time.Now().UTC(),
		DedupKey:          "dedup-1",
	}

	first, err := service.ProcessEvent(context.Background(), tenant, input)
	if err != nil {
		t.Fatalf("ProcessEvent(first) error = %v", err)
	}
	if first.Duplicate {
		t.Error("first Duplicate = true")
	}
	second, err := service.ProcessEvent(context.Background(), tenant, input)
	if err != nil {
		t.Fatalf("ProcessEvent(second) error = %v", err)
	}
	if !second.Duplicate {
		t.Error("second Duplicate = false")
	}
	if store.events["dedup-1"].DeliveryCount != 2 {
		t.Errorf("DeliveryCount = %d, want 2", store.events["dedup-1"].DeliveryCount)
	}
}

func TestProcessEventAppliesStatus(t *testing.T) {
	store := newFakeEventStore()
	store.transaction = eventTransaction()
	service := NewEventService(store)
	tenant, _ := repository.NewTenant(uuid.New())

	result, err := service.ProcessEvent(context.Background(), tenant, ProcessEventInput{
		ProviderAccountID:     store.transaction.ProviderAccountID,
		ProviderCode:          "beta",
		EventType:             "payment.succeeded",
		ProviderTransactionID: "py_1",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("ProcessEvent() error = %v", err)
	}
	if !result.Applied {
		t.Error("Applied = false")
	}
	if store.transaction.CaptureStatus != domain.CaptureStatusCaptured {
		t.Errorf("capture = %q, want captured", store.transaction.CaptureStatus)
	}
	if store.transaction.Version != 2 {
		t.Errorf("version = %d, want 2", store.transaction.Version)
	}
}

func TestProcessEventAppliesSettlementFee(t *testing.T) {
	store := newFakeEventStore()
	store.transaction = eventTransaction()
	service := NewEventService(store)
	fees := &fakeSettlementFeeApplier{}
	service.SetSettlementFeeApplier(fees)
	tenant, _ := repository.NewTenant(uuid.New())
	occurredAt := time.Now().UTC()

	if _, err := service.ProcessEvent(context.Background(), tenant, ProcessEventInput{
		ProviderAccountID:     store.transaction.ProviderAccountID,
		ProviderCode:          "beta",
		EventType:             "payment.settled",
		ProviderTransactionID: "py_1",
		StatusRaw:             "SETTLED",
		OccurredAt:            occurredAt,
	}); err != nil {
		t.Fatalf("ProcessEvent() error = %v", err)
	}
	if !fees.called {
		t.Fatal("settlement fee applier was not called")
	}
	if fees.transactionID != store.transaction.ID || fees.providerAccountID != store.transaction.ProviderAccountID {
		t.Errorf("fee applier IDs = %+v", fees)
	}
	if fees.grossMinor != store.transaction.AmountMinor || fees.currency != store.transaction.Currency {
		t.Errorf("fee applier amount = %d %s", fees.grossMinor, fees.currency)
	}
}

func TestProcessEventOutOfOrder(t *testing.T) {
	store := newFakeEventStore()
	store.transaction = eventTransaction()
	last := time.Now().UTC()
	store.transaction.LastEventOccurredAt = &last
	service := NewEventService(store)
	tenant, _ := repository.NewTenant(uuid.New())

	result, err := service.ProcessEvent(context.Background(), tenant, ProcessEventInput{
		ProviderAccountID:     store.transaction.ProviderAccountID,
		ProviderCode:          "beta",
		EventType:             "payment.succeeded",
		ProviderTransactionID: "py_1",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            last.Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("ProcessEvent() error = %v", err)
	}
	if result.Applied || result.Quarantined {
		t.Errorf("result = %+v, want no apply", result)
	}
	if len(store.processed) != 1 || store.processed[0].ProcessingError != "OUT_OF_ORDER" {
		t.Errorf("processed = %+v", store.processed)
	}
	if len(store.updated) != 0 {
		t.Errorf("transaction updated = %d, want 0", len(store.updated))
	}
}

func TestProcessEventQuarantine(t *testing.T) {
	store := newFakeEventStore()
	store.transaction = eventTransaction()
	service := NewEventService(store)
	tenant, _ := repository.NewTenant(uuid.New())

	result, err := service.ProcessEvent(context.Background(), tenant, ProcessEventInput{
		ProviderAccountID:     store.transaction.ProviderAccountID,
		ProviderCode:          "beta",
		EventType:             "payment.unknown",
		ProviderTransactionID: "py_1",
		StatusRaw:             "UNKNOWN",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("ProcessEvent() error = %v", err)
	}
	if !result.Quarantined {
		t.Error("Quarantined = false")
	}
	if len(store.processed) != 1 || store.processed[0].Status != domain.EventProcessingStatusQuarantined {
		t.Errorf("processed = %+v", store.processed)
	}
}

func TestProcessEventBeforeTransaction(t *testing.T) {
	store := newFakeEventStore()
	service := NewEventService(store)
	tenant, _ := repository.NewTenant(uuid.New())

	result, err := service.ProcessEvent(context.Background(), tenant, ProcessEventInput{
		ProviderAccountID:     uuid.New(),
		ProviderCode:          "beta",
		EventType:             "payment.succeeded",
		ProviderTransactionID: "missing",
		StatusRaw:             "SUCCEEDED",
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("ProcessEvent() error = %v", err)
	}
	if result.Applied || result.Quarantined || result.Duplicate {
		t.Errorf("result = %+v, want received only", result)
	}
}

func TestFallbackDedupKeyStable(t *testing.T) {
	occurredAt := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	input := ProcessEventInput{ProviderTransactionID: "py_1", EventType: "payment.succeeded", OccurredAt: occurredAt}
	first := fallbackDedupKey(input)
	second := fallbackDedupKey(input)
	if first != second {
		t.Error("dedup key is not stable")
	}
}

func TestProcessAcceptedEvent(t *testing.T) {
	store := newFakeEventStore()
	store.transaction = eventTransaction()
	service := NewEventService(store)
	tenant, _ := repository.NewTenant(uuid.New())

	accepted, err := service.AcceptEvent(context.Background(), tenant, ProcessEventInput{
		ProviderAccountID:     store.transaction.ProviderAccountID,
		ProviderCode:          "beta",
		ProviderEventID:       "evt-worker",
		EventType:             "payment.succeeded",
		ProviderTransactionID: "py_1",
		StatusRaw:             "SUCCEEDED",
		Payload:               []byte(`{"status":"SUCCEEDED","provider_transaction_id":"py_1"}`),
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("AcceptEvent() error = %v", err)
	}
	result, err := service.ProcessAcceptedEvent(context.Background(), tenant, accepted.EventID)
	if err != nil {
		t.Fatalf("ProcessAcceptedEvent() error = %v", err)
	}
	if !result.Applied {
		t.Error("Applied = false")
	}
	second, err := service.ProcessAcceptedEvent(context.Background(), tenant, accepted.EventID)
	if err != nil {
		t.Fatalf("ProcessAcceptedEvent(second) error = %v", err)
	}
	if second.Applied {
		t.Error("Applied on second call = true")
	}
}
func TestFallbackDedupKeyPrefersEventID(t *testing.T) {
	occurredAt := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	first := fallbackDedupKey(ProcessEventInput{
		ProviderEventID:       "evt_1",
		ProviderTransactionID: "py_1",
		EventType:             "payment.succeeded",
		OccurredAt:            occurredAt,
	})
	second := fallbackDedupKey(ProcessEventInput{
		ProviderEventID:       "evt_2",
		ProviderTransactionID: "py_1",
		EventType:             "payment.succeeded",
		OccurredAt:            occurredAt,
	})
	if first == second {
		t.Error("dedup key did not change for different event IDs")
	}
}

type fakeModificationRecorder struct {
	input payment.RecordModificationInput
	calls int
}

func (f *fakeModificationRecorder) RecordModification(_ context.Context, _ repository.Tenant, input payment.RecordModificationInput) (domain.Modification, error) {
	f.input = input
	f.calls++
	return domain.Modification{ID: uuid.New(), ProviderTransactionID: input.ProviderTransactionID}, nil
}

func TestProcessAcceptedEventRecordsModification(t *testing.T) {
	store := newFakeEventStore()
	store.transaction = eventTransaction()
	recorder := &fakeModificationRecorder{}
	service := NewEventService(store, recorder)
	tenant, _ := repository.NewTenant(uuid.New())

	payload := []byte(`{
		"status":"SUCCEEDED",
		"provider_transaction_id":"py_1",
		"modification":{
			"provider_modification_id":"rf_1",
			"type":"refund",
			"amount_minor":500,
			"currency":"IDR",
			"status":"succeeded",
			"occurred_at":"2026-12-13T10:00:00Z",
			"original_reference":"py_1"
		}
	}`)
	accepted, err := service.AcceptEvent(context.Background(), tenant, ProcessEventInput{
		ProviderAccountID:     store.transaction.ProviderAccountID,
		ProviderCode:          "beta",
		ProviderEventID:       "evt-modification",
		EventType:             "payment.refunded",
		ProviderTransactionID: "py_1",
		StatusRaw:             "SUCCEEDED",
		Payload:               payload,
		OccurredAt:            time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("AcceptEvent() error = %v", err)
	}
	if _, err := service.ProcessAcceptedEvent(context.Background(), tenant, accepted.EventID); err != nil {
		t.Fatalf("ProcessAcceptedEvent() error = %v", err)
	}
	if recorder.calls != 1 {
		t.Fatalf("recorder calls = %d, want 1", recorder.calls)
	}
	if recorder.input.ProviderModificationID != "rf_1" || recorder.input.Type != domain.ModificationTypeRefund || recorder.input.AmountMinor != 500 {
		t.Errorf("recorded modification = %+v", recorder.input)
	}
}
