package audit

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

type fakeStore struct {
	events []domain.AuditEvent
	params repository.ListAuditEventsParams
	err    error
}

func (s *fakeStore) ListAuditEvents(_ context.Context, params repository.ListAuditEventsParams) ([]domain.AuditEvent, error) {
	s.params = params
	return s.events, s.err
}

func testTenant(t *testing.T) repository.Tenant {
	t.Helper()
	tenant, err := repository.NewTenant(uuid.New())
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	return tenant
}

func TestListDefaultsAndPagination(t *testing.T) {
	now := time.Now().UTC()
	events := make([]domain.AuditEvent, 0, 51)
	for i := 0; i < 51; i++ {
		events = append(events, domain.AuditEvent{
			ID:        uuid.New(),
			CreatedAt: now.Add(-time.Duration(i) * time.Second),
		})
	}
	store := &fakeStore{events: events}
	service := NewService(store)

	result, err := service.List(context.Background(), testTenant(t), Filter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result.Events) != defaultLimit {
		t.Errorf("events = %d, want %d", len(result.Events), defaultLimit)
	}
	if result.NextCursor == "" {
		t.Error("NextCursor is empty, want cursor")
	}
	if store.params.Limit != defaultLimit+1 {
		t.Errorf("store limit = %d, want %d", store.params.Limit, defaultLimit+1)
	}

	createdAt, id, err := decodeCursor(result.NextCursor)
	if err != nil {
		t.Fatalf("decodeCursor() error = %v", err)
	}
	if !createdAt.Equal(result.Events[len(result.Events)-1].CreatedAt) || id != result.Events[len(result.Events)-1].ID {
		t.Error("cursor does not point to last returned event")
	}
}

func TestListValidation(t *testing.T) {
	service := NewService(&fakeStore{})

	_, err := service.List(context.Background(), testTenant(t), Filter{Cursor: "not-base64"})
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	if len(validation.Fields) != 1 || validation.Fields[0].Field != "cursor" {
		t.Errorf("fields = %+v, want cursor", validation.Fields)
	}

	from := time.Now()
	to := from.Add(-time.Hour)
	_, err = service.List(context.Background(), testTenant(t), Filter{From: &from, To: &to})
	if !errors.As(err, &validation) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
}
