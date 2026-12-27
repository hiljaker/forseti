package repository_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/hiljaker/forsetti/internal/domain"
	"github.com/hiljaker/forsetti/internal/repository"
)

func TestCreateOrganizationWithOwner(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	slug := "owner-" + uuid.NewString()
	audit := repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "req-register"}

	organization, user, err := repo.CreateOrganizationWithOwner(ctx, repository.CreateOrganizationWithOwnerParams{
		OrganizationName:  "PT Baru",
		OrganizationSlug:  slug,
		OwnerEmail:        "owner@example.test",
		OwnerName:         "Owner Baru",
		OwnerPasswordHash: "hash-placeholder",
	}, audit)
	if err != nil {
		t.Fatalf("CreateOrganizationWithOwner() error = %v", err)
	}
	if organization.Slug != slug || organization.Name != "PT Baru" {
		t.Errorf("organization = %+v", organization)
	}
	if user.ID == uuid.Nil || user.OrganizationID != organization.ID || user.Email != "owner@example.test" {
		t.Errorf("user = %+v", user)
	}
	if user.IsOnboardingComplete() {
		t.Error("new owner should have incomplete onboarding")
	}

	tenant, err := repository.NewTenant(organization.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}
	roles, err := repo.ListRolesByUser(ctx, tenant, user.ID)
	if err != nil {
		t.Fatalf("ListRolesByUser() error = %v", err)
	}
	if len(roles) != 1 || roles[0].Name != domain.RoleAdmin {
		t.Errorf("roles = %+v, want admin", roles)
	}

	events, err := repo.ListAuditEvents(ctx, repository.ListAuditEventsParams{Tenant: tenant, Limit: 20})
	if err != nil {
		t.Fatalf("ListAuditEvents() error = %v", err)
	}
	actions := make(map[string]bool, len(events))
	for _, event := range events {
		actions[event.Action] = true
		if event.ActorType != domain.AuditActorSystem {
			t.Errorf("event %s actor = %q, want system", event.Action, event.ActorType)
		}
	}
	if !actions["organization.create"] || !actions["user.create"] {
		t.Errorf("audit actions = %v, want organization.create and user.create", actions)
	}

	if _, _, err := repo.CreateOrganizationWithOwner(ctx, repository.CreateOrganizationWithOwnerParams{
		OrganizationName:  "Duplicate",
		OrganizationSlug:  slug,
		OwnerEmail:        "other@example.test",
		OwnerName:         "Other",
		OwnerPasswordHash: "hash-placeholder",
	}, audit); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("duplicate slug error = %v, want ErrConflict", err)
	}
}

func TestCompleteUserOnboarding(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()
	audit := repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "req-onboarding"}

	organization, user, err := repo.CreateOrganizationWithOwner(ctx, repository.CreateOrganizationWithOwnerParams{
		OrganizationName:  "PT Onboarding",
		OrganizationSlug:  "onboarding-" + uuid.NewString(),
		OwnerEmail:        "owner@example.test",
		OwnerName:         "Owner",
		OwnerPasswordHash: "hash-placeholder",
	}, audit)
	if err != nil {
		t.Fatalf("CreateOrganizationWithOwner() error = %v", err)
	}
	tenant, err := repository.NewTenant(organization.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	updated, err := repo.CompleteUserOnboarding(ctx, tenant, user.ID, domain.CurrentOnboardingVersion)
	if err != nil {
		t.Fatalf("CompleteUserOnboarding() error = %v", err)
	}
	if !updated.IsOnboardingComplete() {
		t.Error("CompleteUserOnboarding() did not mark onboarding complete")
	}
	reloaded, err := repo.GetUserByID(ctx, tenant, user.ID)
	if err != nil {
		t.Fatalf("GetUserByID() error = %v", err)
	}
	if !reloaded.IsOnboardingComplete() || reloaded.OnboardingCompletedAt == nil {
		t.Errorf("reloaded user onboarding = %+v", reloaded)
	}
}

func TestJoinRequestLifecycle(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	organization, owner, err := repo.CreateOrganizationWithOwner(ctx, repository.CreateOrganizationWithOwnerParams{
		OrganizationName:  "PT Join",
		OrganizationSlug:  "join-" + uuid.NewString(),
		OwnerEmail:        "owner@example.test",
		OwnerName:         "Owner",
		OwnerPasswordHash: "hash-placeholder",
	}, repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "req-owner"})
	if err != nil {
		t.Fatalf("CreateOrganizationWithOwner() error = %v", err)
	}
	tenant, err := repository.NewTenant(organization.ID)
	if err != nil {
		t.Fatalf("NewTenant() error = %v", err)
	}

	created, err := repo.CreateJoinRequest(ctx, repository.CreateJoinRequestParams{
		Tenant:       tenant,
		Email:        "join@example.test",
		Name:         "Join User",
		PasswordHash: "hash-placeholder",
		Audit:        repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "req-join"},
	})
	if err != nil {
		t.Fatalf("CreateJoinRequest() error = %v", err)
	}
	if created.Status != domain.JoinRequestStatusPending || created.AssignedRole != nil {
		t.Errorf("created = %+v", created)
	}

	pending, err := repo.GetPendingJoinRequestByEmail(ctx, tenant, "join@example.test")
	if err != nil {
		t.Fatalf("GetPendingJoinRequestByEmail() error = %v", err)
	}
	if pending.ID != created.ID {
		t.Errorf("pending id = %s, want %s", pending.ID, created.ID)
	}

	if _, err := repo.CreateJoinRequest(ctx, repository.CreateJoinRequestParams{
		Tenant:       tenant,
		Email:        "join@example.test",
		Name:         "Join User",
		PasswordHash: "hash-placeholder",
		Audit:        repository.AuditInfo{ActorType: domain.AuditActorSystem, RequestID: "req-join-dup"},
	}); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("duplicate pending error = %v, want ErrConflict", err)
	}

	requests, err := repo.ListPendingJoinRequests(ctx, tenant, 50)
	if err != nil {
		t.Fatalf("ListPendingJoinRequests() error = %v", err)
	}
	if len(requests) != 1 || requests[0].ID != created.ID {
		t.Errorf("requests = %+v", requests)
	}

	approverID := owner.ID
	approveAudit := repository.AuditInfo{ActorType: domain.AuditActorUser, ActorID: &approverID, RequestID: "req-approve"}
	approved, err := repo.ApproveJoinRequest(ctx, repository.ApproveJoinRequestParams{
		Tenant:    tenant,
		RequestID: created.ID,
		Role:      domain.RoleSupervisor,
		Audit:     approveAudit,
	})
	if err != nil {
		t.Fatalf("ApproveJoinRequest() error = %v", err)
	}
	if approved.Request.Status != domain.JoinRequestStatusApproved ||
		approved.Request.AssignedRole == nil || *approved.Request.AssignedRole != domain.RoleSupervisor ||
		approved.Request.ReviewedBy == nil || *approved.Request.ReviewedBy != approverID {
		t.Errorf("approved = %+v", approved.Request)
	}

	member, err := repo.GetUserByEmail(ctx, tenant, "join@example.test")
	if err != nil {
		t.Fatalf("GetUserByEmail(member) error = %v", err)
	}
	if member.ID != approved.User.ID || member.Name != "Join User" {
		t.Errorf("member = %+v", member)
	}
	roles, err := repo.ListRolesByUser(ctx, tenant, member.ID)
	if err != nil {
		t.Fatalf("ListRolesByUser(member) error = %v", err)
	}
	if len(roles) != 1 || roles[0].Name != domain.RoleSupervisor {
		t.Errorf("member roles = %+v, want supervisor", roles)
	}

	if _, err := repo.GetPendingJoinRequestByEmail(ctx, tenant, "join@example.test"); !errors.Is(err, repository.ErrNotFound) {
		t.Errorf("pending after approve error = %v, want ErrNotFound", err)
	}
	if _, err := repo.ApproveJoinRequest(ctx, repository.ApproveJoinRequestParams{
		Tenant:    tenant,
		RequestID: created.ID,
		Role:      domain.RoleAnalyst,
		Audit:     approveAudit,
	}); !errors.Is(err, repository.ErrJoinRequestReviewed) {
		t.Errorf("approve twice error = %v, want ErrJoinRequestReviewed", err)
	}

	// Request untuk email yang sudah menjadi member harus ditolak saat approve.
	duplicateRequest, err := repo.CreateJoinRequest(ctx, repository.CreateJoinRequestParams{
		Tenant:       tenant,
		Email:        "join@example.test",
		Name:         "Join Again",
		PasswordHash: "hash-placeholder",
		Audit:        approveAudit,
	})
	if err != nil {
		t.Fatalf("CreateJoinRequest(duplicate email) error = %v", err)
	}
	if _, err := repo.ApproveJoinRequest(ctx, repository.ApproveJoinRequestParams{
		Tenant:    tenant,
		RequestID: duplicateRequest.ID,
		Role:      domain.RoleAnalyst,
		Audit:     approveAudit,
	}); !errors.Is(err, repository.ErrConflict) {
		t.Errorf("approve existing member error = %v, want ErrConflict", err)
	}

	// Reject flow.
	rejectRequest, err := repo.CreateJoinRequest(ctx, repository.CreateJoinRequestParams{
		Tenant:       tenant,
		Email:        "reject@example.test",
		Name:         "Reject User",
		PasswordHash: "hash-placeholder",
		Audit:        approveAudit,
	})
	if err != nil {
		t.Fatalf("CreateJoinRequest(reject) error = %v", err)
	}
	rejected, err := repo.RejectJoinRequest(ctx, repository.RejectJoinRequestParams{
		Tenant:    tenant,
		RequestID: rejectRequest.ID,
		Audit:     approveAudit,
	})
	if err != nil {
		t.Fatalf("RejectJoinRequest() error = %v", err)
	}
	if rejected.Status != domain.JoinRequestStatusRejected || rejected.AssignedRole != nil || rejected.ReviewedBy == nil {
		t.Errorf("rejected = %+v", rejected)
	}
	if _, err := repo.RejectJoinRequest(ctx, repository.RejectJoinRequestParams{
		Tenant:    tenant,
		RequestID: rejectRequest.ID,
		Audit:     approveAudit,
	}); !errors.Is(err, repository.ErrJoinRequestReviewed) {
		t.Errorf("reject twice error = %v, want ErrJoinRequestReviewed", err)
	}

	events, err := repo.ListAuditEvents(ctx, repository.ListAuditEventsParams{Tenant: tenant, Limit: 50})
	if err != nil {
		t.Fatalf("ListAuditEvents() error = %v", err)
	}
	actions := make(map[string]bool, len(events))
	for _, event := range events {
		actions[event.Action] = true
	}
	for _, want := range []string{"join_request.create", "join_request.approve", "join_request.reject", "user.create"} {
		if !actions[want] {
			t.Errorf("missing audit action %q in %v", want, actions)
		}
	}

	if owner.ID == member.ID {
		t.Error("approved member reused owner id")
	}
}
