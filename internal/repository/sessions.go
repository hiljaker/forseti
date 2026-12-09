package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forseti/internal/domain"
	"github.com/hiljaker/forseti/internal/repository/sqlcgen"
)

type CreateSessionParams struct {
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	TokenHash      string
	ExpiresAt      time.Time
}

func (r *Repository) CreateSession(ctx context.Context, params CreateSessionParams) (domain.Session, error) {
	id, err := newID()
	if err != nil {
		return domain.Session{}, err
	}

	row, err := r.queries.CreateSession(ctx, sqlcgen.CreateSessionParams{
		ID:             id,
		OrganizationID: params.OrganizationID,
		UserID:         params.UserID,
		TokenHash:      params.TokenHash,
		ExpiresAt:      pgtype.Timestamptz{Time: params.ExpiresAt, Valid: true},
	})
	if err != nil {
		return domain.Session{}, mapError(err)
	}

	return sessionFromRow(row), nil
}

func (r *Repository) GetSessionByTokenHash(ctx context.Context, tokenHash string) (domain.Session, error) {
	row, err := r.queries.GetSessionByTokenHash(ctx, tokenHash)
	if err != nil {
		return domain.Session{}, mapError(err)
	}
	return sessionFromRow(row), nil
}

func (r *Repository) RevokeSession(ctx context.Context, tokenHash string) error {
	if err := r.queries.RevokeSession(ctx, tokenHash); err != nil {
		return mapError(err)
	}
	return nil
}

func sessionFromRow(row sqlcgen.Session) domain.Session {
	return domain.Session{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		UserID:         row.UserID,
		TokenHash:      row.TokenHash,
		CreatedAt:      row.CreatedAt.Time.UTC(),
		ExpiresAt:      row.ExpiresAt.Time.UTC(),
	}
}
