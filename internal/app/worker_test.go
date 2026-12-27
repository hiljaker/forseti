package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/platform/observability"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeProcessor struct {
	importID uuid.UUID
	tenant   repository.Tenant
	called   bool
	err      error
}

func (f *fakeProcessor) ProcessImport(_ context.Context, tenant repository.Tenant, importID uuid.UUID) error {
	f.tenant = tenant
	f.importID = importID
	f.called = true
	return f.err
}

type fakeConsumer struct {
	routingKey string
	body       []byte
}

func (f *fakeConsumer) Consume(_ context.Context, handler func(string, []byte) error) error {
	return handler(f.routingKey, f.body)
}

type fakeEventProcessor struct {
	eventID uuid.UUID
	tenant  repository.Tenant
	called  bool
	err     error
}

func (f *fakeEventProcessor) ProcessAcceptedEvent(_ context.Context, tenant repository.Tenant, eventID uuid.UUID) error {
	f.tenant = tenant
	f.eventID = eventID
	f.called = true
	return f.err
}

type fakeProviderSyncProcessor struct {
	providerAccountID uuid.UUID
	tenant            repository.Tenant
	called            bool
	err               error
}

func (f *fakeProviderSyncProcessor) Process(_ context.Context, tenant repository.Tenant, providerAccountID uuid.UUID) error {
	f.tenant = tenant
	f.providerAccountID = providerAccountID
	f.called = true
	return f.err
}

type fakeMatchingRunProcessor struct {
	runID  uuid.UUID
	tenant repository.Tenant
	called bool
	err    error
}

func (f *fakeMatchingRunProcessor) ProcessRun(_ context.Context, tenant repository.Tenant, runID uuid.UUID) error {
	f.tenant = tenant
	f.runID = runID
	f.called = true
	return f.err
}

func TestRunWorkerHandlesImportMessage(t *testing.T) {
	importID := uuid.New()
	orgID := uuid.New()
	body, err := json.Marshal(map[string]string{
		"import_id":       importID.String(),
		"organization_id": orgID.String(),
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	processor := &fakeProcessor{}
	if err := RunWorker(context.Background(), WorkerDependencies{
		Consumer:       &fakeConsumer{routingKey: "import.received", body: body},
		Processor:      processor,
		EventProcessor: &fakeEventProcessor{},
		ProviderSync:   &fakeProviderSyncProcessor{},
		MatchingRun:    &fakeMatchingRunProcessor{},
	}); err != nil {
		t.Fatalf("RunWorker() error = %v", err)
	}
	if !processor.called {
		t.Fatal("processor was not called")
	}
	if processor.importID != importID {
		t.Errorf("import id = %s, want %s", processor.importID, importID)
	}
	if processor.tenant.OrganizationID() != orgID {
		t.Errorf("org id = %s, want %s", processor.tenant.OrganizationID(), orgID)
	}
}

func TestRunWorkerHandlesWebhookMessage(t *testing.T) {
	eventID := uuid.New()
	orgID := uuid.New()
	body, err := json.Marshal(map[string]string{
		"event_id":        eventID.String(),
		"organization_id": orgID.String(),
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	processor := &fakeEventProcessor{}
	if err := RunWorker(context.Background(), WorkerDependencies{
		Consumer:       &fakeConsumer{routingKey: "webhook.received", body: body},
		Processor:      &fakeProcessor{},
		EventProcessor: processor,
		ProviderSync:   &fakeProviderSyncProcessor{},
		MatchingRun:    &fakeMatchingRunProcessor{},
	}); err != nil {
		t.Fatalf("RunWorker() error = %v", err)
	}
	if !processor.called || processor.eventID != eventID || processor.tenant.OrganizationID() != orgID {
		t.Errorf("processor = %+v", processor)
	}
}

func TestRunWorkerHandlesProviderSyncMessage(t *testing.T) {
	accountID := uuid.New()
	orgID := uuid.New()
	body, err := json.Marshal(map[string]string{
		"provider_account_id": accountID.String(),
		"organization_id":     orgID.String(),
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	processor := &fakeProviderSyncProcessor{}
	if err := RunWorker(context.Background(), WorkerDependencies{
		Consumer:       &fakeConsumer{routingKey: "provider.sync.requested", body: body},
		Processor:      &fakeProcessor{},
		EventProcessor: &fakeEventProcessor{},
		ProviderSync:   processor,
		MatchingRun:    &fakeMatchingRunProcessor{},
	}); err != nil {
		t.Fatalf("RunWorker() error = %v", err)
	}
	if !processor.called || processor.providerAccountID != accountID || processor.tenant.OrganizationID() != orgID {
		t.Errorf("processor = %+v", processor)
	}
}

func TestRunWorkerHandlesMatchingRunMessage(t *testing.T) {
	runID := uuid.New()
	orgID := uuid.New()
	body, err := json.Marshal(map[string]string{
		"run_id":          runID.String(),
		"organization_id": orgID.String(),
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	processor := &fakeMatchingRunProcessor{}
	if err := RunWorker(context.Background(), WorkerDependencies{
		Consumer:       &fakeConsumer{routingKey: "matching.run.requested", body: body},
		Processor:      &fakeProcessor{},
		EventProcessor: &fakeEventProcessor{},
		ProviderSync:   &fakeProviderSyncProcessor{},
		MatchingRun:    processor,
	}); err != nil {
		t.Fatalf("RunWorker() error = %v", err)
	}
	if !processor.called || processor.runID != runID || processor.tenant.OrganizationID() != orgID {
		t.Errorf("processor = %+v", processor)
	}
}

func TestHandleImportMessageInvalidPayload(t *testing.T) {
	processor := &fakeProcessor{}
	if err := handleImportMessage(context.Background(), nil, observability.NewWorkerMetrics(), processor, []byte("not-json")); err != nil {
		t.Fatalf("handleImportMessage() error = %v", err)
	}
	if processor.called {
		t.Error("processor called for invalid payload")
	}
}
