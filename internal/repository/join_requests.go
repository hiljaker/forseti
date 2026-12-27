package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository/sqlcgen"
)

var ErrJoinRequestReviewed = errors.New("repository: join request already reviewed")

type CreateJoinRequestParams struct {
	Tenant       Tenant
	Email        string
	Name         string
	PasswordHash string
	Audit        AuditInfo
}

func (r *Repository) CreateJoinRequest(ctx context.Context, params CreateJoinRequestParams) (domain.JoinRequest, error) {
	id, err := newID()
	if err != nil {
		return domain.JoinRequest{}, err
	}

	var request domain.JoinRequest
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		row, err := queries.CreateJoinRequest(ctx, sqlcgen.CreateJoinRequestParams{
			ID:             id,
			OrganizationID: params.Tenant.OrganizationID(),
			Email:          params.Email,
			Name:           params.Name,
			PasswordHash:   params.PasswordHash,
			Status:         string(domain.JoinRequestStatusPending),
		})
		if err != nil {
			return mapError(err)
		}
		request = joinRequestFromRow(row)

		after, err := json.Marshal(joinRequestAuditPayload(request))
		if err != nil {
			return fmt.Errorf("marshal join request audit: %w", err)
		}
		return r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionJoinRequestCreate,
			EntityType: auditEntityJoinRequest,
			EntityID:   request.ID,
			After:      after,
		})
	})
	if err != nil {
		return domain.JoinRequest{}, err
	}
	return request, nil
}

func (r *Repository) GetPendingJoinRequestByEmail(ctx context.Context, tenant Tenant, email string) (domain.JoinRequest, error) {
	row, err := r.queries.GetPendingJoinRequestByEmail(ctx, sqlcgen.GetPendingJoinRequestByEmailParams{
		OrganizationID: tenant.OrganizationID(),
		Email:          email,
	})
	if err != nil {
		return domain.JoinRequest{}, mapError(err)
	}
	return joinRequestFromRow(row), nil
}

func (r *Repository) ListPendingJoinRequests(ctx context.Context, tenant Tenant, limit int) ([]domain.JoinRequest, error) {
	if limit < 1 {
		limit = 50
	}

	rows, err := r.queries.ListPendingJoinRequests(ctx, sqlcgen.ListPendingJoinRequestsParams{
		OrganizationID: tenant.OrganizationID(),
		Limit:          int32FromInt(limit),
	})
	if err != nil {
		return nil, mapError(err)
	}

	requests := make([]domain.JoinRequest, 0, len(rows))
	for _, row := range rows {
		requests = append(requests, joinRequestFromRow(row))
	}
	return requests, nil
}

type ApproveJoinRequestParams struct {
	Tenant    Tenant
	RequestID uuid.UUID
	Role      domain.RoleName
	Audit     AuditInfo
}

type ApproveJoinRequestResult struct {
	Request domain.JoinRequest
	User    domain.User
}

func (r *Repository) ApproveJoinRequest(ctx context.Context, params ApproveJoinRequestParams) (ApproveJoinRequestResult, error) {
	userID, err := newID()
	if err != nil {
		return ApproveJoinRequestResult{}, err
	}

	var result ApproveJoinRequestResult
	err = r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		beforeRow, err := queries.GetJoinRequestForUpdate(ctx, sqlcgen.GetJoinRequestForUpdateParams{
			ID:             params.RequestID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		before := joinRequestFromRow(beforeRow)
		if before.Status != domain.JoinRequestStatusPending {
			return ErrJoinRequestReviewed
		}

		if _, err := queries.GetUserByEmail(ctx, sqlcgen.GetUserByEmailParams{
			OrganizationID: params.Tenant.OrganizationID(),
			Email:          before.Email,
		}); err == nil {
			return fmt.Errorf("%w: user already exists", ErrConflict)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return mapError(err)
		}

		role, err := queries.GetRoleByName(ctx, string(params.Role))
		if err != nil {
			return mapError(err)
		}

		userRow, err := queries.CreateUser(ctx, sqlcgen.CreateUserParams{
			ID:             userID,
			OrganizationID: params.Tenant.OrganizationID(),
			Email:          before.Email,
			PasswordHash:   before.PasswordHash,
			Name:           before.Name,
			Status:         string(domain.UserStatusActive),
		})
		if err != nil {
			return mapError(err)
		}
		user := userFromRow(userRow)

		if err := queries.AssignUserRole(ctx, sqlcgen.AssignUserRoleParams{
			UserID: user.ID,
			RoleID: role.ID,
		}); err != nil {
			return mapError(err)
		}

		approvedRow, err := queries.ApproveJoinRequest(ctx, sqlcgen.ApproveJoinRequestParams{
			ID:             params.RequestID,
			OrganizationID: params.Tenant.OrganizationID(),
			AssignedRole:   nullableText(string(params.Role)),
			ReviewedBy:     nullableUUID(params.Audit.ActorID),
		})
		if err != nil {
			return mapError(err)
		}
		approved := joinRequestFromRow(approvedRow)

		beforePayload, err := json.Marshal(joinRequestAuditPayload(before))
		if err != nil {
			return fmt.Errorf("marshal join request audit before: %w", err)
		}
		afterPayload, err := json.Marshal(joinRequestAuditPayload(approved))
		if err != nil {
			return fmt.Errorf("marshal join request audit after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionJoinRequestApprove,
			EntityType: auditEntityJoinRequest,
			EntityID:   approved.ID,
			Before:     beforePayload,
			After:      afterPayload,
		}); err != nil {
			return err
		}

		userPayload, err := json.Marshal(userAuditPayload(user))
		if err != nil {
			return fmt.Errorf("marshal user audit: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionUserCreate,
			EntityType: auditEntityUser,
			EntityID:   user.ID,
			After:      userPayload,
		}); err != nil {
			return err
		}

		result = ApproveJoinRequestResult{Request: approved, User: user}
		return nil
	})
	if err != nil {
		return ApproveJoinRequestResult{}, err
	}
	return result, nil
}

type RejectJoinRequestParams struct {
	Tenant    Tenant
	RequestID uuid.UUID
	Audit     AuditInfo
}

func (r *Repository) RejectJoinRequest(ctx context.Context, params RejectJoinRequestParams) (domain.JoinRequest, error) {
	var result domain.JoinRequest
	err := r.withTx(ctx, func(queries *sqlcgen.Queries) error {
		beforeRow, err := queries.GetJoinRequestForUpdate(ctx, sqlcgen.GetJoinRequestForUpdateParams{
			ID:             params.RequestID,
			OrganizationID: params.Tenant.OrganizationID(),
		})
		if err != nil {
			return mapError(err)
		}
		before := joinRequestFromRow(beforeRow)
		if before.Status != domain.JoinRequestStatusPending {
			return ErrJoinRequestReviewed
		}

		rejectedRow, err := queries.RejectJoinRequest(ctx, sqlcgen.RejectJoinRequestParams{
			ID:             params.RequestID,
			OrganizationID: params.Tenant.OrganizationID(),
			ReviewedBy:     nullableUUID(params.Audit.ActorID),
		})
		if err != nil {
			return mapError(err)
		}
		rejected := joinRequestFromRow(rejectedRow)

		beforePayload, err := json.Marshal(joinRequestAuditPayload(before))
		if err != nil {
			return fmt.Errorf("marshal join request audit before: %w", err)
		}
		afterPayload, err := json.Marshal(joinRequestAuditPayload(rejected))
		if err != nil {
			return fmt.Errorf("marshal join request audit after: %w", err)
		}
		if err := r.createAuditEvent(ctx, queries, CreateAuditEventParams{
			Tenant:     params.Tenant,
			Audit:      params.Audit,
			Action:     auditActionJoinRequestReject,
			EntityType: auditEntityJoinRequest,
			EntityID:   rejected.ID,
			Before:     beforePayload,
			After:      afterPayload,
		}); err != nil {
			return err
		}

		result = rejected
		return nil
	})
	if err != nil {
		return domain.JoinRequest{}, err
	}
	return result, nil
}

func joinRequestFromRow(row sqlcgen.OrganizationJoinRequest) domain.JoinRequest {
	var assignedRole *domain.RoleName
	if text := textPtr(row.AssignedRole); text != nil {
		role := domain.RoleName(*text)
		assignedRole = &role
	}
	return domain.JoinRequest{
		ID:             row.ID,
		OrganizationID: row.OrganizationID,
		Email:          row.Email,
		Name:           row.Name,
		PasswordHash:   row.PasswordHash,
		Status:         domain.JoinRequestStatus(row.Status),
		AssignedRole:   assignedRole,
		RequestedAt:    row.RequestedAt.Time.UTC(),
		ReviewedBy:     uuidPtr(row.ReviewedBy),
		ReviewedAt:     timePtr(row.ReviewedAt),
	}
}

type joinRequestAudit struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	Email          string     `json:"email"`
	Name           string     `json:"name"`
	Status         string     `json:"status"`
	AssignedRole   *string    `json:"assigned_role,omitempty"`
	RequestedAt    time.Time  `json:"requested_at"`
	ReviewedBy     *uuid.UUID `json:"reviewed_by,omitempty"`
	ReviewedAt     *time.Time `json:"reviewed_at,omitempty"`
}

func joinRequestAuditPayload(request domain.JoinRequest) joinRequestAudit {
	var assignedRole *string
	if request.AssignedRole != nil {
		value := string(*request.AssignedRole)
		assignedRole = &value
	}
	return joinRequestAudit{
		ID:             request.ID,
		OrganizationID: request.OrganizationID,
		Email:          request.Email,
		Name:           request.Name,
		Status:         string(request.Status),
		AssignedRole:   assignedRole,
		RequestedAt:    request.RequestedAt,
		ReviewedBy:     request.ReviewedBy,
		ReviewedAt:     request.ReviewedAt,
	}
}
