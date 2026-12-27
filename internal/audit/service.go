package audit

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

var errInvalidCursor = errors.New("audit: invalid cursor")

const (
	defaultLimit = 50
	maxLimit     = 200
)

type Store interface {
	ListAuditEvents(ctx context.Context, params repository.ListAuditEventsParams) ([]domain.AuditEvent, error)
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

type FieldError struct {
	Field   string
	Message string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	return "audit: validation failed"
}

type Filter struct {
	EntityType string
	EntityID   *uuid.UUID
	ActorID    *uuid.UUID
	Action     string
	From       *time.Time
	To         *time.Time
	Cursor     string
	Limit      int
}

type Result struct {
	Events     []domain.AuditEvent
	NextCursor string
}

func (s *Service) List(ctx context.Context, tenant repository.Tenant, filter Filter) (Result, error) {
	limit := filter.Limit
	fields := make([]FieldError, 0, 2)
	if limit == 0 {
		limit = defaultLimit
	}
	if limit < 1 || limit > maxLimit {
		fields = append(fields, FieldError{Field: "limit", Message: "must be between 1 and 200"})
	}
	if filter.From != nil && filter.To != nil && filter.From.After(*filter.To) {
		fields = append(fields, FieldError{Field: "from", Message: "must not be after to"})
	}

	var beforeCreatedAt *time.Time
	var beforeID *uuid.UUID
	if strings.TrimSpace(filter.Cursor) != "" {
		createdAt, id, err := decodeCursor(filter.Cursor)
		if err != nil {
			fields = append(fields, FieldError{Field: "cursor", Message: "is invalid"})
		} else {
			beforeCreatedAt = &createdAt
			beforeID = &id
		}
	}
	if len(fields) > 0 {
		return Result{}, &ValidationError{Fields: fields}
	}

	events, err := s.store.ListAuditEvents(ctx, repository.ListAuditEventsParams{
		Tenant:          tenant,
		EntityType:      strings.TrimSpace(filter.EntityType),
		EntityID:        filter.EntityID,
		ActorID:         filter.ActorID,
		Action:          strings.TrimSpace(filter.Action),
		From:            filter.From,
		To:              filter.To,
		BeforeCreatedAt: beforeCreatedAt,
		BeforeID:        beforeID,
		Limit:           limit + 1,
	})
	if err != nil {
		return Result{}, err
	}

	result := Result{Events: events}
	if len(events) > limit {
		result.Events = events[:limit]
		last := result.Events[len(result.Events)-1]
		result.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return result, nil
}

func encodeCursor(createdAt time.Time, id uuid.UUID) string {
	value := createdAt.UTC().Format(time.RFC3339Nano) + "|" + id.String()
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

func decodeCursor(cursor string) (time.Time, uuid.UUID, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, uuid.Nil, errInvalidCursor
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return time.Time{}, uuid.Nil, err
	}
	return createdAt, id, nil
}
