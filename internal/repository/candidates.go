package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

var ErrCandidateNotOpen = errors.New("repository: candidate is not open")

type CreateCandidateParams struct {
	Tenant          Tenant
	RunID           uuid.UUID
	Layer           domain.RuleLayer
	LeftEntityType  domain.CandidateEntityType
	LeftEntityID    uuid.UUID
	RightEntityType domain.CandidateEntityType
	RightEntityID   uuid.UUID
	Score           float64
	Evidence        json.RawMessage
	RuleID          *uuid.UUID
	RuleVersion     *int
}

func (r *Repository) CreateCandidate(ctx context.Context, params CreateCandidateParams) (domain.CandidateMatch, error) {
	id, err := newID()
	if err != nil {
		return domain.CandidateMatch{}, err
	}
	score, err := numericFromFloat(params.Score)
	if err != nil {
		return domain.CandidateMatch{}, err
	}
	evidence := params.Evidence
	if len(evidence) == 0 {
		evidence = json.RawMessage(`{}`)
	}
	row, err := r.queries.CreateCandidateIfAbsent(ctx, sqlcgen.CreateCandidateIfAbsentParams{
		ID:              id,
		OrganizationID:  params.Tenant.OrganizationID(),
		RunID:           params.RunID,
		Layer:           string(params.Layer),
		LeftEntityType:  string(params.LeftEntityType),
		LeftEntityID:    params.LeftEntityID,
		RightEntityType: string(params.RightEntityType),
		RightEntityID:   params.RightEntityID,
		Score:           score,
		Evidence:        evidence,
		RuleID:          nullableUUID(params.RuleID),
		RuleVersion:     nullableInt4(params.RuleVersion),
		Status:          string(domain.CandidateStatusOpen),
	})
	if err != nil {
		return domain.CandidateMatch{}, mapError(err)
	}
	return candidateFromRow(row), nil
}

func (r *Repository) GetCandidate(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.CandidateMatch, error) {
	row, err := r.queries.GetCandidate(ctx, sqlcgen.GetCandidateParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.CandidateMatch{}, mapError(err)
	}
	return candidateFromRow(row), nil
}

type ListCandidatesParams struct {
	Tenant            Tenant
	Status            string
	RunID             *uuid.UUID
	ExpectedPaymentID *uuid.UUID
	Limit             int
}

func (r *Repository) ListCandidates(ctx context.Context, params ListCandidatesParams) ([]domain.CandidateMatch, error) {
	limit := params.Limit
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := r.queries.ListCandidates(ctx, sqlcgen.ListCandidatesParams{
		OrganizationID:    params.Tenant.OrganizationID(),
		Status:            nullableText(params.Status),
		RunID:             nullableUUID(params.RunID),
		ExpectedPaymentID: nullableUUID(params.ExpectedPaymentID),
		Limit:             int32FromInt(limit),
	})
	if err != nil {
		return nil, mapError(err)
	}
	candidates := make([]domain.CandidateMatch, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, candidateFromRow(row))
	}
	return candidates, nil
}

func (r *Repository) LockCandidate(ctx context.Context, tenant Tenant, id uuid.UUID) (domain.CandidateMatch, error) {
	row, err := r.queries.LockCandidate(ctx, sqlcgen.LockCandidateParams{
		ID:             id,
		OrganizationID: tenant.OrganizationID(),
	})
	if err != nil {
		return domain.CandidateMatch{}, mapError(err)
	}
	return candidateFromRow(row), nil
}

func (r *Repository) UpdateCandidateStatus(ctx context.Context, tenant Tenant, id uuid.UUID, status domain.CandidateStatus, resultGroupID, resultAllocationID *uuid.UUID) (domain.CandidateMatch, error) {
	row, err := r.queries.UpdateCandidateStatus(ctx, sqlcgen.UpdateCandidateStatusParams{
		ID:                 id,
		OrganizationID:     tenant.OrganizationID(),
		Status:             string(status),
		ResultMatchGroupID: nullableUUID(resultGroupID),
		ResultAllocationID: nullableUUID(resultAllocationID),
	})
	if err != nil {
		return domain.CandidateMatch{}, mapError(err)
	}
	return candidateFromRow(row), nil
}

func (r *Repository) RejectCandidate(ctx context.Context, tenant Tenant, id uuid.UUID, audit AuditInfo) (domain.CandidateMatch, error) {
	var candidate domain.CandidateMatch
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.LockCandidate(ctx, sqlcgen.LockCandidateParams{
			ID:             id,
			OrganizationID: tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		current := candidateFromRow(row)
		if current.Status != domain.CandidateStatusOpen {
			return ErrCandidateNotOpen
		}
		row, err = queries.UpdateCandidateStatus(ctx, sqlcgen.UpdateCandidateStatusParams{
			ID:             id,
			OrganizationID: tenant.OrganizationID(),
			Status:         string(domain.CandidateStatusRejected),
		})
		if err != nil {
			return mapError(err)
		}
		candidate = candidateFromRow(row)
		after, err := json.Marshal(candidateAuditPayload(candidate))
		if err != nil {
			return fmt.Errorf("marshal candidate audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     tenant,
			Audit:      audit,
			Action:     auditActionCandidateReject,
			EntityType: auditEntityCandidate,
			EntityID:   candidate.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.CandidateMatch{}, err
	}
	return candidate, nil
}

func (r *Repository) ExpireOpenCandidateByPair(ctx context.Context, tenant Tenant, expectedPaymentID, providerTransactionID uuid.UUID) error {
	return mapError(r.queries.ExpireOpenCandidateByPair(ctx, sqlcgen.ExpireOpenCandidateByPairParams{
		OrganizationID: tenant.OrganizationID(),
		LeftEntityID:   expectedPaymentID,
		RightEntityID:  providerTransactionID,
	}))
}

func (r *Repository) CountOpenCandidatesForRun(ctx context.Context, tenant Tenant, runID uuid.UUID) (int, error) {
	count, err := r.queries.CountOpenCandidatesForRun(ctx, sqlcgen.CountOpenCandidatesForRunParams{
		OrganizationID: tenant.OrganizationID(),
		RunID:          runID,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return count, nil
}

func (r *Repository) SumAllocationsForExpectedPayment(ctx context.Context, tenant Tenant, expectedPaymentID uuid.UUID) (int64, error) {
	total, err := r.queries.SumAllocationsForExpectedPayment(ctx, sqlcgen.SumAllocationsForExpectedPaymentParams{
		OrganizationID:    tenant.OrganizationID(),
		ExpectedPaymentID: expectedPaymentID,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return total, nil
}

func (r *Repository) SumAllocationsForTransaction(ctx context.Context, tenant Tenant, providerTransactionID uuid.UUID) (int64, error) {
	total, err := r.queries.SumAllocationsForTransaction(ctx, sqlcgen.SumAllocationsForTransactionParams{
		OrganizationID:        tenant.OrganizationID(),
		ProviderTransactionID: providerTransactionID,
	})
	if err != nil {
		return 0, mapError(err)
	}
	return total, nil
}

func candidateFromRow(row sqlcgen.CandidateMatch) domain.CandidateMatch {
	score := 0.0
	if value, err := row.Score.Float64Value(); err == nil && value.Valid {
		score = value.Float64
	}
	candidate := domain.CandidateMatch{
		ID:                 row.ID,
		OrganizationID:     row.OrganizationID,
		RunID:              row.RunID,
		Layer:              domain.RuleLayer(row.Layer),
		LeftEntityType:     domain.CandidateEntityType(row.LeftEntityType),
		LeftEntityID:       row.LeftEntityID,
		RightEntityType:    domain.CandidateEntityType(row.RightEntityType),
		RightEntityID:      row.RightEntityID,
		Score:              score,
		Evidence:           json.RawMessage(row.Evidence),
		ResultMatchGroupID: uuidPtr(row.ResultMatchGroupID),
		ResultAllocationID: uuidPtr(row.ResultAllocationID),
		Status:             domain.CandidateStatus(row.Status),
		CreatedAt:          row.CreatedAt.Time.UTC(),
	}
	candidate.RuleID = uuidPtr(row.RuleID)
	if row.RuleVersion.Valid {
		value := int(row.RuleVersion.Int32)
		candidate.RuleVersion = &value
	}
	return candidate
}

func numericFromFloat(value float64) (pgtype.Numeric, error) {
	var numeric pgtype.Numeric
	if err := numeric.Scan(fmt.Sprintf("%.2f", value)); err != nil {
		return numeric, fmt.Errorf("encode numeric: %w", err)
	}
	return numeric, nil
}

type candidateAudit struct {
	ID                 uuid.UUID       `json:"id"`
	RunID              uuid.UUID       `json:"run_id"`
	LeftEntityType     string          `json:"left_entity_type"`
	LeftEntityID       uuid.UUID       `json:"left_entity_id"`
	RightEntityType    string          `json:"right_entity_type"`
	RightEntityID      uuid.UUID       `json:"right_entity_id"`
	Score              float64         `json:"score"`
	Status             string          `json:"status"`
	RuleID             *uuid.UUID      `json:"rule_id,omitempty"`
	RuleVersion        *int            `json:"rule_version,omitempty"`
	ResultAllocationID *uuid.UUID      `json:"result_allocation_id,omitempty"`
	Evidence           json.RawMessage `json:"evidence"`
}

func candidateAuditPayload(candidate domain.CandidateMatch) candidateAudit {
	return candidateAudit{
		ID:                 candidate.ID,
		RunID:              candidate.RunID,
		LeftEntityType:     string(candidate.LeftEntityType),
		LeftEntityID:       candidate.LeftEntityID,
		RightEntityType:    string(candidate.RightEntityType),
		RightEntityID:      candidate.RightEntityID,
		Score:              candidate.Score,
		Status:             string(candidate.Status),
		RuleID:             candidate.RuleID,
		RuleVersion:        candidate.RuleVersion,
		ResultAllocationID: candidate.ResultAllocationID,
		Evidence:           candidate.Evidence,
	}
}
