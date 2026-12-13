package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forseti/internal/platform/observability"
	"github.com/hiljaker/forseti/internal/repository"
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
	body []byte
}

func (f *fakeConsumer) Consume(_ context.Context, handler func([]byte) error) error {
	return handler(f.body)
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
		Consumer:  &fakeConsumer{body: body},
		Processor: processor,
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

func TestHandleImportMessageInvalidPayload(t *testing.T) {
	processor := &fakeProcessor{}
	if err := handleImportMessage(context.Background(), nil, observability.NewWorkerMetrics(), processor, []byte("not-json")); err != nil {
		t.Fatalf("handleImportMessage() error = %v", err)
	}
	if processor.called {
		t.Error("processor called for invalid payload")
	}
}
