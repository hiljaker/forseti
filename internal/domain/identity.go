package domain

import (
	"time"

	"github.com/google/uuid"
)

type OrganizationStatus string

const (
	OrganizationStatusActive    OrganizationStatus = "active"
	OrganizationStatusSuspended OrganizationStatus = "suspended"
)

type Organization struct {
	ID        uuid.UUID
	Name      string
	Slug      string
	Status    OrganizationStatus
	CreatedAt time.Time
}

type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusDisabled UserStatus = "disabled"
)

// CurrentOnboardingVersion menaikkan angka ini ketika isi tour berubah dan
// semua user perlu melihat onboarding lagi.
const CurrentOnboardingVersion = 1

type User struct {
	ID                    uuid.UUID
	OrganizationID        uuid.UUID
	Email                 string
	PasswordHash          string
	Name                  string
	Status                UserStatus
	CreatedAt             time.Time
	OnboardingCompletedAt *time.Time
	OnboardingVersion     int
}

func (u User) IsOnboardingComplete() bool {
	return u.OnboardingCompletedAt != nil && u.OnboardingVersion >= CurrentOnboardingVersion
}

type RoleName string

const (
	RoleAnalyst    RoleName = "analyst"
	RoleSupervisor RoleName = "supervisor"
	RoleAdmin      RoleName = "admin"
)

type Role struct {
	ID   uuid.UUID
	Name RoleName
}

type Session struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	UserID         uuid.UUID
	TokenHash      string
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

type JoinRequestStatus string

const (
	JoinRequestStatusPending  JoinRequestStatus = "pending"
	JoinRequestStatusApproved JoinRequestStatus = "approved"
	JoinRequestStatusRejected JoinRequestStatus = "rejected"
)

type JoinRequest struct {
	ID             uuid.UUID
	OrganizationID uuid.UUID
	Email          string
	Name           string
	PasswordHash   string
	Status         JoinRequestStatus
	AssignedRole   *RoleName
	RequestedAt    time.Time
	ReviewedBy     *uuid.UUID
	ReviewedAt     *time.Time
}
